// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: Copyright (c) 2024 Matthew Penner

package ufs

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/dsoprea/go-ext4"
)

// VDiskFS implements the Filesystem interface for virtual disk files.
// It provides direct access to EXT4 filesystems within .raw disk files.
type VDiskFS struct {
	diskPath string
	ext4FS   *ext4.Filesystem
	basePath string
}

// NewVDiskFS creates a new VDiskFS instance for the given disk file.
func NewVDiskFS(diskPath string) (*VDiskFS, error) {
	// Open the disk file
	file, err := os.Open(diskPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open disk file: %w", err)
	}
	defer file.Close()

	// Initialize EXT4 filesystem
	ext4FS, err := ext4.NewFilesystemFromFile(file)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize EXT4 filesystem: %w", err)
	}

	return &VDiskFS{
		diskPath: diskPath,
		ext4FS:   ext4FS,
		basePath: filepath.Dir(diskPath),
	}, nil
}

// BasePath returns the base path for this filesystem (the disk file path).
func (vfs *VDiskFS) BasePath() string {
	return vfs.diskPath
}

// Join joins path elements and cleans the result.
func (vfs *VDiskFS) Join(elements ...string) string {
	return filepath.Clean(filepath.Join(elements...))
}

// OpenFile opens a file within the virtual disk filesystem.
func (vfs *VDiskFS) OpenFile(name string, flag int, perm FileMode) (File, error) {
	// Normalize path
	name = strings.TrimPrefix(name, "/")
	if name == "" {
		name = "."
	}

	// For write operations, we need to implement a custom file wrapper
	if flag&(os.O_WRONLY|os.O_RDWR|os.O_CREATE) != 0 {
		return vfs.openFileForWrite(name, flag, perm)
	}

	// For read operations, use EXT4 filesystem
	file, err := vfs.ext4FS.OpenFile(name)
	if err != nil {
		return nil, &PathError{Op: "open", Path: name, Err: err}
	}

	return &vdiskFile{
		file: file,
		name: name,
		vfs:  vfs,
	}, nil
}

// openFileForWrite handles write operations by creating a temporary file
// and syncing changes back to the disk image.
func (vfs *VDiskFS) openFileForWrite(name string, flag int, perm FileMode) (File, error) {
	// Create a temporary file for write operations
	tmpFile, err := os.CreateTemp("", "vdisk-write-*")
	if err != nil {
		return nil, &PathError{Op: "create", Path: name, Err: err}
	}

	// If the file exists, copy its contents to the temporary file
	if flag&os.O_CREATE == 0 || flag&os.O_EXCL == 0 {
		if existingFile, err := vfs.ext4FS.OpenFile(name); err == nil {
			_, copyErr := io.Copy(tmpFile, existingFile)
			existingFile.Close()
			if copyErr != nil {
				tmpFile.Close()
				os.Remove(tmpFile.Name())
				return nil, &PathError{Op: "copy", Path: name, Err: copyErr}
			}
			tmpFile.Seek(0, io.SeekStart)
		}
	}

	return &vdiskWriteFile{
		File:     tmpFile,
		name:     name,
		vfs:      vfs,
		tempPath: tmpFile.Name(),
	}, nil
}

// Stat returns file information for the given path.
func (vfs *VDiskFS) Stat(name string) (FileInfo, error) {
	name = strings.TrimPrefix(name, "/")
	if name == "" {
		name = "."
	}

	info, err := vfs.ext4FS.Stat(name)
	if err != nil {
		return nil, &PathError{Op: "stat", Path: name, Err: err}
	}

	return &vdiskFileInfo{
		name:    filepath.Base(name),
		size:    info.Size(),
		mode:    FileMode(info.Mode()),
		modTime: info.ModTime(),
		isDir:   info.IsDir(),
	}, nil
}

// Lstat returns file information for the given path (same as Stat for VDiskFS).
func (vfs *VDiskFS) Lstat(name string) (FileInfo, error) {
	return vfs.Stat(name)
}

