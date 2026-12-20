package agentvault

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/pkg/sftp"
)

func (s *Server) handleSFTPTransfer(req RPCRequest) RPCResponse {
	s.mu.Lock()
	entry, ok := s.sessions[req.Ticket]
	if ok {
		delete(s.sessions, req.Ticket)
	}
	pool := s.pool
	s.mu.Unlock()

	if !ok || time.Now().After(entry.expiresAt) {
		return RPCResponse{OK: false, Error: "session ticket 无效或已过期"}
	}
	if err := s.vault.RequireUnlocked(); err != nil {
		return RPCResponse{OK: false, Error: err.Error()}
	}
	if pool == nil {
		return RPCResponse{OK: false, Error: "SSH 连接池未初始化"}
	}
	if len(req.LocalPaths) == 0 {
		return RPCResponse{OK: false, Error: "缺少传输路径参数"}
	}

	s.vault.BeginActiveOp()
	defer s.vault.EndActiveOp()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	sc, err := pool.GetSFTP(ctx, entry.hostID)
	cancel()
	if err != nil {
		return RPCResponse{OK: false, Error: err.Error()}
	}

	switch req.Direction {
	case "upload":
		if err := SFTPUploadAll(sc, req.LocalPaths, req.RemotePath, req.Recursive); err != nil {
			return RPCResponse{OK: false, Error: err.Error()}
		}
		return RPCResponse{OK: true}
	case "download":
		if len(req.LocalPaths) != 1 {
			return RPCResponse{OK: false, Error: "下载目标必须是单个本地路径"}
		}
		remotePaths := req.RemotePaths
		if len(remotePaths) == 0 {
			remotePaths = []string{req.RemotePath}
		}
		if err := SFTPDownloadAll(sc, remotePaths, req.LocalPaths[0], req.LocalIsDir, req.Recursive); err != nil {
			return RPCResponse{OK: false, Error: err.Error()}
		}
		return RPCResponse{OK: true}
	default:
		return RPCResponse{OK: false, Error: "不支持的传输方向"}
	}
}

func safeLocalChild(parent, name string) (string, error) {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
		return "", fmt.Errorf("非法的远端文件名: %q", name)
	}
	joined := filepath.Join(parent, name)
	rel, err := filepath.Rel(parent, joined)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("非法的目标路径: %q", name)
	}
	return joined, nil
}

func resolveRemotePath(sc *sftp.Client, p string) string {
	if p == "" || p == "." {
		if wd, err := sc.Getwd(); err == nil {
			return wd
		}
		return "."
	}
	if strings.HasPrefix(p, "~/") {
		if wd, err := sc.Getwd(); err == nil {
			return path.Join(wd, strings.TrimPrefix(p, "~/"))
		}
	}
	if p == "~" {
		if wd, err := sc.Getwd(); err == nil {
			return wd
		}
	}
	return p
}

func SFTPUploadAll(sc *sftp.Client, localPaths []string, remoteDst string, recursive bool) error {
	return sftpUploadAll(sc, localPaths, remoteDst, recursive)
}

func SFTPDownloadAll(sc *sftp.Client, remoteSrcs []string, localDst string, localIsDirHint, recursive bool) error {
	if len(remoteSrcs) == 0 {
		return errors.New("缺少远端源路径")
	}
	lInfo, lErr := os.Stat(localDst)
	localIsDir := localIsDirHint || (lErr == nil && lInfo.IsDir()) || strings.HasSuffix(localDst, string(os.PathSeparator)) || strings.HasSuffix(localDst, "/")
	if len(remoteSrcs) > 1 {
		if lErr == nil && !lInfo.IsDir() {
			return fmt.Errorf("下载多个文件时目标 %s 必须是目录", localDst)
		}
		if err := os.MkdirAll(localDst, 0o755); err != nil {
			return err
		}
		localIsDir = true
	} else if localIsDir {
		if err := os.MkdirAll(localDst, 0o755); err != nil {
			return err
		}
	}
	for _, rSrc := range remoteSrcs {
		if err := sftpDownloadOne(sc, rSrc, localDst, localIsDir, recursive); err != nil {
			return err
		}
	}
	return nil
}

