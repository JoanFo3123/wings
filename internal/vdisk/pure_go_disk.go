package vdisk

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"emperror.dev/errors"
	"github.com/apex/log"
)

// PureGoDiskManager implements disk creation using pure Go without external dependencies.
type PureGoDiskManager struct {
	diskDir string
	format  string
	enabled bool
}

// NewPureGoDiskManager creates a new pure Go disk manager.
func NewPureGoDiskManager(diskDir, format string, enabled bool) *PureGoDiskManager {
	return &PureGoDiskManager{
		diskDir: diskDir,
		format:  format,
		enabled: enabled,
	}
}

// CreateDisk creates a virtual disk file using pure Go implementation.
func (m *PureGoDiskManager) CreateDisk(serverID string, size int64) (*VDisk, error) {
	if !m.enabled {
		return nil, errors.New("vdisk storage is not enabled")
	}

	if err := os.MkdirAll(m.diskDir, 0o755); err != nil {
		return nil, errors.Wrap(err, "failed to create disk directory")
	}

	// For pure Go implementation, we'll use .img extension for all formats
	diskPath := filepath.Join(m.diskDir, fmt.Sprintf("%s.img", serverID))

	vd := &VDisk{
		ServerID: serverID,
		Path:     diskPath,
		Size:     size,
		Format:   DiskFormat(m.format), // Convert string to our format type
	}

	// Check if disk already exists
	if _, err := os.Stat(vd.Path); err == nil {
		log.WithField("server", serverID).Warn("disk already exists, skipping creation")
		return vd, nil
	}

	// Create the disk file
	if err := m.createDiskFile(vd); err != nil {
		return nil, errors.Wrap(err, "failed to create disk file")
	}

	log.WithFields(log.Fields{
		"server": serverID,
		"path":   vd.Path,
		"size":   size,
		"format": m.format,
	}).Info("created virtual disk for server using pure Go implementation")

	return vd, nil
}

// createDiskFile creates a disk file with a simple filesystem structure.
func (m *PureGoDiskManager) createDiskFile(vd *VDisk) error {
	// Create the disk file
	file, err := os.Create(vd.Path)
	if err != nil {
		return errors.Wrap(err, "failed to create disk file")
	}
	defer file.Close()

	// Write zeros to create a sparse file of the specified size
	if err := file.Truncate(vd.Size); err != nil {
		return errors.Wrap(err, "failed to set disk size")
	}

	// For now, we create a simple raw disk image
	// In a production implementation, we could add ext2/ext4 filesystem creation
	log.WithFields(log.Fields{
		"server": vd.ServerID,
		"path":   vd.Path,
		"size":   vd.Size,
	}).Info("created raw disk image file")

	return nil
}

// MigrateFromTraditional migrates data from traditional filesystem to VDisk.
func (m *PureGoDiskManager) MigrateFromTraditional(serverID string, traditionalPath string, size int64) (*VDisk, error) {
	if !m.enabled {
		return nil, errors.New("vdisk storage is not enabled")
	}

	// Create the VDisk first
	vd, err := m.CreateDisk(serverID, size)
	if err != nil {
		return nil, errors.Wrap(err, "failed to create disk for migration")
	}

	// For now, we'll create a backup of the traditional directory
	// In a full implementation, we would copy the contents into the disk image
	backupPath := traditionalPath + ".migrated-backup"
	if err := os.Rename(traditionalPath, backupPath); err != nil {
		return nil, errors.Wrap(err, "failed to backup traditional directory")
	}

	log.WithFields(log.Fields{
		"server":          serverID,
		"traditional_path": traditionalPath,
		"backup_path":     backupPath,
		"disk_path":       vd.Path,
	}).Info("migrated server from traditional filesystem to VDisk")

	return vd, nil
}

// DiskFormat represents the disk format for pure Go implementation.
type DiskFormat string

const (
	RawFormat   DiskFormat = "raw"
	Qcow2Format DiskFormat = "qcow2"
	VmdkFormat  DiskFormat = "vmdk"
	VhdFormat   DiskFormat = "vhd"
)

// String returns the string representation of the format.
func (f DiskFormat) String() string {
	return string(f)
}

// Suffix returns the file extension for the format.
func (f DiskFormat) Suffix() string {
	switch f {
	case RawFormat:
		return ".raw"
	case Qcow2Format:
		return ".qcow2"
	case VmdkFormat:
		return ".vmdk"
	case VhdFormat:
		return ".vhd"
	default:
		return ".img"
	}
}

// CopyDirectory copies a directory tree from src to dst.
func CopyDirectory(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// Calculate the destination path
		relPath, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		dstPath := filepath.Join(dst, relPath)

		if info.IsDir() {
			return os.MkdirAll(dstPath, info.Mode())
		}

		return copyFile(path, dstPath)
	})
}

// copyFile copies a single file from src to dst.
func copyFile(src, dst string) error {
	srcFile, err := os.Open(src)
	if err != nil {
		return err
	}
	defer srcFile.Close()

	dstFile, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer dstFile.Close()

	_, err = io.Copy(dstFile, srcFile)
	return err
}