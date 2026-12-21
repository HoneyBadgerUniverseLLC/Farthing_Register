// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

package storage

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/James-HoneyBadger/honey-ledger/pkg/settings"
)

type testStorageObject struct {
	*strings.Reader
}

func (testStorageObject) Close() error {
	return nil
}

func TestLocalFileSystemObjectStorage_PrivatePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX file modes are not enforced on Windows")
	}

	rootPath := t.TempDir()
	objectStorage, err := NewLocalFileSystemObjectStorage(&settings.Config{LocalFileSystemPath: rootPath}, "pictures")
	assert.NoError(t, err)

	err = objectStorage.Save(nil, "user/avatar.png", testStorageObject{strings.NewReader("image-data")})
	assert.NoError(t, err)

	storageRootInfo, err := os.Stat(rootPath)
	assert.NoError(t, err)
	assert.Equal(t, os.FileMode(0750), storageRootInfo.Mode().Perm())

	rootInfo, err := os.Stat(filepath.Join(rootPath, "pictures"))
	assert.NoError(t, err)
	assert.Equal(t, os.FileMode(0750), rootInfo.Mode().Perm())

	dirInfo, err := os.Stat(filepath.Join(rootPath, "pictures", "user"))
	assert.NoError(t, err)
	// MkdirAll applies the process umask. A private 0700 directory is valid;
	// require owner access and prohibit every permission broader than 0750.
	assert.Equal(t, os.FileMode(0700), dirInfo.Mode().Perm()&0700)
	assert.Zero(t, dirInfo.Mode().Perm()&0027)

	fileInfo, err := os.Stat(filepath.Join(rootPath, "pictures", "user", "avatar.png"))
	assert.NoError(t, err)
	assert.Equal(t, os.FileMode(0600), fileInfo.Mode().Perm())
}

type interruptedStorageObject struct {
	Reader *strings.Reader
}

func (o interruptedStorageObject) Read(p []byte) (int, error) {
	n, _ := o.Reader.Read(p)
	return n, errors.New("interrupted object")
}

func (o interruptedStorageObject) Seek(offset int64, whence int) (int64, error) {
	return o.Reader.Seek(offset, whence)
}

func (o interruptedStorageObject) Close() error {
	return nil
}

func TestLocalStorageRejectsUnsafePathsAndPreservesPreviousFile(t *testing.T) {
	root := t.TempDir()
	storage, err := NewLocalFileSystemObjectStorage(&settings.Config{LocalFileSystemPath: root}, "pictures")
	if !assert.NoError(t, err) {
		return
	}
	assert.NoError(t, storage.Save(nil, "a.txt", testStorageObject{strings.NewReader("original")}))
	assert.Error(t, storage.Save(nil, "a.txt", interruptedStorageObject{strings.NewReader("partial")}))
	f, err := storage.Read(nil, "a.txt")
	if !assert.NoError(t, err) {
		return
	}
	data, err := io.ReadAll(f)
	assert.NoError(t, err)
	assert.NoError(t, f.Close())
	assert.Equal(t, "original", string(data))
	for _, name := range []string{"", ".", "../escape", "a/../a.txt", "/absolute", "a\\\\b", "file:stream"} {
		assert.Error(t, storage.Save(nil, name, testStorageObject{strings.NewReader("bad")}), name)
		_, err := storage.Exists(nil, name)
		assert.Error(t, err, name)
		_, err = storage.Read(nil, name)
		assert.Error(t, err, name)
		assert.Error(t, storage.Delete(nil, name), name)
	}
	assert.NoError(t, storage.Save(nil, "a.txt", testStorageObject{strings.NewReader("replacement")}))
	content, err := os.ReadFile(filepath.Join(root, "pictures", "a.txt"))
	assert.NoError(t, err)
	assert.Equal(t, "replacement", string(content))
	entries, err := os.ReadDir(filepath.Join(root, "pictures"))
	assert.NoError(t, err)
	assert.Len(t, entries, 1)
}

func TestLocalStorageRejectsSymlinkEscape(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	storage, err := NewLocalFileSystemObjectStorage(&settings.Config{LocalFileSystemPath: root}, "pictures")
	if !assert.NoError(t, err) {
		return
	}
	assert.NoError(t, os.WriteFile(filepath.Join(outside, "private"), []byte("outside"), 0600))
	if err := os.Symlink(outside, filepath.Join(root, "pictures", "redirect")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	assert.Error(t, storage.Save(nil, "redirect/private", testStorageObject{strings.NewReader("bad")}))
	_, err = storage.Read(nil, "redirect/private")
	assert.Error(t, err)
	assert.Error(t, storage.Delete(nil, "redirect/private"))
	content, err := os.ReadFile(filepath.Join(outside, "private"))
	assert.NoError(t, err)
	assert.Equal(t, "outside", string(content))
}
