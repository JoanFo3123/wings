// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: Copyright (c) 2024 Matthew Penner

package vdisk

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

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

// MigrateFromTraditional migrates data from a traditional directory-based server to a VDisk.
func (m *Manager) MigrateFromTraditional(serverID string, traditionalPath string, size int64) (*VDisk, error) {
	if !m.enabled {
		return nil, errors.New("vdisk storage is not enabled")
	}

	// Check if traditional directory exists and has content
	if _, err := os.Stat(traditionalPath); os.IsNotExist(err) {
		return nil, errors.New("traditional path does not exist")
	}

	log.WithFields(log.Fields{
		"server":           serverID,
		"traditional_path": traditionalPath,
	}).Info("migrating server from traditional filesystem to vdisk")

	// Create a new VDisk
	vd, err := m.CreateDisk(serverID, size)
	if err != nil {
		return nil, errors.Wrap(err, "failed to create vdisk for migration")
	}

	// Copy data from traditional directory to the VDisk
	if err := m.copyTraditionalToVDisk(traditionalPath, vd); err != nil {
		// Clean up VDisk on migration failure
		m.RemoveDisk(vd)
		
		// Provide helpful error message with troubleshooting suggestions
		log.WithError(err).WithFields(log.Fields{
			"server":           serverID,
			"traditional_path": traditionalPath,
			"vdisk_path":       vd.Path,
		}).Error("migration failed - see troubleshooting suggestions below")
		
		log.Error("Migration troubleshooting suggestions:")
		log.Error("1. Ensure Wings is running with root privileges")
		log.Error("2. Check that loop devices are available: 'losetup -f'")
		log.Error("3. Verify loop kernel module is loaded: 'lsmod | grep loop'")
		log.Error("4. If loop devices are problematic, disable them by setting 'vdisk_migration_use_loop_devices: false' in config")
		log.Error("5. Check available disk space in both source and destination directories")
		
		return nil, errors.Wrap(err, "failed to copy data to vdisk")
	}

	// Backup the old directory before removing it
	backupPath := traditionalPath + ".migrated-backup"
	if err := os.Rename(traditionalPath, backupPath); err != nil {
		log.WithError(err).WithField("backup_path", backupPath).Warn("failed to backup traditional directory")
	} else {
		log.WithField("backup_path", backupPath).Info("traditional directory backed up after migration")
	}

	log.WithFields(log.Fields{
		"server":    serverID,
		"vdisk":     vd.Path,
		"backup":    backupPath,
	}).Info("successfully migrated server to vdisk")

	return vd, nil
}

// copyTraditionalToVDisk copies data from a traditional directory to a VDisk file.
func (m *Manager) copyTraditionalToVDisk(traditionalPath string, vd *VDisk) error {
	// For raw disks, we need to format them first and then copy the data
	if vd.Format == "raw" {
		return m.copyToRawDisk(traditionalPath, vd)
	}
	
	return errors.Errorf("migration for format %s not yet implemented", vd.Format)
}

// copyToRawDisk copies data from traditional directory to a raw disk image.
func (m *Manager) copyToRawDisk(traditionalPath string, vd *VDisk) error {
	cfg := config.Get().System
	
	// Check if loop devices should be used for migration
	if cfg.VDiskMigrationUseLoopDevices {
		// Try loop device migration first, with fallback to direct copy
		if err := m.copyToRawDiskWithLoopDevice(traditionalPath, vd); err != nil {
			log.WithError(err).Warn("loop device migration failed, attempting fallback method")
			return m.copyToRawDiskFallback(traditionalPath, vd)
		}
		return nil
	} else {
		log.Info("loop device migration disabled by configuration, using fallback method")
		return m.copyToRawDiskFallback(traditionalPath, vd)
	}
}

