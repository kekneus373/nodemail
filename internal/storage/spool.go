package storage

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

func EnsureDirectories(paths ...string) error {
	for _, path := range paths {
		if err := os.MkdirAll(path, 0o700); err != nil {
			return fmt.Errorf("create directory %q: %w", path, err)
		}
	}
	return nil
}

func StageFile(source, destinationDir string) (string, string, int64, error) {
	in, err := os.Open(source)
	if err != nil {
		return "", "", 0, err
	}
	defer in.Close()

	info, err := in.Stat()
	if err != nil {
		return "", "", 0, err
	}
	if !info.Mode().IsRegular() {
		return "", "", 0, fmt.Errorf("source is not a regular file")
	}

	hasher := sha256.New()
	tmp, err := os.CreateTemp(destinationDir, ".stage-*")
	if err != nil {
		return "", "", 0, err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return "", "", 0, err
	}
	multi := io.MultiWriter(tmp, hasher)
	if _, err := io.Copy(multi, in); err != nil {
		tmp.Close()
		return "", "", 0, err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return "", "", 0, err
	}
	if err := tmp.Close(); err != nil {
		return "", "", 0, err
	}

	checksum := hex.EncodeToString(hasher.Sum(nil))
	finalName := checksum + filepath.Ext(info.Name())
	destination := filepath.Join(destinationDir, finalName)
	if err := os.Rename(tmpName, destination); err != nil {
		return "", "", 0, err
	}
	return destination, checksum, info.Size(), nil
}
