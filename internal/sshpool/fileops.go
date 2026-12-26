package sshpool

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pkg/sftp"

	"sshpanel/internal/apperr"
)

// errPathExists is returned when a rename/copy/create target already exists.
func errPathExists(p string) error {
	return apperr.New("sshpool.path_exists", "{path} already exists", "path", p)
}

func validEntryName(name string) error {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\\x00") {
		return apperr.New("sshpool.invalid_name", "invalid file name: {name}", "name", name)
	}
	return nil
}

// PathExists reports whether remotePath exists (does not follow a final symlink).
func (p *Pool) PathExists(ctx context.Context, hostID, remotePath string) (bool, error) {
	if p.IsLocalHost(hostID) {
		if err := p.vault.RequireUnlocked(); err != nil {
			return false, err
		}
		_, err := os.Lstat(remotePath)
		if err == nil {
			return true, nil
		}
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	sc, err := p.GetSFTP(ctx, hostID)
	if err != nil {
		return false, err
	}
	_, err = sc.Lstat(NormalizeSFTPPath(p.HostOSFamily(hostID), remotePath))
	if err == nil {
		return true, nil
	}
	if errors.Is(err, fs.ErrNotExist) || isSFTPNotExist(err) {
		return false, nil
	}
	return false, err
}

func isSFTPNotExist(err error) bool {
	var se *sftp.StatusError
	return errors.As(err, &se) && se.FxCode() == sftp.ErrSSHFxNoSuchFile
}

// RenamePath renames or moves a file or directory. It never overwrites.
func (p *Pool) RenamePath(ctx context.Context, hostID, oldPath, newPath string) error {
	p.vault.TouchActivity()
	osFamily := p.HostOSFamily(hostID)
	if IsProtectedRootPath(osFamily, oldPath) {
		return apperr.New("sshpool.rename_root_forbidden", "renaming the root directory or a drive root is not allowed")
	}
	if exists, err := p.PathExists(ctx, hostID, newPath); err != nil {
		return err
	} else if exists {
		return errPathExists(newPath)
	}
	if p.IsLocalHost(hostID) {
		if err := os.Rename(oldPath, newPath); err != nil {
			return apperr.Wrap(err, "sshpool.rename_failed", "failed to rename {path}", "path", oldPath)
		}
		return nil
	}
	sc, err := p.GetSFTP(ctx, hostID)
	if err != nil {
		return err
	}
	from, to := NormalizeSFTPPath(osFamily, oldPath), NormalizeSFTPPath(osFamily, newPath)
	if err := sc.Rename(from, to); err != nil {
		return apperr.Wrap(err, "sshpool.rename_failed", "failed to rename {path}", "path", from)
	}
	return nil
}

// CreateEmptyFile creates a new empty file; it fails if the path exists.
func (p *Pool) CreateEmptyFile(ctx context.Context, hostID, remotePath string) error {
	p.vault.TouchActivity()
	if err := validEntryName(path.Base(strings.ReplaceAll(remotePath, `\`, "/"))); err != nil {
		return err
	}
	if p.IsLocalHost(hostID) {
		if err := p.vault.RequireUnlocked(); err != nil {
			return err
		}
		f, err := os.OpenFile(remotePath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, fs.ErrExist) {
			return errPathExists(remotePath)
		}
		if err != nil {
			return apperr.Wrap(err, "sshpool.write_file_failed", "failed to write file {path}", "path", remotePath)
		}
		return f.Close()
	}
	sc, err := p.GetSFTP(ctx, hostID)
	if err != nil {
		return err
	}
	rp := NormalizeSFTPPath(p.HostOSFamily(hostID), remotePath)
	f, err := sc.OpenFile(rp, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		if exists, _ := p.PathExists(ctx, hostID, rp); exists {
			return errPathExists(rp)
		}
		return apperr.Wrap(err, "sshpool.write_file_failed", "failed to write file {path}", "path", rp)
	}
	return f.Close()
}

// ChmodPath sets permission bits from an octal string like "644" or "0755".
func (p *Pool) ChmodPath(ctx context.Context, hostID, remotePath, octal string) error {
	p.vault.TouchActivity()
	mode, err := strconv.ParseUint(strings.TrimSpace(octal), 8, 32)
	if err != nil || mode > 0o7777 {
		return apperr.New("sshpool.invalid_mode", "invalid permission mode: {mode}", "mode", octal)
	}
	if p.HostOSFamily(hostID) == "windows" {
		return apperr.New("sshpool.chmod_windows", "Windows hosts do not support chmod")
	}
	if p.IsLocalHost(hostID) {
		if err := p.vault.RequireUnlocked(); err != nil {
			return err
		}
		return os.Chmod(remotePath, os.FileMode(mode))
	}
	sc, err := p.GetSFTP(ctx, hostID)
	if err != nil {
		return err
	}
	if err := sc.Chmod(NormalizeSFTPPath("linux", remotePath), os.FileMode(mode)); err != nil {
		return apperr.Wrap(err, "sshpool.chmod_failed", "failed to change permissions of {path}", "path", remotePath)
	}
	return nil
}

// CopyPath copies a file or directory to dstPath on the same host. Remote copies
// run on the server (cp -a / Copy-Item) so nothing travels over the network.
func (p *Pool) CopyPath(ctx context.Context, hostID, srcPath, dstPath string) error {
	p.vault.BeginActiveOp()
	defer p.vault.EndActiveOp()
	if exists, err := p.PathExists(ctx, hostID, dstPath); err != nil {
		return err
	} else if exists {
		return errPathExists(dstPath)
	}
	osFamily := p.HostOSFamily(hostID)
	if p.IsLocalHost(hostID) {
		if err := p.vault.RequireUnlocked(); err != nil {
			return err
		}
		return copyLocalTree(ctx, srcPath, dstPath, 0)
	}
	src, dst := NormalizeSFTPPath(osFamily, srcPath), NormalizeSFTPPath(osFamily, dstPath)
	if dst == src || strings.HasPrefix(dst, strings.TrimSuffix(src, "/")+"/") {
		return apperr.New("sshpool.copy_into_self", "cannot copy directory {path} into its own subdirectory", "path", src)
	}
	var cmd string
	if osFamily == "windows" {
		cmd = fmt.Sprintf("Copy-Item -LiteralPath %s -Destination %s -Recurse -ErrorAction Stop", PSQuote(SFTPPathToWindows(src)), PSQuote(SFTPPathToWindows(dst)))
	} else {
		cmd = "cp -a -- " + ShellQuote(src) + " " + ShellQuote(dst) + " 2>&1"
	}
	out, err := p.Exec(ctx, hostID, "", cmd)
	if err != nil {
		return apperr.Wrap(fmt.Errorf("%s", firstLine(out, err)), "sshpool.copy_failed", "failed to copy {path}", "path", src)
	}
	return nil
}

func firstLine(out string, err error) string {
	if s := strings.TrimSpace(out); s != "" {
		if i := strings.IndexByte(s, '\n'); i > 0 {
			return s[:i]
		}
		return s
	}
	return err.Error()
}

func copyLocalTree(ctx context.Context, src, dst string, depth int) error {
	if depth > maxDownloadDepth {
		return apperr.New("sshpool.dir_too_deep", "directory nesting exceeds {max} levels: {path}", "max", maxDownloadDepth, "path", src)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	absSrc, _ := filepath.Abs(src)
	absDst, _ := filepath.Abs(dst)
	if rel, err := filepath.Rel(absSrc, absDst); err == nil && (rel == "." || !strings.HasPrefix(rel, "..")) {
		return apperr.New("sshpool.copy_into_self", "cannot copy directory {path} into its own subdirectory", "path", src)
	}
	st, err := os.Lstat(src)
	if err != nil {
		return err
	}
	switch {
	case st.Mode()&os.ModeSymlink != 0:
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		return os.Symlink(target, dst)
	case st.IsDir():
		if err := os.Mkdir(dst, st.Mode().Perm()); err != nil {
			return err
		}
		entries, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if err := copyLocalTree(ctx, filepath.Join(src, e.Name()), filepath.Join(dst, e.Name()), depth+1); err != nil {
				return err
			}
		}
		return nil
	default:
		in, err := os.Open(src)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, st.Mode().Perm())
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			out.Close()
			return err
		}
		return out.Close()
	}
}

// UploadConflict policies for UploadLocalPaths.
const (
	ConflictOverwrite = "overwrite"
	ConflictSkip      = "skip"
	ConflictRename    = "rename"
)

// UploadPlanItem is one local file to upload and where it goes.
type uploadItem struct {
	local, remote string
	size          int64
}

// FreeName returns name, or "name (1).ext", "name (2).ext"... until exists() is false.
func FreeName(name string, exists func(string) bool) string {
	if !exists(name) {
		return name
	}
	ext := path.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	if ext == name { // ".bashrc"
		stem, ext = name, ""
	}
	for i := 1; i < 10000; i++ {
		cand := fmt.Sprintf("%s (%d)%s", stem, i, ext)
		if !exists(cand) {
			return cand
		}
	}
	return name
}

// UploadLocalPaths uploads local files and folders (recursively) into remoteDir.
// conflict decides what happens to top-level names that already exist. Progress
// is reported for the whole batch (bytes across all files), not per file.
func (p *Pool) UploadLocalPaths(ctx context.Context, hostID, taskID string, localPaths []string, remoteDir, conflict string, onProgress func(TransferProgress)) (int, error) {
	p.vault.BeginActiveOp()
	defer p.vault.EndActiveOp()
	osFamily := p.HostOSFamily(hostID)
	local := p.IsLocalHost(hostID)
	if local {
		if err := p.vault.RequireUnlocked(); err != nil {
			return 0, err
		}
	}
	var sc *sftp.Client
	if !local {
		var err error
		if sc, err = p.GetSFTP(ctx, hostID); err != nil {
			return 0, err
		}
	}
	join := func(dir, name string) string {
		if local {
			return filepath.Join(dir, name)
		}
		return JoinSFTPPath(osFamily, dir, name)
	}
	exists := func(pth string) bool {
		if local {
			_, err := os.Lstat(pth)
			return err == nil
		}
		_, err := sc.Lstat(pth)
		return err == nil
	}
	mkdir := func(pth string) error {
		if local {
			return os.MkdirAll(pth, 0o755)
		}
		return sc.MkdirAll(pth)
	}

	// Plan: resolve top-level names, then walk folders.
	var items []uploadItem
	var dirs []string
	var total int64
	for _, lp := range localPaths {
		st, err := os.Stat(lp)
		if err != nil {
			return 0, apperr.Wrap(err, "sshpool.stat_failed", "cannot read {path}", "path", lp)
		}
		name := filepath.Base(filepath.Clean(lp))
		target := join(remoteDir, name)
		if exists(target) {
			switch conflict {
			case ConflictSkip:
				continue
			case ConflictRename:
				name = FreeName(name, func(n string) bool { return exists(join(remoteDir, n)) })
				target = join(remoteDir, name)
			default: // overwrite: files are replaced, folders are merged
			}
		}
		if !st.IsDir() {
			items = append(items, uploadItem{local: lp, remote: target, size: st.Size()})
			total += st.Size()
			continue
		}
		root := lp
		walkErr := filepath.WalkDir(root, func(fp string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(root, fp)
			rp := target
			if rel != "." {
				rp = join(target, filepath.ToSlash(rel))
			}
			if d.IsDir() {
				dirs = append(dirs, rp)
				return nil
			}
			if !d.Type().IsRegular() {
				return nil // skip symlinks, sockets, devices
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			items = append(items, uploadItem{local: fp, remote: rp, size: info.Size()})
			total += info.Size()
			return nil
		})
		if walkErr != nil {
			return 0, walkErr
		}
	}
	for _, d := range dirs {
		if err := mkdir(d); err != nil {
			return 0, apperr.Wrap(err, "sshpool.mkdir_failed", "failed to create directory {path}", "path", d)
		}
	}

	agg := newBatchProgress(taskID, "upload", len(items), total, onProgress)
	for i, it := range items {
		if err := ctx.Err(); err != nil {
			agg.finish(err)
			return i, err
		}
		agg.startFile(i, it.size)
		var err error
		if local {
			err = copyLocalFileWithProgress(ctx, it.local, it.remote, taskID, "upload", agg.fileCB)
		} else {
			err = uploadOne(ctx, sc, it.local, it.remote, taskID, agg.fileCB)
		}
		if err != nil {
			agg.finish(err)
			return i, err
		}
	}
	agg.finish(nil)
	return len(items), nil
}

func uploadOne(ctx context.Context, sc *sftp.Client, localPath, remotePath, taskID string, cb func(TransferProgress)) error {
	src, err := os.Open(localPath)
	if err != nil {
		return err
	}
	defer src.Close()
	st, err := src.Stat()
	if err != nil {
		return err
	}
	dst, err := sc.OpenFile(remotePath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
	if err != nil {
		return apperr.Wrap(err, "sshpool.write_file_failed", "failed to write file {path}", "path", remotePath)
	}
	stop := context.AfterFunc(ctx, func() { _ = dst.Close() })
	defer stop()
	defer dst.Close()
	if err := copyWithProgress(ctx, dst, src, st.Size(), taskID, filepath.Base(localPath), "upload", cb); err != nil {
		if ctx.Err() != nil {
			_ = sc.Remove(remotePath)
		}
		return err
	}
	return nil
}

// batchProgress folds per-file progress into one batch-wide figure so the bar
// moves monotonically from 0 to 100 across many files.
type batchProgress struct {
	taskID, dir string
	files       int
	total       int64
	doneBytes   int64 // bytes of finished files
	curSize     int64
	curDone     int64
	index       int
	lastName    string
	inFile      bool
	out         func(TransferProgress)
}

// autoCB is fileCB for callers that do not announce file boundaries: a new file
// is detected when the per-file counter restarts or the name changes, and a
// per-file Done event closes the current file.
func (b *batchProgress) autoCB(tp TransferProgress) {
	if b.inFile && (tp.Transferred < b.curDone || (tp.Filename != "" && tp.Filename != b.lastName)) {
		b.closeFile()
	}
	b.inFile = true
	done := tp.Done
	tp.Done = false
	b.fileCB(tp)
	if done {
		b.closeFile()
	}
}

func (b *batchProgress) closeFile() {
	b.doneBytes += b.curDone
	b.curDone = 0
	b.inFile = false
	if b.index < b.files-1 {
		b.index++
	}
}

// scanRemoteSize totals the bytes and regular files under paths (following
// the same rules as the download walk). It gives up past limit entries and
// returns ok=false, in which case progress falls back to file counts.
func scanRemoteSize(sc *sftp.Client, paths []string, limit int) (total int64, files int, ok bool) {
	seen := 0
	for _, root := range paths {
		w := sc.Walk(root)
		for w.Step() {
			if w.Err() != nil {
				continue
			}
			seen++
			if seen > limit {
				return 0, 0, false
			}
			st := w.Stat()
			if st.Mode().IsRegular() {
				total += st.Size()
				files++
			}
		}
	}
	return total, files, true
}

func scanLocalSize(paths []string, limit int) (total int64, files int, ok bool) {
	seen := 0
	for _, root := range paths {
		_ = filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			seen++
			if seen > limit {
				return filepath.SkipAll
			}
			if d.Type().IsRegular() {
				if info, e := d.Info(); e == nil {
					total += info.Size()
					files++
				}
			}
			return nil
		})
	}
	return total, files, seen <= limit
}

func newBatchProgress(taskID, dir string, files int, total int64, out func(TransferProgress)) *batchProgress {
	return &batchProgress{taskID: taskID, dir: dir, files: files, total: total, out: out}
}

func (b *batchProgress) startFile(i int, size int64) {
	b.doneBytes += b.curSize
	b.curSize, b.curDone, b.index = size, 0, i
}

func (b *batchProgress) fileCB(tp TransferProgress) {
	if b.out == nil {
		return
	}
	b.curDone = tp.Transferred
	if tp.Filename != "" {
		b.lastName = tp.Filename
	}
	moved := b.doneBytes + b.curDone
	pct := 0
	if b.total > 0 {
		pct = int(moved * 100 / b.total)
	} else if b.files > 0 {
		pct = b.index * 100 / b.files
	}
	if pct > 99 {
		pct = 99 // 100 is reserved for the final event
	}
	b.out(TransferProgress{
		TaskID:      b.taskID,
		Filename:    b.lastName,
		Direction:   b.dir,
		Transferred: moved,
		Total:       b.total,
		Pct:         pct,
		SpeedBps:    tp.SpeedBps,
		FileIndex:   b.index + 1,
		FileTotal:   b.files,
	})
}

func (b *batchProgress) finish(err error) {
	if b.out == nil {
		return
	}
	tp := TransferProgress{TaskID: b.taskID, Filename: b.lastName, Direction: b.dir, FileIndex: b.files, FileTotal: b.files, Done: true, Total: b.total}
	switch {
	case err == nil:
		tp.Pct, tp.Transferred = 100, b.total
	case errors.Is(err, context.Canceled):
		tp.Canceled = true
	default:
		tp.Err, tp.ErrInfo = err.Error(), apperr.ToPayload(err)
	}
	b.out(tp)
}
