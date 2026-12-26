package sshpool

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/pkg/sftp"

	"sshpanel/internal/apperr"
	"sshpanel/internal/i18n"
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
	Name      string `json:"name"`
	Path      string `json:"path"`
	IsDir     bool   `json:"isDir"`
	Size      int64  `json:"size"`
	SizeHuman string `json:"sizeHuman"`
	Modified  string `json:"modified"`
	Perms     string `json:"perms"`
	IsSymlink bool   `json:"isSymlink"`
}

type DriveInfo struct {
	Name    string  `json:"name"` // e.g. "C:"
	Path    string  `json:"path"` // e.g. "/C:/"
	TotalGB float64 `json:"totalGb"`
	FreeGB  float64 `json:"freeGb"`
	UsedPct int     `json:"usedPct"`
}

type TransferProgress struct {
	TaskID      string          `json:"taskId"`
	Filename    string          `json:"filename"`
	Direction   string          `json:"direction"` // "upload" | "download"
	Transferred int64           `json:"transferred"`
	Total       int64           `json:"total"`
	Pct         int             `json:"pct"`
	SpeedBps    int64           `json:"speedBps,omitempty"`
	FileIndex   int             `json:"fileIndex,omitempty"`
	FileTotal   int             `json:"fileTotal,omitempty"`
	Done        bool            `json:"done"`
	Canceled    bool            `json:"canceled,omitempty"`
	Err         string          `json:"err,omitempty"`
	ErrInfo     *apperr.Payload `json:"errInfo,omitempty"`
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
		return nil, apperr.Wrap(err, "sshpool.sftp_init_failed", "failed to open SFTP channel")
	}
	pc.sftpClient = sc
	return sc, nil
}

// GetInitialDir returns the sensible starting directory for hostID (home dir on Windows, "/" on Linux).
func (p *Pool) GetInitialDir(ctx context.Context, hostID string) (string, error) {
	if p.IsLocalHost(hostID) {
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			return "/", nil
		}
		return home, nil
	}
	osFamily := p.HostOSFamily(hostID)
	if osFamily != "windows" {
		return "/", nil
	}
	sc, err := p.GetSFTP(ctx, hostID)
	if err != nil {
		return "/C:/", err
	}
	wd, err := sc.Getwd()
	if err != nil || strings.TrimSpace(wd) == "" {
		return "/C:/", nil
	}
	norm := NormalizeSFTPPath("windows", wd)
	if norm == "/" {
		return "/C:/", nil
	}
	return norm, nil
}

// ListDrives enumerates mounted filesystem drives on a Windows remote host.
func (p *Pool) ListDrives(ctx context.Context, hostID string) ([]DriveInfo, error) {
	if !p.IsWindowsHost(hostID) {
		return []DriveInfo{}, nil
	}
	ps := `Get-PSDrive -PSProvider FileSystem -ErrorAction SilentlyContinue | Where-Object { $_.Name.Length -eq 1 } | ForEach-Object {
  $used = if ($null -ne $_.Used) { [double]$_.Used } else { 0 }
  $free = if ($null -ne $_.Free) { [double]$_.Free } else { 0 }
  $tot = $used + $free
  if ($tot -gt 0 -or $_.Name -eq 'C') {
    Write-Output ("$($_.Name.ToUpper()):` + "`t" + `$([math]::Round($tot/1GB,1))` + "`t" + `$([math]::Round($free/1GB,1))")
  }
}`
	out, err := p.Exec(ctx, hostID, "", ps)
	if err != nil && strings.TrimSpace(out) == "" {
		return nil, err
	}
	return parseWindowsDrivesOutput(out), nil
}

func parseWindowsDrivesOutput(out string) []DriveInfo {
	var drives []DriveInfo
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 3 {
			continue
		}
		name := strings.TrimSpace(parts[0])
		if len(name) != 2 || name[1] != ':' {
			continue
		}
		tot, _ := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
		free, _ := strconv.ParseFloat(strings.TrimSpace(parts[2]), 64)
		pct := 0
		if tot > 0 {
			pct = int(((tot - free) * 100) / tot)
			if pct < 0 {
				pct = 0
			} else if pct > 100 {
				pct = 100
			}
		}
		drives = append(drives, DriveInfo{
			Name:    strings.ToUpper(name),
			Path:    "/" + strings.ToUpper(name) + "/",
			TotalGB: tot,
			FreeGB:  free,
			UsedPct: pct,
		})
	}
	sort.Slice(drives, func(i, j int) bool { return drives[i].Name < drives[j].Name })
	return drives
}