// ReadDir reads the directory entries for the given path.
func (vfs *VDiskFS) ReadDir(name string) ([]DirEntry, error) {
	name = strings.TrimPrefix(name, "/")
	if name == "" {
		name = "."
	}

	entries, err := vfs.ext4FS.ReadDir(name)
	if err != nil {
		return nil, &PathError{Op: "readdir", Path: name, Err: err}
	}

	result := make([]DirEntry, len(entries))
	for i, entry := range entries {
		result[i] = &vdiskDirEntry{
			name:  entry.Name(),
			isDir: entry.IsDir(),
			typ:   entry.Type(),
		}
	}

	return result, nil
}

// Mkdir creates a directory within the virtual disk filesystem.
func (vfs *VDiskFS) Mkdir(name string, perm FileMode) error {
	name = strings.TrimPrefix(name, "/")
	err := vfs.ext4FS.Mkdir(name, os.FileMode(perm))
	if err != nil {
		return &PathError{Op: "mkdir", Path: name, Err: err}
	}
	return nil
}

// MkdirAll creates a directory path within the virtual disk filesystem.
func (vfs *VDiskFS) MkdirAll(name string, perm FileMode) error {
	name = strings.TrimPrefix(name, "/")
	err := vfs.ext4FS.MkdirAll(name, os.FileMode(perm))
	if err != nil {
		return &PathError{Op: "mkdirall", Path: name, Err: err}
	}
	return nil
}

// Remove removes a file or directory from the virtual disk filesystem.
func (vfs *VDiskFS) Remove(name string) error {
	name = strings.TrimPrefix(name, "/")
	err := vfs.ext4FS.Remove(name)
	if err != nil {
		return &PathError{Op: "remove", Path: name, Err: err}
	}
	return nil
}

// RemoveAll removes a path and any children from the virtual disk filesystem.
func (vfs *VDiskFS) RemoveAll(name string) error {
	name = strings.TrimPrefix(name, "/")
	err := vfs.ext4FS.RemoveAll(name)
	if err != nil {
		return &PathError{Op: "removeall", Path: name, Err: err}
	}
	return nil
}

// Rename renames a file or directory within the virtual disk filesystem.
func (vfs *VDiskFS) Rename(oldname, newname string) error {
	oldname = strings.TrimPrefix(oldname, "/")
	newname = strings.TrimPrefix(newname, "/")
	err := vfs.ext4FS.Rename(oldname, newname)
	if err != nil {
		return &LinkError{Op: "rename", Old: oldname, New: newname, Err: err}
	}
	return nil
}

// Chmod changes the permissions of a file or directory.
func (vfs *VDiskFS) Chmod(name string, mode FileMode) error {
	name = strings.TrimPrefix(name, "/")
	err := vfs.ext4FS.Chmod(name, os.FileMode(mode))
	if err != nil {
		return &PathError{Op: "chmod", Path: name, Err: err}
	}
	return nil
}

// Chown changes the owner of a file or directory.
func (vfs *VDiskFS) Chown(name string, uid, gid int) error {
	name = strings.TrimPrefix(name, "/")
	err := vfs.ext4FS.Chown(name, uid, gid)
	if err != nil {
		return &PathError{Op: "chown", Path: name, Err: err}
	}
	return nil
}

// Lchown changes the owner of a file or directory (same as Chown for VDiskFS).
func (vfs *VDiskFS) Lchown(name string, uid, gid int) error {
	return vfs.Chown(name, uid, gid)
}

// Symlink creates a symbolic link.
func (vfs *VDiskFS) Symlink(oldname, newname string) error {
	oldname = strings.TrimPrefix(oldname, "/")
	newname = strings.TrimPrefix(newname, "/")
	err := vfs.ext4FS.Symlink(oldname, newname)
	if err != nil {
		return &LinkError{Op: "symlink", Old: oldname, New: newname, Err: err}
	}
	return nil
}

// Readlink reads the value of a symbolic link.
func (vfs *VDiskFS) Readlink(name string) (string, error) {
	name = strings.TrimPrefix(name, "/")
	target, err := vfs.ext4FS.Readlink(name)
	if err != nil {
		return "", &PathError{Op: "readlink", Path: name, Err: err}
	}
	return target, nil
}

