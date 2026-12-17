package sshpool

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/pkg/sftp"
)

const (
	MaxEditableFileBytes = 2 * 1024 * 1024 // 2 MB
	DefaultLogFetchLines = 120
	MaxLogFetchLines     = 1000
)

type FileLogChunk struct {
	Content    string `json:"content"`
	TotalLines int    `json:"totalLines"`
	StartLine  int    `json:"startLine"`
	EndLine    int    `json:"endLine"`
}

func ClampLogLines(lines int) int {
	if lines <= 0 {
		return DefaultLogFetchLines
	}
	if lines > MaxLogFetchLines {
		return MaxLogFetchLines
	}
	return lines
}

var (
	ErrFileTooLarge = errors.New("FILE_TOO_LARGE")
	ErrBinaryFile   = errors.New("BINARY_FILE")
)

type FileEntry struct {
	Name       string `json:"name"`
	Path       string `json:"path"`
	IsDir      bool   `json:"isDir"`
	Size       int64  `json:"size"`
	SizeHuman  string `json:"sizeHuman"`
	Modified   string `json:"modified"`
	Perms      string `json:"perms"`
	IsSymlink  bool   `json:"isSymlink"`
}

type TransferProgress struct {
	TaskID      string `json:"taskId"`
	Filename    string `json:"filename"`
	Direction   string `json:"direction"` // "upload" | "download"
	Transferred int64  `json:"transferred"`
	Total       int64  `json:"total"`
	Pct         int    `json:"pct"`
	Done        bool   `json:"done"`
	Err         string `json:"err,omitempty"`
}

type DownloadBatchResult struct {
	DestDir   string `json:"destDir"`
	FileCount int    `json:"fileCount"`
	DirCount  int    `json:"dirCount"`
}

// GetSFTP returns a live SFTP client for hostID, reconnecting once if the cached channel went stale.
func (p *Pool) GetSFTP(ctx context.Context, hostID string) (*sftp.Client, error) {
	p.vault.TouchActivity()
	sc, err := p.getSFTP(ctx, hostID)
	if err == nil {
		if _, werr := sc.Getwd(); werr == nil {
			return sc, nil
		}
		p.CloseHost(hostID)
	}
	return p.getSFTP(ctx, hostID)
}

func (p *Pool) getSFTP(ctx context.Context, hostID string) (*sftp.Client, error) {
	pc, err := p.getOrConnect(ctx, hostID)
	if err != nil {
		return nil, err
	}
	pc.mu.Lock()
	defer pc.mu.Unlock()
	if pc.sftpClient != nil {
		return pc.sftpClient, nil
	}
	sc, err := sftp.NewClient(pc.client)
	if err != nil {
		return nil, fmt.Errorf("初始化 SFTP 通道失败: %w", err)
	}
	pc.sftpClient = sc
	return sc, nil
}

func (p *Pool) ListDir(ctx context.Context, hostID, dirPath string) ([]FileEntry, error) {
	p.vault.TouchActivity()
	if p.IsLocalHost(hostID) {
		if err := p.vault.RequireUnlocked(); err != nil {
			return nil, err
		}
		return listLocalDir(dirPath)
	}
	if dirPath == "" {
		dirPath = "/"
	}
	sc, err := p.getSFTP(ctx, hostID)
	if err != nil {
		return nil, err
	}
	infos, err := sc.ReadDir(dirPath)
	if err != nil {
		return nil, fmt.Errorf("读取目录 %s 失败: %w", dirPath, err)
	}
	entries := make([]FileEntry, 0, len(infos))
	for _, info := range infos {
		full := path.Join(dirPath, info.Name())
		isSymlink := info.Mode()&os.ModeSymlink != 0
		isDir := info.IsDir()
		if isSymlink {
			if targetInfo, serr := sc.Stat(full); serr == nil {
				isDir = targetInfo.IsDir()
			}
		}
		sizeHuman := "—"
		if !isDir {
			sizeHuman = humanBytes(info.Size())
		}
		entries = append(entries, FileEntry{
			Name:      info.Name(),
			Path:      full,
			IsDir:     isDir,
			Size:      info.Size(),
			SizeHuman: sizeHuman,
			Modified:  info.ModTime().Format("2006-01-02 15:04"),
			Perms:     info.Mode().String(),
			IsSymlink: isSymlink,
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].IsDir != entries[j].IsDir {
			return entries[i].IsDir
		}
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})
	return entries, nil
}