func sftpUploadAll(sc *sftp.Client, localPaths []string, remoteDst string, recursive bool) error {
	remoteDst = resolveRemotePath(sc, remoteDst)
	dstInfo, dstErr := sc.Stat(remoteDst)
	dstIsDir := (dstErr == nil && dstInfo.IsDir()) || strings.HasSuffix(remoteDst, "/") || len(localPaths) > 1
	if dstIsDir {
		if err := sc.MkdirAll(remoteDst); err != nil {
			return fmt.Errorf("创建远端目录 %s 失败: %w", remoteDst, err)
		}
	}

	for _, lp := range localPaths {
		info, err := os.Stat(lp)
		if err != nil {
			return err
		}
		if info.IsDir() {
			if !recursive {
				return fmt.Errorf("%s 是目录，请加 -r 参数递归传输", lp)
			}
			targetDir := remoteDst
			if dstIsDir {
				targetDir = path.Join(remoteDst, filepath.Base(lp))
			}
			if err := sftpUploadDir(sc, lp, targetDir); err != nil {
				return err
			}
		} else {
			targetFile := remoteDst
			if dstIsDir {
				targetFile = path.Join(remoteDst, filepath.Base(lp))
			}
			if err := sftpUploadFile(sc, lp, targetFile, info.Mode()); err != nil {
				return err
			}
		}
	}
	return nil
}

func sftpUploadDir(sc *sftp.Client, localDir, remoteDir string) error {
	if err := sc.MkdirAll(remoteDir); err != nil {
		return err
	}
	return filepath.Walk(localDir, func(curr string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(localDir, curr)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		rPath := path.Join(remoteDir, filepath.ToSlash(rel))
		if info.IsDir() {
			return sc.MkdirAll(rPath)
		}
		return sftpUploadFile(sc, curr, rPath, info.Mode())
	})
}

func sftpUploadFile(sc *sftp.Client, localFile, remoteFile string, mode os.FileMode) error {
	src, err := os.Open(localFile)
	if err != nil {
		return err
	}
	defer src.Close()

	if dir := path.Dir(remoteFile); dir != "" && dir != "." {
		_ = sc.MkdirAll(dir)
	}
	dst, err := sc.OpenFile(remoteFile, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
	if err != nil {
		return fmt.Errorf("写入远端文件 %s 失败: %w", remoteFile, err)
	}
	if _, err := io.Copy(dst, src); err != nil {
		_ = dst.Close()
		return err
	}
	if err := dst.Close(); err != nil {
		return err
	}
	_ = sc.Chmod(remoteFile, mode.Perm())
	return nil
}

func sftpDownloadOne(sc *sftp.Client, remoteSrc, localDst string, localIsDir, recursive bool) error {
	remoteSrc = resolveRemotePath(sc, remoteSrc)
	rInfo, err := sc.Stat(remoteSrc)
	if err != nil {
		return fmt.Errorf("读取远端路径 %s 失败: %w", remoteSrc, err)
	}
	base := path.Base(strings.TrimSuffix(remoteSrc, "/"))

	if rInfo.IsDir() {
		if !recursive {
			return errors.New("远端路径是目录，请加 -r 参数递归下载")
		}
		targetDir := localDst
		if localIsDir {
			child, err := safeLocalChild(localDst, base)
			if err != nil {
				return err
			}
			targetDir = child
		}
		return sftpDownloadDir(sc, remoteSrc, targetDir)
	}

	targetFile := localDst
	if localIsDir {
		child, err := safeLocalChild(localDst, base)
		if err != nil {
			return err
		}
		targetFile = child
	}
	return sftpDownloadFile(sc, remoteSrc, targetFile, rInfo.Mode())
}

func sftpDownloadDir(sc *sftp.Client, remoteDir, localDir string) error {
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		return err
	}
	entries, err := sc.ReadDir(remoteDir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		lChild, err := safeLocalChild(localDir, e.Name())
		if err != nil {
			return err
		}
		rChild := path.Join(remoteDir, e.Name())
		if e.IsDir() {
			if err := sftpDownloadDir(sc, rChild, lChild); err != nil {
				return err
			}
		} else {
			if err := sftpDownloadFile(sc, rChild, lChild, e.Mode()); err != nil {
				return err
			}
		}
	}
	return nil
}

func sftpDownloadFile(sc *sftp.Client, remoteFile, localFile string, mode os.FileMode) error {
	src, err := sc.Open(remoteFile)
	if err != nil {
		return err
	}
	defer src.Close()

	if err := os.MkdirAll(filepath.Dir(localFile), 0o755); err != nil {
		return err
	}
	perm := mode.Perm()
	if perm == 0 {
		perm = 0o644
	}
	dst, err := os.OpenFile(localFile, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if _, err := io.Copy(dst, src); err != nil {
		_ = dst.Close()
		return err
	}
	return dst.Close()
}
