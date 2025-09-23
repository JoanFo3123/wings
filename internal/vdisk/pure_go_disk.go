package vdisk

import (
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

// CreateDisk creates a virtual disk directory using pure Go implementation.
func (m *PureGoDiskManager) CreateDisk(serverID string, size int64) (*VDisk, error) {
	if !m.enabled {
		return nil, errors.New("vdisk storage is not enabled")
	}

	if err := os.MkdirAll(m.diskDir, 0o755); err != nil {
		return nil, errors.Wrap(err, "failed to create disk directory")
	}

	// Create isolated directory for this server instead of a raw disk file
	diskPath := filepath.Join(m.diskDir, serverID)

	vd := &VDisk{
		ServerID: serverID,
		Path:     diskPath,
		Size:     size,
		Format:   DiskFormat(m.format), // Convert string to our format type
	}

	// Check if disk directory already exists
	if _, err := os.Stat(vd.Path); err == nil {
		log.WithField("server", serverID).Warn("disk directory already exists, skipping creation")
		return vd, nil
	}

	// Create the disk directory
	if err := m.createDiskDirectory(vd); err != nil {
		return nil, errors.Wrap(err, "failed to create disk directory")
	}

	log.WithFields(log.Fields{
		"server": serverID,
		"path":   vd.Path,
		"size":   size,
		"format": m.format,
	}).Info("created isolated directory for server using pure Go implementation")

	return vd, nil
}

// createDiskDirectory creates an isolated directory structure for server storage.
func (m *PureGoDiskManager) createDiskDirectory(vd *VDisk) error {
	// Create the isolated directory for the server
	if err := os.MkdirAll(vd.Path, 0o755); err != nil {
		return errors.Wrap(err, "failed to create disk directory")
	}

	log.WithFields(log.Fields{
		"server": vd.ServerID,
		"path":   vd.Path,
		"size":   vd.Size,
	}).Info("created isolated directory for server storage")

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

	// Copy all contents from traditional path to the new isolated directory
	if err := m.copyDirectory(traditionalPath, vd.Path); err != nil {
		// Clean up the created directory on failure
		os.RemoveAll(vd.Path)
		return nil, errors.Wrap(err, "failed to copy data during migration")
	}

	// Create backup of original directory
	backupPath := traditionalPath + ".migrated-backup"
	if err := os.Rename(traditionalPath, backupPath); err != nil {
		log.WithField("error", err).Warn("failed to create backup of traditional directory, but migration succeeded")
	}

	log.WithFields(log.Fields{
		"server":          serverID,
		"traditional_path": traditionalPath,
		"backup_path":     backupPath,
		"disk_path":       vd.Path,
	}).Info("migrated server from traditional filesystem to VDisk")

	return vd, nil
}

// copyDirectory recursively copies all contents from src to dst.
func (m *PureGoDiskManager) copyDirectory(src, dst string) error {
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
			// Create directory
			return os.MkdirAll(dstPath, info.Mode())
		} else {
			// Copy file
			return m.copyFile(path, dstPath, info.Mode())
		}
	})
}

// copyFile copies a single file from src to dst with the specified mode.
func (m *PureGoDiskManager) copyFile(src, dst string, mode os.FileMode) error {
	srcFile, err := os.Open(src)
	if err != nil {
		return err
	}
	defer srcFile.Close()

	// Create destination directory if it doesn't exist
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}

	dstFile, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer dstFile.Close()

	// Copy file contents
	if _, err := io.Copy(dstFile, srcFile); err != nil {
		return err
	}

	// Set file mode
	return os.Chmod(dst, mode)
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