// copyToRawDiskWithLoopDevice copies data using loop device mounting (preferred method).
func (m *Manager) copyToRawDiskWithLoopDevice(traditionalPath string, vd *VDisk) error {
	// Create a temporary mount point for the VDisk
	tempMountPoint, err := os.MkdirTemp("", "vdisk-migration-"+vd.ServerID)
	if err != nil {
		return errors.Wrap(err, "failed to create temporary mount point")
	}
	defer os.RemoveAll(tempMountPoint)

	// Check if loop devices are available
	if err := m.checkLoopDeviceSupport(); err != nil {
		return errors.Wrap(err, "loop device support check failed")
	}

	// Set up loop device for the VDisk
	cmd := exec.Command("losetup", "-f", "--show", vd.Path)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return errors.Wrapf(err, "failed to set up loop device for migration. Command output: %s", string(output))
	}
	loopDevice := strings.TrimSpace(string(output))
	if loopDevice == "" {
		return errors.New("losetup returned empty loop device name")
	}

	defer func() {
		if cleanupErr := exec.Command("losetup", "-d", loopDevice).Run(); cleanupErr != nil {
			log.WithError(cleanupErr).WithField("loop_device", loopDevice).Warn("failed to detach loop device during cleanup")
		}
	}()

	log.WithFields(log.Fields{
		"loop_device": loopDevice,
		"vdisk_path":  vd.Path,
	}).Info("loop device set up successfully for migration")

	// Mount the loop device
	cmd = exec.Command("mount", loopDevice, tempMountPoint)
	if output, err := cmd.CombinedOutput(); err != nil {
		return errors.Wrapf(err, "failed to mount vdisk for migration. Command output: %s", string(output))
	}
	defer func() {
		if cleanupErr := exec.Command("umount", tempMountPoint).Run(); cleanupErr != nil {
			log.WithError(cleanupErr).WithField("mount_point", tempMountPoint).Warn("failed to unmount during cleanup")
		}
	}()

	// Copy all data from traditional path to mounted VDisk
	cmd = exec.Command("cp", "-a", traditionalPath+"/.", tempMountPoint+"/")
	if output, err := cmd.CombinedOutput(); err != nil {
		return errors.Wrapf(err, "failed to copy data to vdisk. Command output: %s", string(output))
	}

	log.WithFields(log.Fields{
		"source":      traditionalPath,
		"destination": vd.Path,
		"loop_device": loopDevice,
	}).Info("data copied to vdisk successfully using loop device")

	return nil
}

// copyToRawDiskFallback copies data using direct file operations (fallback method).
func (m *Manager) copyToRawDiskFallback(traditionalPath string, vd *VDisk) error {
	log.WithFields(log.Fields{
		"server":           vd.ServerID,
		"traditional_path": traditionalPath,
		"vdisk_path":       vd.Path,
	}).Info("using fallback migration method (direct disk operations)")

	// Create a temporary file for building the filesystem
	tempDiskFile := vd.Path + ".migration-temp"
	
	// Remove temp file on cleanup
	defer func() {
		os.Remove(tempDiskFile)
	}()

	// Calculate directory size to determine appropriate filesystem size
	dirSize, err := m.calculateDirectorySize(traditionalPath)
	if err != nil {
		log.WithError(err).Warn("failed to calculate directory size, using default")
		dirSize = vd.Size // Use VDisk size as fallback
	}

	// Ensure we have some overhead (add 20% or at least 100MB)
	overhead := max(dirSize/5, 100*1024*1024)
	filesystemSize := dirSize + overhead

	// Create filesystem image with directory contents using mke2fs
	cmd := exec.Command("mke2fs", "-t", "ext4", "-d", traditionalPath, "-F", tempDiskFile, strconv.FormatInt(filesystemSize/1024, 10))
	if output, err := cmd.CombinedOutput(); err != nil {
		// If mke2fs with -d fails, fall back to traditional mount approach without loop device
		log.WithError(err).WithField("output", string(output)).Warn("mke2fs with directory failed, trying alternative approach")
		return m.copyToRawDiskAlternative(traditionalPath, vd)
	}

	// Move the temporary file to the final location
	if err := os.Rename(tempDiskFile, vd.Path); err != nil {
		return errors.Wrap(err, "failed to move temporary disk file to final location")
	}

	log.WithFields(log.Fields{
		"source":      traditionalPath,
		"destination": vd.Path,
		"method":      "fallback-mke2fs",
		"size":        filesystemSize,
	}).Info("data copied to vdisk successfully using fallback method")

	return nil
}