// ReadTextFile safely reads a text file with 2MB size guard and binary NUL byte detection.
func (p *Pool) ReadTextFile(ctx context.Context, hostID, remotePath string) (string, error) {
	p.vault.TouchActivity()
	if p.IsLocalHost(hostID) {
		if err := p.vault.RequireUnlocked(); err != nil {
			return "", err
		}
		return readLocalTextFile(remotePath)
	}
	sc, err := p.getSFTP(ctx, hostID)
	if err != nil {
		return "", err
	}
	info, err := sc.Stat(remotePath)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return "", errors.New("目标是目录，无法作为文本编辑")
	}
	if info.Size() > MaxEditableFileBytes {
		return "", fmt.Errorf("%w: 文件大小 %s 超过 2 MB 编辑上限，建议下载或查看末尾日志", ErrFileTooLarge, humanBytes(info.Size()))
	}
	f, err := sc.Open(remotePath)
	if err != nil {
		return "", err
	}
	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, MaxEditableFileBytes+1))
	if err != nil {
		return "", err
	}
	sampleLen := len(data)
	if sampleLen > 512 {
		sampleLen = 512
	}
	if bytes.IndexByte(data[:sampleLen], 0) != -1 {
		return "", fmt.Errorf("%w: 检测到二进制文件，请直接下载查看", ErrBinaryFile)
	}
	return string(data), nil
}

func (p *Pool) TailFile(ctx context.Context, hostID, remotePath string, lines int) (string, error) {
	n := ClampLogLines(lines)
	return p.Exec(ctx, hostID, "", fmt.Sprintf("tail -n %d -- %s", n, ShellQuote(remotePath)))
}

// ReadFileLineRange reads lines [startLine, endLine] (1-based inclusive) from a remote file,
// enforcing a strict max span of MaxLogFetchLines (1000) to avoid blocking SSH or UI rendering.
func (p *Pool) ReadFileLineRange(ctx context.Context, hostID, remotePath string, startLine, endLine int) (FileLogChunk, error) {
	if startLine < 1 {
		startLine = 1
	}
	if endLine < startLine {
		return FileLogChunk{}, errors.New("结束行号不能小于起始行号")
	}
	if endLine-startLine+1 > MaxLogFetchLines {
		return FileLogChunk{}, fmt.Errorf("单次最多加载 %d 行，请缩小行号区间", MaxLogFetchLines)
	}
	qPath := ShellQuote(remotePath)
	cmd := fmt.Sprintf(
		`echo "===TOTAL==="; wc -l < %s 2>/dev/null || echo 0; echo "===DATA==="; sed -n '%d,%dp;%dq' -- %s`,
		qPath, startLine, endLine, endLine, qPath,
	)
	out, err := p.Exec(ctx, hostID, "", cmd)
	if err != nil && out == "" {
		return FileLogChunk{}, err
	}
	total, content := parseFileLineRangeOutput(out)
	actualEnd := endLine
	if total > 0 && actualEnd > total {
		actualEnd = total
	}
	return FileLogChunk{
		Content:    content,
		TotalLines: total,
		StartLine:  startLine,
		EndLine:    actualEnd,
	}, nil
}

func parseFileLineRangeOutput(out string) (int, string) {
	total := 0
	const totalMarker = "===TOTAL===\n"
	const dataMarker = "===DATA===\n"
	tIdx := strings.Index(out, totalMarker)
	dIdx := strings.Index(out, dataMarker)
	if tIdx >= 0 && dIdx > tIdx {
		totalStr := strings.TrimSpace(out[tIdx+len(totalMarker) : dIdx])
		_, _ = fmt.Sscanf(totalStr, "%d", &total)
		return total, out[dIdx+len(dataMarker):]
	}
	if dIdx >= 0 {
		return 0, out[dIdx+len(dataMarker):]
	}
	return 0, out
}