// WalkDir walks the file tree rooted at root, calling fn for each file or directory.
func (vfs *VDiskFS) WalkDir(root string, fn WalkDirFunc) error {
	root = strings.TrimPrefix(root, "/")
	if root == "" {
		root = "."
	}

	return vfs.walkDir(root, fn)
}

func (vfs *VDiskFS) walkDir(path string, fn WalkDirFunc) error {
	info, err := vfs.Stat(path)
	if err != nil {
		err = fn(path, nil, err)
	} else {
		dirEntry := &vdiskDirEntry{
			name:  filepath.Base(path),
			isDir: info.IsDir(),
			typ:   info.Mode().Type(),
		}
		err = fn(path, dirEntry, nil)
	}

	if err != nil || !info.IsDir() {
		return err
	}

	entries, err := vfs.ReadDir(path)
	if err != nil {
		return fn(path, nil, err)
	}

	for _, entry := range entries {
		childPath := filepath.Join(path, entry.Name())
		if err := vfs.walkDir(childPath, fn); err != nil {
			return err
		}
	}

	return nil
}

// vdiskFile implements the File interface for virtual disk files.
type vdiskFile struct {
	file io.ReadCloser
	name string
	vfs  *VDiskFS
}

func (f *vdiskFile) Read(b []byte) (int, error) {
	return f.file.Read(b)
}

func (f *vdiskFile) Close() error {
	return f.file.Close()
}

func (f *vdiskFile) Stat() (FileInfo, error) {
	return f.vfs.Stat(f.name)
}

// vdiskWriteFile implements the File interface for write operations.
type vdiskWriteFile struct {
	*os.File
	name     string
	vfs      *VDiskFS
	tempPath string
}

func (f *vdiskWriteFile) Close() error {
	defer os.Remove(f.tempPath)

	// Sync the temporary file back to the disk image
	if err := f.File.Sync(); err != nil {
		f.File.Close()
		return err
	}

	if err := f.File.Close(); err != nil {
		return err
	}

	// Copy the temporary file content back to the virtual disk
	tempFile, err := os.Open(f.tempPath)
	if err != nil {
		return err
	}
	defer tempFile.Close()

	return f.vfs.ext4FS.WriteFile(f.name, tempFile)
}

// vdiskFileInfo implements the FileInfo interface.
type vdiskFileInfo struct {
	name    string
	size    int64
	mode    FileMode
	modTime time.Time
	isDir   bool
}

func (fi *vdiskFileInfo) Name() string       { return fi.name }
func (fi *vdiskFileInfo) Size() int64        { return fi.size }
func (fi *vdiskFileInfo) Mode() FileMode     { return fi.mode }
func (fi *vdiskFileInfo) ModTime() time.Time { return fi.modTime }
func (fi *vdiskFileInfo) IsDir() bool        { return fi.isDir }
func (fi *vdiskFileInfo) Sys() interface{}   { return nil }

// vdiskDirEntry implements the DirEntry interface.
type vdiskDirEntry struct {
	name  string
	isDir bool
	typ   FileMode
}

func (de *vdiskDirEntry) Name() string               { return de.name }
func (de *vdiskDirEntry) IsDir() bool                { return de.isDir }
func (de *vdiskDirEntry) Type() FileMode             { return de.typ }
func (de *vdiskDirEntry) Info() (FileInfo, error) {
	// Return basic info - full stat would require VFS access
	return &vdiskFileInfo{
		name:  de.name,
		isDir: de.isDir,
		mode:  de.typ,
	}, nil
}

// Error types for VDiskFS operations
type PathError struct {
	Op   string
	Path string
	Err  error
}

func (e *PathError) Error() string {
	return e.Op + " " + e.Path + ": " + e.Err.Error()
}

func (e *PathError) Unwrap() error {
	return e.Err
}

type LinkError struct {
	Op  string
	Old string
	New string
	Err error
}

func (e *LinkError) Error() string {
	return e.Op + " " + e.Old + " " + e.New + ": " + e.Err.Error()
}

func (e *LinkError) Unwrap() error {
	return e.Err
}

// Ensure VDiskFS implements the Filesystem interface
var _ Filesystem = (*VDiskFS)(nil)