package vdisk

import (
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

	// For directory-based implementation, use server ID as directory name
	diskPath := filepath.Join(m.diskDir, serverID)
	
	// Check if the disk directory exists
	info, err := os.Stat(diskPath)
	if err != nil {
		return nil, errors.Wrap(err, "disk directory not found")
	}

	if !info.IsDir() {
		return nil, errors.New("disk path is not a directory")
	}

	// Calculate directory size
	var totalSize int64
	err = filepath.Walk(diskPath, func(_ string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			totalSize += info.Size()
		}
		return nil
	})
	if err != nil {
		log.WithField("error", err).Warn("failed to calculate disk directory size")
	}

	return &VDisk{
		ServerID: serverID,
		Path:     diskPath,
		Size:     totalSize,
		Format:   DiskFormat(m.format),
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

	if err := os.RemoveAll(disk.Path); err != nil {
		return errors.Wrap(err, "failed to remove disk directory")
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

	// For directory-based implementation, we don't enforce size limits at the disk level
	// Size limits are handled by the filesystem quota system
	log.WithFields(log.Fields{
		"server":   serverID,
		"path":     disk.Path,
		"old_size": disk.Size,
		"new_size": newSize,
	}).Info("disk resize requested (directory-based implementation uses filesystem quotas)")

	return nil
}

// MigrateFromTraditional migrates a server from traditional filesystem to VDisk.
func (m *Manager) MigrateFromTraditional(serverID string, traditionalPath string, size int64) (*VDisk, error) {
	return m.pureGo.MigrateFromTraditional(serverID, traditionalPath, size)
}