func (p *Pool) WriteTextFile(ctx context.Context, hostID, remotePath, content string) error {
	p.vault.TouchActivity()
	if p.IsLocalHost(hostID) {
		if err := p.vault.RequireUnlocked(); err != nil {
			return err
		}
		return writeLocalTextFile(remotePath, content)
	}
	sc, err := p.getSFTP(ctx, hostID)
	if err != nil {
		return err
	}
	f, err := sc.OpenFile(remotePath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
	if err != nil {
		return fmt.Errorf("写入文件 %s 失败: %w", remotePath, err)
	}
	defer f.Close()
	if _, err := io.WriteString(f, content); err != nil {
		return err
	}
	return nil
}

func (p *Pool) Mkdir(ctx context.Context, hostID, remotePath string) error {
	p.vault.TouchActivity()
	if p.IsLocalHost(hostID) {
		if err := p.vault.RequireUnlocked(); err != nil {
			return err
		}
		return mkdirLocal(remotePath)
	}
	sc, err := p.getSFTP(ctx, hostID)
	if err != nil {
		return err
	}
	return sc.MkdirAll(remotePath)
}

func (p *Pool) DeletePath(ctx context.Context, hostID, remotePath string) error {
	p.vault.TouchActivity()
	if p.IsLocalHost(hostID) {
		if err := p.vault.RequireUnlocked(); err != nil {
			return err
		}
		return deleteLocalPath(remotePath)
	}
	if remotePath == "" || remotePath == "/" {
		return errors.New("禁止删除根目录")
	}
	sc, err := p.getSFTP(ctx, hostID)
	if err != nil {
		return err
	}
	info, err := sc.Lstat(remotePath)
	if err != nil {
		return err
	}
	if info.IsDir() {
		_, err = p.Exec(ctx, hostID, "", "rm -rf -- "+ShellQuote(remotePath))
		return err
	}
	return sc.Remove(remotePath)
}

func (p *Pool) UploadFile(ctx context.Context, hostID, taskID, localPath, remoteDir string, onProgress func(TransferProgress)) error {
	p.vault.BeginActiveOp()
	defer p.vault.EndActiveOp()

	if p.IsLocalHost(hostID) {
		if err := p.vault.RequireUnlocked(); err != nil {
			return err
		}
		return copyLocalFileWithProgress(ctx, localPath, filepath.Join(remoteDir, filepath.Base(localPath)), taskID, "upload", onProgress)
	}

	sc, err := p.getSFTP(ctx, hostID)
	if err != nil {
		return err
	}
	src, err := os.Open(localPath)
	if err != nil {
		return err
	}
	defer src.Close()
	st, err := src.Stat()
	if err != nil {
		return err
	}

	name := filepath.Base(localPath)
	dstPath := path.Join(remoteDir, name)
	dst, err := sc.Create(dstPath)
	if err != nil {
		return err
	}
	defer dst.Close()

	return copyWithProgress(ctx, dst, src, st.Size(), taskID, name, "upload", onProgress)
}

func (p *Pool) DownloadFile(ctx context.Context, hostID, taskID, remotePath, localPath string, onProgress func(TransferProgress)) error {
	p.vault.BeginActiveOp()
	defer p.vault.EndActiveOp()

	if p.IsLocalHost(hostID) {
		if err := p.vault.RequireUnlocked(); err != nil {
			return err
		}
		return copyLocalFileWithProgress(ctx, remotePath, localPath, taskID, "download", onProgress)
	}

	sc, err := p.getSFTP(ctx, hostID)
	if err != nil {
		return err
	}
	return downloadSFTPFile(ctx, sc, remotePath, localPath, taskID, path.Base(remotePath), onProgress)
}

func downloadSFTPFile(ctx context.Context, sc *sftp.Client, remotePath, localPath, taskID, displayName string, onProgress func(TransferProgress)) error {
	src, err := sc.Open(remotePath)
	if err != nil {
		return err
	}
	defer src.Close()
	st, err := src.Stat()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(localPath), 0o755); err != nil {
		return err
	}
	dst, err := os.Create(localPath)
	if err != nil {
		return err
	}
	if err := copyWithProgress(ctx, dst, src, st.Size(), taskID, displayName, "download", onProgress); err != nil {
		_ = dst.Close()
		_ = os.Remove(localPath)
		return err
	}
	return dst.Close()
}