func (p *Pool) ListDir(ctx context.Context, hostID, dirPath string) ([]FileEntry, error) {
	p.vault.TouchActivity()
	if p.IsLocalHost(hostID) {
		if err := p.vault.RequireUnlocked(); err != nil {
			return nil, err
		}
		return listLocalDir(dirPath)
	}
	osFamily := p.HostOSFamily(hostID)
	dirPath = NormalizeSFTPPath(osFamily, dirPath)

	// Virtual root on Windows displays mounted drives (C:, D:, ...)
	if osFamily == "windows" && dirPath == "/" {
		drives, derr := p.ListDrives(ctx, hostID)
		if derr == nil && len(drives) > 0 {
			entries := make([]FileEntry, 0, len(drives))
			for _, d := range drives {
				sizeLabel := i18n.T("sshpool.drive_label")
				if d.TotalGB > 0 {
					sizeLabel = i18n.T("sshpool.drive_size", "total", fmt.Sprintf("%.0f", d.TotalGB), "free", fmt.Sprintf("%.0f", d.FreeGB))
				}
				entries = append(entries, FileEntry{
					Name:      d.Name,
					Path:      d.Path,
					IsDir:     true,
					SizeHuman: sizeLabel,
					Modified:  "—",
					Perms:     "drive",
				})
			}
			return entries, nil
		}
		dirPath = "/C:/"
	}

	sc, err := p.GetSFTP(ctx, hostID)
	if err != nil {
		return nil, err
	}
	infos, err := sc.ReadDir(dirPath)
	if err != nil {
		return nil, apperr.Wrap(err, "sshpool.read_dir_failed", "failed to read directory {path}", "path", dirPath)
	}
	entries := make([]FileEntry, 0, len(infos))
	for _, info := range infos {
		full := JoinSFTPPath(osFamily, dirPath, info.Name())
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
	remotePath = NormalizeSFTPPath(p.HostOSFamily(hostID), remotePath)
	sc, err := p.GetSFTP(ctx, hostID)
	if err != nil {
		return "", err
	}
	info, err := sc.Stat(remotePath)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return "", apperr.New("sshpool.edit_target_is_dir", "target is a directory and cannot be edited as text")
	}
	if info.Size() > MaxEditableFileBytes {
		return "", apperr.Wrap(ErrFileTooLarge, "sshpool.file_too_large", "file size {size} exceeds the 2 MB edit limit; download it or view the end of the log instead", "size", humanBytes(info.Size()))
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
		return "", apperr.Wrap(ErrBinaryFile, "sshpool.binary_file", "binary file detected; download it to view")
	}
	return string(data), nil
}

func (p *Pool) TailFile(ctx context.Context, hostID, remotePath string, lines int) (string, error) {
	n := ClampLogLines(lines)
	if p.IsWindowsHost(hostID) {
		winPath := SFTPPathToWindows(remotePath)
		ps := fmt.Sprintf("Get-Content -LiteralPath %s -Tail %d -Encoding UTF8", PSQuote(winPath), n)
		return p.Exec(ctx, hostID, "", ps)
	}
	return p.Exec(ctx, hostID, "", fmt.Sprintf("tail -n %d -- %s", n, ShellQuote(remotePath)))
}

