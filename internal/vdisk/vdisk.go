package vdisk

import (
	"fmt"
	"os"
	"path/filepath"

	"emperror.dev/errors"
	"github.com/apex/log"

	"github.com/pelican-dev/wings/config"
)

// VDisk represents a virtual disk for server storage isolation.
type VDisk struct {
	ServerID string
	Path     string
	Size     int64
	Format   DiskFormat
}

// Manager handles virtual disk operations using pure Go implementation.
type Manager struct {
	diskDir string
	format  string
	enabled bool
	pureGo  *PureGoDiskManager
}

// NewManager creates a new VDisk manager instance.
func NewManager() *Manager {
	cfg := config.Get().System
	
	pureGo := NewPureGoDiskManager(cfg.DiskDirectory, cfg.DiskFormat, cfg.EnableVDiskStorage)
	
	return &Manager{
		diskDir: cfg.DiskDirectory,
		format:  cfg.DiskFormat,
		enabled: cfg.EnableVDiskStorage,
		pureGo:  pureGo,
	}
}

// IsEnabled returns whether vdisk storage is enabled.
func (m *Manager) IsEnabled() bool {
	return m.enabled
}

// CreateDisk creates a new virtual disk for a server.
func (m *Manager) CreateDisk(serverID string, size int64) (*VDisk, error) {
	return m.pureGo.CreateDisk(serverID, size)
}

// LoadDisk loads an existing virtual disk.
func (m *Manager) LoadDisk(serverID string) (*VDisk, error) {
	if !m.enabled {
		return nil, errors.New("vdisk storage is not enabled")
	}

	// Determine the disk path based on format from pure Go implementation
	format := DiskFormat(m.format)
	var diskPath string
	
	// For pure Go implementation, we always use .img extension
	diskPath = filepath.Join(m.diskDir, fmt.Sprintf("%s.img", serverID))
	
	// Check if the disk file exists
	info, err := os.Stat(diskPath)
	if err != nil {
		return nil, errors.Wrap(err, "disk file not found")
	}

	return &VDisk{
		ServerID: serverID,
		Path:     diskPath,
		Size:     info.Size(),
		Format:   format,
	}, nil
}

// DeleteDisk removes a virtual disk.
func (m *Manager) DeleteDisk(serverID string) error {
	if !m.enabled {
		return errors.New("vdisk storage is not enabled")
	}

	disk, err := m.LoadDisk(serverID)
	if err != nil {
		return errors.Wrap(err, "failed to load disk for deletion")
	}

	if err := os.Remove(disk.Path); err != nil {
		return errors.Wrap(err, "failed to remove disk file")
	}

	log.WithFields(log.Fields{
		"server": serverID,
		"path":   disk.Path,
	}).Info("deleted virtual disk")

	return nil
}

// ResizeDisk resizes a virtual disk.
func (m *Manager) ResizeDisk(serverID string, newSize int64) error {
	if !m.enabled {
		return errors.New("vdisk storage is not enabled")
	}

	disk, err := m.LoadDisk(serverID)
	if err != nil {
		return errors.Wrap(err, "failed to load disk for resizing")
	}

	file, err := os.OpenFile(disk.Path, os.O_WRONLY, 0644)
	if err != nil {
		return errors.Wrap(err, "failed to open disk file for resizing")
	}
	defer file.Close()

	if err := file.Truncate(newSize); err != nil {
		return errors.Wrap(err, "failed to resize disk file")
	}

	log.WithFields(log.Fields{
		"server":   serverID,
		"old_size": disk.Size,
		"new_size": newSize,
	}).Info("resized virtual disk")

	return nil
}

// MigrateFromTraditional migrates a server from traditional filesystem to VDisk.
func (m *Manager) MigrateFromTraditional(serverID string, traditionalPath string, size int64) (*VDisk, error) {
	return m.pureGo.MigrateFromTraditional(serverID, traditionalPath, size)
}
