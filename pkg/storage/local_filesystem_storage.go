// SPDX-FileCopyrightText: 2020-2026 MaysWind (i@mayswind.net)
// SPDX-FileCopyrightText: 2026 Honey Badger Universe LLC (modifications)
// SPDX-License-Identifier: GPL-3.0-or-later

package storage

import (
	"crypto/rand"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/James-HoneyBadger/honey-ledger/pkg/core"
	"github.com/James-HoneyBadger/honey-ledger/pkg/settings"
)

// LocalFileSystemObjectStorage represents local file system object storage
type LocalFileSystemObjectStorage struct {
	rootPath string
}

// NewLocalFileSystemObjectStorage returns a local file system object storage
func NewLocalFileSystemObjectStorage(config *settings.Config, pathPrefix string) (*LocalFileSystemObjectStorage, error) {
	if err := os.MkdirAll(config.LocalFileSystemPath, 0750); err != nil {
		return nil, err
	}

	if err := os.Chmod(config.LocalFileSystemPath, 0750); err != nil {
		return nil, err
	}

	storage := &LocalFileSystemObjectStorage{
		rootPath: filepath.Join(config.LocalFileSystemPath, pathPrefix),
	}

	if err := os.MkdirAll(storage.rootPath, 0750); err != nil {
		return nil, err
	}

	if err := os.Chmod(storage.rootPath, 0750); err != nil {
		return nil, err
	}

	return storage, nil
}

// openObjectRoot keeps object operations inside their configured directory.
func (s *LocalFileSystemObjectStorage) openObjectRoot(name string) (*os.Root, string, error) {
	if !fs.ValidPath(name) || name == "." || strings.ContainsAny(name, "\\\\:") {
		return nil, "", fmt.Errorf("invalid object path")
	}
	local, err := filepath.Localize(name)
	if err != nil {
		return nil, "", err
	}
	info, err := os.Lstat(s.rootPath)
	if err != nil {
		return nil, "", err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, "", fmt.Errorf("unsafe object storage root")
	}
	root, err := os.OpenRoot(s.rootPath)
	return root, local, err
}

func regularObject(root *os.Root, name string) (bool, error) {
	info, err := root.Lstat(name)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() {
		return false, fmt.Errorf("object is not a regular file")
	}
	return true, nil
}

// Exists returns whether the file exists
func (s *LocalFileSystemObjectStorage) Exists(ctx core.Context, name string) (bool, error) {
	root, local, err := s.openObjectRoot(name)
	if err != nil {
		return false, err
	}
	defer root.Close()
	return regularObject(root, local)
}

// Read returns the object instance according to specified the file path
func (s *LocalFileSystemObjectStorage) Read(ctx core.Context, name string) (ObjectInStorage, error) {
	root, local, err := s.openObjectRoot(name)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	exists, err := regularObject(root, local)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, os.ErrNotExist
	}
	return root.Open(local)
}

// Save publishes a complete private file only after the copy and sync succeed.
func (s *LocalFileSystemObjectStorage) Save(ctx core.Context, name string, object ObjectInStorage) error {
	root, local, err := s.openObjectRoot(name)
	if err != nil {
		return err
	}
	defer root.Close()

	targetDir := filepath.Dir(local)
	if err := root.MkdirAll(targetDir, 0750); err != nil {
		return err
	}
	if _, err := regularObject(root, local); err != nil {
		return err
	}

	tempName := filepath.Join(targetDir, ".object-"+rand.Text())
	targetFile, err := root.OpenFile(tempName, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer root.Remove(tempName)
	if _, err := io.Copy(targetFile, object); err != nil {
		_ = targetFile.Close()
		return err
	}
	if err := targetFile.Sync(); err != nil {
		_ = targetFile.Close()
		return err
	}
	if err := targetFile.Close(); err != nil {
		return err
	}
	return root.Rename(tempName, local)
}

// Delete returns whether delete the object according to specified the file path successfully
func (s *LocalFileSystemObjectStorage) Delete(ctx core.Context, name string) error {
	root, local, err := s.openObjectRoot(name)
	if err != nil {
		return err
	}
	defer root.Close()
	exists, err := regularObject(root, local)
	if err != nil {
		return err
	}
	if !exists {
		return os.ErrNotExist
	}
	return root.Remove(local)
}
