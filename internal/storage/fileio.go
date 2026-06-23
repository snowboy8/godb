package storage

import (
	"errors"
	"os"
	"path/filepath"
)

func ensureParentDir(path string, create bool) error {
	dir := filepath.Dir(path)
	if dir == "" || dir == "." {
		return nil
	}
	if !create {
		_, err := os.Stat(dir)
		return err
	}
	return os.MkdirAll(dir, 0o755)
}

func readFileOrEmpty(path string) ([]byte, bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, true, nil
		}
		return nil, false, err
	}
	return data, false, nil
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if dir == "" {
		dir = "."
	}

	base := filepath.Base(path)
	pattern := base + ".tmp-*"
	tempFile, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return err
	}
	tempPath := tempFile.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tempPath)
		}
	}()

	if _, err := tempFile.Write(data); err != nil {
		_ = tempFile.Close()
		return err
	}
	if err := tempFile.Sync(); err != nil {
		_ = tempFile.Close()
		return err
	}
	if err := tempFile.Close(); err != nil {
		return err
	}

	if err := os.Rename(tempPath, path); err != nil {
		if removeErr := os.Remove(path); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			return err
		}
		if retryErr := os.Rename(tempPath, path); retryErr != nil {
			return retryErr
		}
	}

	cleanup = false
	return nil
}

func writeFileDirect(path string, data []byte) error {
	return os.WriteFile(path, data, 0o644)
}