// copyToRawDiskAlternative uses an alternative approach without loop devices.
func (m *Manager) copyToRawDiskAlternative(traditionalPath string, vd *VDisk) error {
	log.WithField("server", vd.ServerID).Info("using alternative migration method (no loop devices)")

	// Create a tar archive of the traditional directory
	tempTarFile := vd.Path + ".migration.tar"
	defer os.Remove(tempTarFile)

	// Create tar archive
	cmd := exec.Command("tar", "-cf", tempTarFile, "-C", traditionalPath, ".")
	if output, err := cmd.CombinedOutput(); err != nil {
		return errors.Wrapf(err, "failed to create tar archive. Command output: %s", string(output))
	}

	// Format the VDisk first (this should work since formatDisk was successful during creation)
	cmd = exec.Command("mkfs.ext4", "-F", vd.Path)
	if output, err := cmd.CombinedOutput(); err != nil {
		return errors.Wrapf(err, "failed to format vdisk. Command output: %s", string(output))
	}

	// Use debugfs to extract the tar into the formatted filesystem
	cmd = exec.Command("debugfs", "-w", vd.Path)
	cmd.Stdin = strings.NewReader(fmt.Sprintf("cd /\ntar %s\nquit\n", tempTarFile))
	if err := cmd.Run(); err != nil {
		// If debugfs fails, try the direct approach with a mounted temporary file
		return m.copyToRawDiskWithTempFile(traditionalPath, vd, tempTarFile)
	}

	log.WithFields(log.Fields{
		"source":      traditionalPath,
		"destination": vd.Path,
		"method":      "alternative-debugfs",
	}).Info("data copied to vdisk successfully using alternative method")

	return nil
}

// copyToRawDiskWithTempFile uses a temporary file approach.
func (m *Manager) copyToRawDiskWithTempFile(traditionalPath string, vd *VDisk, tarFile string) error {
	log.WithField("server", vd.ServerID).Info("using temporary file migration method")

	// Create a script to handle the migration
	scriptContent := fmt.Sprintf(`#!/bin/bash
set -e

# Create a temporary mount point
TEMP_MOUNT=$(mktemp -d)
cleanup() {
    umount "$TEMP_MOUNT" 2>/dev/null || true
    rmdir "$TEMP_MOUNT" 2>/dev/null || true
}
trap cleanup EXIT

# Mount the formatted VDisk using offset (to avoid loop device issues)
mount -o loop "%s" "$TEMP_MOUNT"

# Extract the tar file
cd "$TEMP_MOUNT"
tar -xf "%s"

echo "Migration completed successfully"
`, vd.Path, tarFile)

	// Write the script to a temporary file
	scriptFile := vd.Path + ".migration.sh"
	defer os.Remove(scriptFile)
	
	if err := os.WriteFile(scriptFile, []byte(scriptContent), 0755); err != nil {
		return errors.Wrap(err, "failed to create migration script")
	}

	// Execute the script
	cmd := exec.Command("bash", scriptFile)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return errors.Wrapf(err, "migration script failed. Output: %s", string(output))
	}

	log.WithFields(log.Fields{
		"source":      traditionalPath,
		"destination": vd.Path,
		"method":      "temp-file-script",
	}).Info("data copied to vdisk successfully using temp file method")

	return nil
}

// calculateDirectorySize calculates the total size of a directory and its contents.
func (m *Manager) calculateDirectorySize(path string) (int64, error) {
	cmd := exec.Command("du", "-sb", path)
	output, err := cmd.Output()
	if err != nil {
		return 0, errors.Wrap(err, "failed to calculate directory size")
	}

	// Parse the output (format: "SIZE PATH")
	parts := strings.Fields(string(output))
	if len(parts) < 1 {
		return 0, errors.New("unexpected du output format")
	}

	size, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, errors.Wrap(err, "failed to parse directory size")
	}

	return size, nil
}

// max returns the maximum of two int64 values.
func max(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

// checkLoopDeviceSupport verifies that loop devices are available and functional.
func (m *Manager) checkLoopDeviceSupport() error {
	// Check if we can find an available loop device
	cmd := exec.Command("losetup", "-f")
	if err := cmd.Run(); err != nil {
		// Get more detailed information about loop device availability
		cmd = exec.Command("losetup", "-l")
		if output, err2 := cmd.CombinedOutput(); err2 == nil {
			log.WithField("losetup_list", string(output)).Info("current loop device status")
		}
		
		return errors.Wrap(err, "no free loop devices available")
	}

	// Check if loop module is loaded
	cmd = exec.Command("lsmod")
	if output, err := cmd.Output(); err != nil {
		log.WithError(err).Warn("could not check if loop module is loaded")
	} else if !strings.Contains(string(output), "loop") {
		log.Warn("loop kernel module not found in lsmod output")
		
		// Try to load the loop module
		cmd = exec.Command("modprobe", "loop")
		if err := cmd.Run(); err != nil {
			return errors.New("loop kernel module not loaded and failed to load it")
		}
		log.Info("successfully loaded loop kernel module")
	}

	// Check available loop devices
	cmd = exec.Command("ls", "/dev/loop*")
	if output, err := cmd.Output(); err == nil {
		log.WithField("loop_devices", string(output)).Debug("available loop devices")
	}

	return nil
}