func safeLocalChild(parent, name string) (string, error) {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
		return "", fmt.Errorf("非法的目标文件名: %q", name)
	}
	joined := filepath.Join(parent, name)
	rel, err := filepath.Rel(parent, joined)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("非法的目标路径: %q", name)
	}
	return joined, nil
}

// DownloadPaths downloads one or more remote files and/or directories recursively into localDir.
func (p *Pool) DownloadPaths(ctx context.Context, hostID, taskID string, remotePaths []string, localDir string, onProgress func(TransferProgress)) (DownloadBatchResult, error) {
	p.vault.BeginActiveOp()
	defer p.vault.EndActiveOp()

	var cleaned []string
	seen := make(map[string]struct{}, len(remotePaths))
	for _, rp := range remotePaths {
		rp = strings.TrimSpace(rp)
		if rp == "" {
			continue
		}
		if _, dup := seen[rp]; dup {
			continue
		}
		seen[rp] = struct{}{}
		cleaned = append(cleaned, rp)
	}
	if len(cleaned) == 0 {
		return DownloadBatchResult{}, errors.New("未选择要下载的路径")
	}
	if strings.TrimSpace(localDir) == "" {
		return DownloadBatchResult{}, errors.New("目标目录不能为空")
	}
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		return DownloadBatchResult{}, err
	}

	res := DownloadBatchResult{DestDir: localDir}

	if p.IsLocalHost(hostID) {
		if err := p.vault.RequireUnlocked(); err != nil {
			return DownloadBatchResult{}, err
		}
		for _, srcPath := range cleaned {
			if err := ctx.Err(); err != nil {
				return res, err
			}
			base := filepath.Base(filepath.Clean(srcPath))
			dstPath, err := safeLocalChild(localDir, base)
			if err != nil {
				return res, err
			}
			if err := downloadLocalPathRecursive(ctx, srcPath, dstPath, taskID, 0, &res, onProgress); err != nil {
				return res, err
			}
		}
		return res, nil
	}

	sc, err := p.getSFTP(ctx, hostID)
	if err != nil {
		return DownloadBatchResult{}, err
	}
	for _, rp := range cleaned {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		cleanRemote := path.Clean(rp)
		base := path.Base(cleanRemote)
		dstPath, err := safeLocalChild(localDir, base)
		if err != nil {
			return res, err
		}
		st, err := sc.Stat(cleanRemote)
		if err != nil {
			return res, fmt.Errorf("无法读取 %s: %w", cleanRemote, err)
		}
		if st.IsDir() {
			if err := downloadSFTPDirRecursive(ctx, sc, cleanRemote, dstPath, taskID, 0, &res, onProgress); err != nil {
				return res, err
			}
		} else {
			if err := downloadSFTPFile(ctx, sc, cleanRemote, dstPath, taskID, base, onProgress); err != nil {
				return res, err
			}
			res.FileCount++
		}
	}
	return res, nil
}

const maxDownloadDepth = 64

func downloadSFTPDirRecursive(ctx context.Context, sc *sftp.Client, remoteDir, localDir, taskID string, depth int, res *DownloadBatchResult, onProgress func(TransferProgress)) error {
	if depth > maxDownloadDepth {
		return fmt.Errorf("目录嵌套层级超过 %d 层: %s", maxDownloadDepth, remoteDir)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		return err
	}
	res.DirCount++

	entries, err := sc.ReadDir(remoteDir)
	if err != nil {
		return fmt.Errorf("读取目录 %s 失败: %w", remoteDir, err)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := entry.Name()
		if name == "." || name == ".." {
			continue
		}
		childRemote := path.Join(remoteDir, name)
		childLocal, err := safeLocalChild(localDir, name)
		if err != nil {
			return err
		}
		mode := entry.Mode()
		if mode&os.ModeSymlink != 0 {
			// Follow symlinks to regular files; skip symlinked directories to avoid cycles.
			targetInfo, serr := sc.Stat(childRemote)
			if serr != nil || targetInfo.IsDir() || !targetInfo.Mode().IsRegular() {
				continue
			}
			if err := downloadSFTPFile(ctx, sc, childRemote, childLocal, taskID, name, onProgress); err != nil {
				return err
			}
			res.FileCount++
			continue
		}
		if entry.IsDir() {
			if err := downloadSFTPDirRecursive(ctx, sc, childRemote, childLocal, taskID, depth+1, res, onProgress); err != nil {
				return err
			}
		} else if mode.IsRegular() {
			if err := downloadSFTPFile(ctx, sc, childRemote, childLocal, taskID, name, onProgress); err != nil {
				return err
			}
			res.FileCount++
		}
	}
	return nil
}

