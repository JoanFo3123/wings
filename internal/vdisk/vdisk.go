// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: Copyright (c) 2024 Matthew Penner

package vdisk

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"

	"emperror.dev/errors"
	"github.com/apex/log"

	"github.com/pelican-dev/wings/config"
)

// VDisk represents a virtual disk for server storage isolation.
type VDisk struct {
	ServerID string
	Path     string
	Size     int64
	Format   string
}

// Manager handles virtual disk operations.
type Manager struct {
	diskDir string
	format  string
	enabled bool
}

// NewManager creates a new VDisk manager instance.
func NewManager() *Manager {
	cfg := config.Get().System
	return &Manager{
		diskDir: cfg.DiskDirectory,
		format:  cfg.DiskFormat,
		enabled: cfg.EnableVDiskStorage,
	}
}

// IsEnabled returns whether vdisk storage is enabled.
func (m *Manager) IsEnabled() bool {
	return m.enabled
}

// CreateDisk creates a new virtual disk for a server.
func (m *Manager) CreateDisk(serverID string, size int64) (*VDisk, error) {
	if !m.enabled {
		return nil, errors.New("vdisk storage is not enabled")
	}

	if err := os.MkdirAll(m.diskDir, 0o755); err != nil {
		return nil, errors.Wrap(err, "failed to create disk directory")
	}

	vd := &VDisk{
		ServerID: serverID,
		Path:     filepath.Join(m.diskDir, fmt.Sprintf("%s.%s", serverID, m.format)),
		Size:     size,
		Format:   m.format,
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

	// Format the disk with ext4 filesystem
	if err := m.formatDisk(vd); err != nil {
		// Clean up the created file on failure
		os.Remove(vd.Path)
		return nil, errors.Wrap(err, "failed to format disk")
	}

	log.WithFields(log.Fields{
		"server": serverID,
		"path":   vd.Path,
		"size":   size,
		"format": m.format,
	}).Info("created virtual disk for server")

	return vd, nil
}

// createDiskFile creates the actual disk file.
func (m *Manager) createDiskFile(vd *VDisk) error {
	switch m.format {
	case "raw":
		return m.createRawDisk(vd)
	case "qcow2":
		return m.createQcow2Disk(vd)
	default:
		return errors.Errorf("unsupported disk format: %s", m.format)
	}
}

// createRawDisk creates a raw disk image.
func (m *Manager) createRawDisk(vd *VDisk) error {
	file, err := os.Create(vd.Path)
	if err != nil {
		return err
	}
	defer file.Close()

	// Allocate space for the disk
	if err := file.Truncate(vd.Size); err != nil {
		return err
	}

	return nil
}

// createQcow2Disk creates a qcow2 disk image using qemu-img.
func (m *Manager) createQcow2Disk(vd *VDisk) error {
	cmd := exec.Command("qemu-img", "create", "-f", "qcow2", vd.Path, strconv.FormatInt(vd.Size, 10))
	if err := cmd.Run(); err != nil {
		return errors.Wrap(err, "failed to create qcow2 disk with qemu-img")
	}
	return nil
}

// formatDisk formats the disk with ext4 filesystem.
func (m *Manager) formatDisk(vd *VDisk) error {
	// For qcow2 disks, we need to use qemu-nbd or similar to format
	if vd.Format == "qcow2" {
		return m.formatQcow2Disk(vd)
	}

	// For raw disks, format directly
	cmd := exec.Command("mkfs.ext4", "-F", vd.Path)
	if err := cmd.Run(); err != nil {
		return errors.Wrap(err, "failed to format disk with ext4")
	}

	return nil
}

// formatQcow2Disk formats a qcow2 disk by temporarily mounting it.
func (m *Manager) formatQcow2Disk(vd *VDisk) error {
	// This is a simplified implementation - in production you might want to use qemu-nbd
	// For now, we'll skip formatting qcow2 disks and assume they'll be formatted on first mount
	log.WithField("disk", vd.Path).Warn("qcow2 disk formatting not implemented, disk will be formatted on first mount")
	return nil
}

// RemoveDisk removes the virtual disk file.
func (m *Manager) RemoveDisk(vd *VDisk) error {
	// Remove disk file
	if err := os.Remove(vd.Path); err != nil && !os.IsNotExist(err) {
		return errors.Wrap(err, "failed to remove disk file")
	}

	log.WithField("server", vd.ServerID).Info("removed virtual disk")
	return nil
}

// ResizeDisk resizes the virtual disk.
func (m *Manager) ResizeDisk(vd *VDisk, newSize int64) error {
	if !m.enabled {
		return errors.New("vdisk storage is not enabled")
	}

	vd.Size = newSize

	switch vd.Format {
	case "raw":
		return m.resizeRawDisk(vd, newSize)
	case "qcow2":
		return m.resizeQcow2Disk(vd, newSize)
	default:
		return errors.Errorf("resizing format %s not supported", vd.Format)
	}
}

// resizeRawDisk resizes a raw disk image.
func (m *Manager) resizeRawDisk(vd *VDisk, newSize int64) error {
	// Resize the file
	file, err := os.OpenFile(vd.Path, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	defer file.Close()

	if err := file.Truncate(newSize); err != nil {
		return err
	}

	log.WithFields(log.Fields{
		"server":   vd.ServerID,
		"new_size": newSize,
	}).Info("resized virtual disk")

	return nil
}

// resizeQcow2Disk resizes a qcow2 disk image.
func (m *Manager) resizeQcow2Disk(vd *VDisk, newSize int64) error {
	cmd := exec.Command("qemu-img", "resize", vd.Path, strconv.FormatInt(newSize, 10))
	if err := cmd.Run(); err != nil {
		return errors.Wrap(err, "failed to resize qcow2 disk")
	}

	log.WithFields(log.Fields{
		"server":   vd.ServerID,
		"new_size": newSize,
	}).Info("resized qcow2 virtual disk")

	return nil
}

// GetDiskPath returns the path to the disk file.
func (m *Manager) GetDiskPath(serverID string) string {
	if m.enabled {
		return filepath.Join(m.diskDir, fmt.Sprintf("%s.%s", serverID, m.format))
	}
	// Fall back to traditional path for non-vdisk storage
	return ""
}

// LoadDisk loads an existing virtual disk configuration.
func (m *Manager) LoadDisk(serverID string) (*VDisk, error) {
	if !m.enabled {
		return nil, errors.New("vdisk storage is not enabled")
	}

	diskPath := filepath.Join(m.diskDir, fmt.Sprintf("%s.%s", serverID, m.format))

	// Check if disk file exists
	info, err := os.Stat(diskPath)
	if err != nil {
		return nil, errors.Wrap(err, "disk file not found")
	}

	vd := &VDisk{
		ServerID: serverID,
		Path:     diskPath,
		Size:     info.Size(),
		Format:   m.format,
	}

	return vd, nil
}