// ReadFileLineRange reads lines [startLine, endLine] (1-based inclusive) from a remote file,
// enforcing a strict max span of MaxLogFetchLines (1000) to avoid blocking SSH or UI rendering.
func (p *Pool) ReadFileLineRange(ctx context.Context, hostID, remotePath string, startLine, endLine int) (FileLogChunk, error) {
	if startLine < 1 {
		startLine = 1
	}
	if endLine < startLine {
		return FileLogChunk{}, apperr.New("sshpool.line_range_invalid", "end line cannot be less than start line")
	}
	if endLine-startLine+1 > MaxLogFetchLines {
		return FileLogChunk{}, apperr.New("sshpool.line_range_too_large", "at most {max} lines can be loaded at once; narrow the line range", "max", MaxLogFetchLines)
	}
	var cmd string
	if p.IsWindowsHost(hostID) {
		winPath := SFTPPathToWindows(remotePath)
		cmd = fmt.Sprintf(`$p = %s
$total = 0
$buf = New-Object System.Collections.Generic.List[string]
foreach ($line in [System.IO.File]::ReadLines($p, [System.Text.Encoding]::UTF8)) {
  $total++
  if ($total -ge %d -and $total -le %d) { $buf.Add($line) }
}
Write-Output "===TOTAL==="
Write-Output $total
Write-Output "===DATA==="
if ($buf.Count -gt 0) { Write-Output ($buf -join [Environment]::NewLine) }`, PSQuote(winPath), startLine, endLine)
	} else {
		qPath := ShellQuote(remotePath)
		cmd = fmt.Sprintf(
			`echo "===TOTAL==="; wc -l < %s 2>/dev/null || echo 0; echo "===DATA==="; sed -n '%d,%dp;%dq' -- %s`,
			qPath, startLine, endLine, endLine, qPath,
		)
	}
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
	out = strings.ReplaceAll(out, "\r\n", "\n")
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
	remotePath = NormalizeSFTPPath(p.HostOSFamily(hostID), remotePath)
	sc, err := p.GetSFTP(ctx, hostID)
	if err != nil {
		return err
	}
	f, err := sc.OpenFile(remotePath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
	if err != nil {
		return apperr.Wrap(err, "sshpool.write_file_failed", "failed to write file {path}", "path", remotePath)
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
	remotePath = NormalizeSFTPPath(p.HostOSFamily(hostID), remotePath)
	sc, err := p.GetSFTP(ctx, hostID)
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
	osFamily := p.HostOSFamily(hostID)
	if IsProtectedRootPath(osFamily, remotePath) {
		return apperr.New("sshpool.delete_root_forbidden", "deleting the root directory or a drive root is not allowed")
	}
	remotePath = NormalizeSFTPPath(osFamily, remotePath)
	sc, err := p.GetSFTP(ctx, hostID)
	if err != nil {
		return err
	}
	info, err := sc.Lstat(remotePath)
	if err != nil {
		return err
	}
	if info.IsDir() {
		if osFamily == "windows" {
			winPath := SFTPPathToWindows(remotePath)
			_, err = p.Exec(ctx, hostID, "", "Remove-Item -LiteralPath "+PSQuote(winPath)+" -Recurse -Force")
			return err
		}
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

	sc, err := p.GetSFTP(ctx, hostID)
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
	dstPath := JoinSFTPPath(p.HostOSFamily(hostID), remoteDir, name)
	dst, err := sc.Create(dstPath)
	if err != nil {
		return err
	}
	stopWatch := context.AfterFunc(ctx, func() { _ = dst.Close() })
	defer stopWatch()
	defer dst.Close()

	if err := copyWithProgress(ctx, dst, src, st.Size(), taskID, name, "upload", onProgress); err != nil {
		if ctx.Err() != nil {
			_ = sc.Remove(dstPath)
		}
		return err
	}
	return nil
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

	sc, err := p.GetSFTP(ctx, hostID)
	if err != nil {
		return err
	}
	remotePath = NormalizeSFTPPath(p.HostOSFamily(hostID), remotePath)
	return downloadSFTPFile(ctx, sc, remotePath, localPath, taskID, path.Base(strings.TrimSuffix(remotePath, "/")), onProgress)
}

func downloadSFTPFile(ctx context.Context, sc *sftp.Client, remotePath, localPath, taskID, displayName string, onProgress func(TransferProgress)) error {
	src, err := sc.Open(remotePath)
	if err != nil {
		return err
	}
	stopWatch := context.AfterFunc(ctx, func() { _ = src.Close() })
	defer stopWatch()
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
		return "", apperr.New("sshpool.invalid_target_name", "invalid target file name: {name}", "name", strconv.Quote(name))
	}
	joined := filepath.Join(parent, name)
	rel, err := filepath.Rel(parent, joined)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", apperr.New("sshpool.invalid_target_path", "invalid target path: {name}", "name", strconv.Quote(name))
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
		return DownloadBatchResult{}, apperr.New("sshpool.download_no_paths", "no paths selected for download")
	}
	if strings.TrimSpace(localDir) == "" {
		return DownloadBatchResult{}, apperr.New("sshpool.download_dest_empty", "destination folder is required")
	}
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		return DownloadBatchResult{}, err
	}

	res := DownloadBatchResult{DestDir: localDir}
	var lastFilename string
	if len(cleaned) == 1 {
		lastFilename = path.Base(strings.TrimSuffix(strings.ReplaceAll(cleaned[0], `\`, "/"), "/"))
	} else {
		lastFilename = i18n.T("sshpool.download_items", "count", len(cleaned))
	}
	fileProgress := func(tp TransferProgress) {
		if tp.Filename != "" {
			lastFilename = tp.Filename
		}
		if onProgress == nil {
			return
		}
		// Keep batch task active across individual files; final completion is emitted once below.
		tp.Done = false
		tp.Err = ""
		tp.ErrInfo = nil
		tp.Canceled = false
		tp.FileIndex = res.FileCount + 1
		onProgress(tp)
	}
	emitBatchFinal := func(runErr error) {
		if onProgress == nil {
			return
		}
		tp := TransferProgress{
			TaskID:    taskID,
			Filename:  lastFilename,
			Direction: "download",
			FileIndex: res.FileCount,
			FileTotal: res.FileCount,
			Done:      true,
		}
		if runErr != nil {
			if errors.Is(runErr, context.Canceled) || errors.Is(ctx.Err(), context.Canceled) {
				tp.Canceled = true
			} else {
				tp.Err, tp.ErrInfo = runErr.Error(), apperr.ToPayload(runErr)
			}
		} else {
			tp.Pct = 100
		}
		onProgress(tp)
	}

	if p.IsLocalHost(hostID) {
		if err := p.vault.RequireUnlocked(); err != nil {
			emitBatchFinal(err)
			return DownloadBatchResult{}, err
		}
		for _, srcPath := range cleaned {
			if err := ctx.Err(); err != nil {
				emitBatchFinal(err)
				return res, err
			}
			base := filepath.Base(filepath.Clean(srcPath))
			dstPath, err := safeLocalChild(localDir, base)
			if err != nil {
				emitBatchFinal(err)
				return res, err
			}
			if err := downloadLocalPathRecursive(ctx, srcPath, dstPath, taskID, 0, &res, fileProgress); err != nil {
				emitBatchFinal(err)
				return res, err
			}
		}
		emitBatchFinal(nil)
		return res, nil
	}

	sc, err := p.GetSFTP(ctx, hostID)
	if err != nil {
		emitBatchFinal(err)
		return DownloadBatchResult{}, err
	}
	osFamily := p.HostOSFamily(hostID)
	for _, rp := range cleaned {
		if err := ctx.Err(); err != nil {
			emitBatchFinal(err)
			return res, err
		}
		cleanRemote := NormalizeSFTPPath(osFamily, rp)
		base := path.Base(strings.TrimSuffix(cleanRemote, "/"))
		dstPath, err := safeLocalChild(localDir, base)
		if err != nil {
			emitBatchFinal(err)
			return res, err
		}
		st, err := sc.Stat(cleanRemote)
		if err != nil {
			rerr := apperr.Wrap(err, "sshpool.stat_failed", "cannot read {path}", "path", cleanRemote)
			emitBatchFinal(rerr)
			return res, rerr
		}
		if st.IsDir() {
			if err := downloadSFTPDirRecursive(ctx, sc, cleanRemote, dstPath, taskID, 0, &res, fileProgress); err != nil {
				emitBatchFinal(err)
				return res, err
			}
		} else {
			if err := downloadSFTPFile(ctx, sc, cleanRemote, dstPath, taskID, base, fileProgress); err != nil {
				emitBatchFinal(err)
				return res, err
			}
			res.FileCount++
		}
	}
	emitBatchFinal(nil)
	return res, nil
}

const maxDownloadDepth = 64

func downloadSFTPDirRecursive(ctx context.Context, sc *sftp.Client, remoteDir, localDir, taskID string, depth int, res *DownloadBatchResult, onProgress func(TransferProgress)) error {
	if depth > maxDownloadDepth {
		return apperr.New("sshpool.dir_too_deep", "directory nesting exceeds {max} levels: {path}", "max", maxDownloadDepth, "path", remoteDir)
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
		return apperr.Wrap(err, "sshpool.read_dir_failed", "failed to read directory {path}", "path", remoteDir)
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
		return apperr.New("sshpool.dir_too_deep", "directory nesting exceeds {max} levels: {path}", "max", maxDownloadDepth, "path", srcPath)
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
		return apperr.New("sshpool.copy_same_path", "source and destination are the same: {path}", "path", srcPath)
	}
	if st.IsDir() {
		if rel, rerr := filepath.Rel(absSrc, absDst); rerr == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			return apperr.New("sshpool.copy_into_self", "cannot copy directory {path} into its own subdirectory", "path", srcPath)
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
	startedAt := time.Now()
	lastEmit := time.Time{}

	emit := func(done, canceled bool, errStr string) {
		if cb == nil {
			return
		}
		pct := 0
		if total > 0 {
			pct = int((doneBytes * 100) / total)
			if pct > 100 {
				pct = 100
			}
		} else if done && !canceled && errStr == "" {
			pct = 100
		}
		var speed int64
		if elapsed := time.Since(startedAt).Seconds(); elapsed > 0.05 && doneBytes > 0 {
			speed = int64(float64(doneBytes) / elapsed)
		}
		cb(TransferProgress{
			TaskID:      taskID,
			Filename:    name,
			Direction:   dir,
			Transferred: doneBytes,
			Total:       total,
			Pct:         pct,
			SpeedBps:    speed,
			Done:        done,
			Canceled:    canceled,
			Err:         errStr,
		})
	}

	emit(false, false, "")
	lastEmit = time.Now()

	for {
		if err := ctx.Err(); err != nil {
			emit(true, errors.Is(err, context.Canceled), "")
			return err
		}
		n, rerr := src.Read(buf)
		if n > 0 {
			if _, werr := dst.Write(buf[:n]); werr != nil {
				if cerr := ctx.Err(); cerr != nil {
					emit(true, errors.Is(cerr, context.Canceled), "")
					return cerr
				}
				emit(true, false, werr.Error())
				return werr
			}
			doneBytes += int64(n)
			if time.Since(lastEmit) > 120*time.Millisecond {
				emit(false, false, "")
				lastEmit = time.Now()
			}
		}
		if rerr == io.EOF {
			if cerr := ctx.Err(); cerr != nil {
				emit(true, errors.Is(cerr, context.Canceled), "")
				return cerr
			}
			emit(true, false, "")
			return nil
		}
		if rerr != nil {
			if cerr := ctx.Err(); cerr != nil {
				emit(true, errors.Is(cerr, context.Canceled), "")
				return cerr
			}
			emit(true, false, rerr.Error())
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

// ReplaceTextFile writes content to a temp file next to remotePath and renames it
// over the target, so a failed write never leaves a truncated file. It works
// without a POSIX shell (Windows hosts, local node). When the server cannot
// rename over an existing file it falls back to a direct overwrite.
func (p *Pool) ReplaceTextFile(ctx context.Context, hostID, remotePath, content string) error {
	p.vault.TouchActivity()
	if p.IsLocalHost(hostID) {
		if err := p.vault.RequireUnlocked(); err != nil {
			return err
		}
		return replaceLocalTextFile(remotePath, content)
	}
	remotePath = NormalizeSFTPPath(p.HostOSFamily(hostID), remotePath)
	sc, err := p.GetSFTP(ctx, hostID)
	if err != nil {
		return err
	}
	rnd := make([]byte, 4)
	_, _ = rand.Read(rnd)
	tmp := path.Join(path.Dir(remotePath), ".sshpanel_tmp_"+hex.EncodeToString(rnd))
	f, err := sc.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
	if err != nil {
		// No permission to create files in the directory: overwrite in place.
		return p.WriteTextFile(ctx, hostID, remotePath, content)
	}
	_, werr := io.WriteString(f, content)
	cerr := f.Close()
	if werr != nil || cerr != nil {
		_ = sc.Remove(tmp)
		return apperr.Wrap(errors.Join(werr, cerr), "sshpool.write_file_failed", "failed to write file {path}", "path", remotePath)
	}
	if fi, err := sc.Stat(remotePath); err == nil {
		_ = sc.Chmod(tmp, fi.Mode().Perm())
	}
	if err := sc.PosixRename(tmp, remotePath); err == nil {
		return nil
	}
	_ = sc.Remove(tmp)
	return p.WriteTextFile(ctx, hostID, remotePath, content)
}
