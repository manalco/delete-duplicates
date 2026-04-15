package scanner

import (
	"crypto/sha256"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"time"
)

// FileInfo holds metadata and hash for a single file.
type FileInfo struct {
	Path    string
	Size    int64
	ModTime time.Time
	Hash    string
}

// Scan walks dir and returns FileInfo for every readable file.
// Unreadable files are skipped with a warning when verbose is true.
func Scan(dir string, recursive bool, verbose bool) ([]FileInfo, error) {
	var files []FileInfo

	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			if verbose {
				slog.Warn("skipping path", "path", path, "error", err)
			}
			return nil
		}
		if info.IsDir() {
			if !recursive && path != dir {
				return filepath.SkipDir
			}
			return nil
		}
		hash, err := hashFile(path)
		if err != nil {
			if verbose {
				slog.Warn("cannot hash file", "path", path, "error", err)
			}
			return nil
		}
		files = append(files, FileInfo{
			Path:    path,
			Size:    info.Size(),
			ModTime: info.ModTime(),
			Hash:    hash,
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return files, nil
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}