func downloadLocalPathRecursive(ctx context.Context, srcPath, dstPath, taskID string, depth int, res *DownloadBatchResult, onProgress func(TransferProgress)) error {
	if depth > maxDownloadDepth {
		return fmt.Errorf("目录嵌套层级超过 %d 层: %s", maxDownloadDepth, srcPath)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	st, err := os.Stat(srcPath)
	if err != nil {
		return err
	}
	absSrc, _ := filepath.Abs(srcPath)
	absDst, _ := filepath.Abs(dstPath)
	if absSrc == absDst {
		return fmt.Errorf("源路径与目标路径相同: %s", srcPath)
	}
	if st.IsDir() {
		if rel, rerr := filepath.Rel(absSrc, absDst); rerr == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			return fmt.Errorf("不能将目录 %s 复制到其自身子目录中", srcPath)
		}
		if err := os.MkdirAll(dstPath, 0o755); err != nil {
			return err
		}
		res.DirCount++
		entries, err := os.ReadDir(srcPath)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return err
			}
			name := entry.Name()
			childSrc := filepath.Join(srcPath, name)
			childDst, err := safeLocalChild(dstPath, name)
			if err != nil {
				return err
			}
			if entry.Type()&os.ModeSymlink != 0 {
				targetInfo, serr := os.Stat(childSrc)
				if serr != nil || targetInfo.IsDir() || !targetInfo.Mode().IsRegular() {
					continue
				}
				if err := copyLocalFileWithProgress(ctx, childSrc, childDst, taskID, "download", onProgress); err != nil {
					return err
				}
				res.FileCount++
				continue
			}
			if entry.IsDir() {
				if err := downloadLocalPathRecursive(ctx, childSrc, childDst, taskID, depth+1, res, onProgress); err != nil {
					return err
				}
			} else if entry.Type().IsRegular() {
				if err := copyLocalFileWithProgress(ctx, childSrc, childDst, taskID, "download", onProgress); err != nil {
					return err
				}
				res.FileCount++
			}
		}
		return nil
	}
	if err := copyLocalFileWithProgress(ctx, srcPath, dstPath, taskID, "download", onProgress); err != nil {
		return err
	}
	res.FileCount++
	return nil
}

func copyWithProgress(ctx context.Context, dst io.Writer, src io.Reader, total int64, taskID, name, dir string, cb func(TransferProgress)) error {
	buf := make([]byte, 32*1024)
	var doneBytes int64
	lastEmit := time.Time{}

	emit := func(done bool, errStr string) {
		if cb == nil {
			return
		}
		pct := 100
		if total > 0 {
			pct = int((doneBytes * 100) / total)
		}
		cb(TransferProgress{
			TaskID:      taskID,
			Filename:    name,
			Direction:   dir,
			Transferred: doneBytes,
			Total:       total,
			Pct:         pct,
			Done:        done,
			Err:         errStr,
		})
	}

	for {
		if err := ctx.Err(); err != nil {
			emit(true, err.Error())
			return err
		}
		n, rerr := src.Read(buf)
		if n > 0 {
			if _, werr := dst.Write(buf[:n]); werr != nil {
				emit(true, werr.Error())
				return werr
			}
			doneBytes += int64(n)
			if time.Since(lastEmit) > 120*time.Millisecond {
				emit(false, "")
				lastEmit = time.Now()
			}
		}
		if rerr == io.EOF {
			emit(true, "")
			return nil
		}
		if rerr != nil {
			emit(true, rerr.Error())
			return rerr
		}
	}
}

func humanBytes(b int64) string {
	switch {
	case b >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(b)/(1<<30))
	case b >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(b)/(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(b)/(1<<10))
	default:
		return fmt.Sprintf("%d B", b)
	}
}
