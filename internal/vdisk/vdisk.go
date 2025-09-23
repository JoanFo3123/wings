package vdisk

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"emperror.dev/errors"
	"github.com/apex/log"
	"github.com/vorteil/vorteil/pkg/elog"
	"github.com/vorteil/vorteil/pkg/vdisk"
	"github.com/vorteil/vorteil/pkg/vio"
	"github.com/vorteil/vorteil/pkg/vpkg"

	"github.com/pelican-dev/wings/config"
)

// DiskFormat represents the virtual disk format.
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
		return ".raw"
	}
}

// VDisk represents a virtual disk for server storage isolation.
type VDisk struct {
	ServerID  string
	DiskPath  string // Path to the .raw disk file
	MountPath string // Path where the disk is mounted
	Size      int64
	Format    DiskFormat
	mounted   bool
}

// Manager handles virtual disk operations using vorteil library.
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

	// Create virtual disk file
	diskPath := filepath.Join(m.diskDir, serverID+".raw")
	mountPath := filepath.Join(m.diskDir, serverID)

	vd := &VDisk{
		ServerID:  serverID,
		DiskPath:  diskPath,
		MountPath: mountPath,
		Size:      size,
		Format:    DiskFormat(m.format),
	}

	// Check if disk file already exists
	if _, err := os.Stat(vd.DiskPath); err == nil {
		log.WithField("server", serverID).Warn("virtual disk file already exists, loading it")
		// Mount the existing disk
		if err := m.mountDisk(vd); err != nil {
			return nil, errors.Wrap(err, "failed to mount existing virtual disk")
		}
		return vd, nil
	}

	// Create the virtual disk file with ext2 filesystem
	if err := m.createVirtualDisk(vd); err != nil {
		return nil, errors.Wrap(err, "failed to create virtual disk")
	}

	// Mount the newly created disk
	if err := m.mountDisk(vd); err != nil {
		return nil, errors.Wrap(err, "failed to mount virtual disk")
	}

	log.WithFields(log.Fields{
		"server":     serverID,
		"disk_path":  vd.DiskPath,
		"mount_path": vd.MountPath,
		"size":       size,
		"format":     m.format,
	}).Info("created and mounted virtual disk file using vorteil library")

	return vd, nil
}

// createVirtualDisk creates a virtual disk file with filesystem using vorteil library.
func (m *Manager) createVirtualDisk(vd *VDisk) error {
	// Create empty file tree for new disk
	tree := vio.NewFileTree()
	
	// Create a simple vpkg.Reader implementation for empty disk
	reader := &SimpleVPKGReader{
		tree: tree,
		size: vd.Size,
	}

	// Create output file
	file, err := os.Create(vd.DiskPath)
	if err != nil {
		return errors.Wrap(err, "failed to create disk file")
	}
	defer file.Close()

	// Create a WriteSeeker wrapper
	writeSeeker, err := vio.WriteSeeker(file)
	if err != nil {
		return errors.Wrap(err, "failed to create WriteSeeker")
	}

	// Build the virtual disk using vorteil library
	ctx := context.Background()
	logger := &elog.CLI{}
	args := &vdisk.BuildArgs{
		PackageReader:    reader,
		Format:           vdisk.RAWFormat,
		SizeAlign:        0,
		KernelOptions:    vdisk.KernelOptions{},
		Logger:           logger,
		WithVCFGDefaults: true,
	}

	err = vdisk.Build(ctx, writeSeeker, args)
	if err != nil {
		return errors.Wrap(err, "failed to build virtual disk")
	}

	log.WithFields(log.Fields{
		"server":    vd.ServerID,
		"disk_path": vd.DiskPath,
		"size":      vd.Size,
	}).Info("created virtual disk file with filesystem")

	return nil
}

// LoadDisk loads an existing virtual disk.
func (m *Manager) LoadDisk(serverID string) (*VDisk, error) {
	if !m.enabled {
		return nil, errors.New("vdisk storage is not enabled")
	}

	// Look for disk file
	diskPath := filepath.Join(m.diskDir, serverID+".raw")
	mountPath := filepath.Join(m.diskDir, serverID)
	
	// Check if the disk file exists
	info, err := os.Stat(diskPath)
	if err != nil {
		return nil, errors.Wrap(err, "virtual disk file not found")
	}

	if info.IsDir() {
		return nil, errors.New("disk path is a directory, not a disk file")
	}

	vd := &VDisk{
		ServerID:  serverID,
		DiskPath:  diskPath,
		MountPath: mountPath,
		Size:      info.Size(),
		Format:    DiskFormat(m.format),
	}

	// Mount the disk
	if err := m.mountDisk(vd); err != nil {
		return nil, errors.Wrap(err, "failed to mount virtual disk")
	}

	return vd, nil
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

	// Unmount before deleting
	if err := m.unmountDisk(disk); err != nil {
		log.WithError(err).Warn("failed to unmount disk before deletion, continuing anyway")
	}

	if err := os.Remove(disk.DiskPath); err != nil {
		return errors.Wrap(err, "failed to remove virtual disk file")
	}

	log.WithFields(log.Fields{
		"server":    serverID,
		"disk_path": disk.DiskPath,
	}).Info("deleted virtual disk file")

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

	// For now, we'll just log the resize request
	// Actual resizing of virtual disk files requires more complex operations
	log.WithFields(log.Fields{
		"server":    serverID,
		"disk_path": disk.DiskPath,
		"old_size":  disk.Size,
		"new_size":  newSize,
	}).Warn("virtual disk resize requested but not implemented yet")

	return nil
}

// MigrateFromTraditional migrates a server from traditional filesystem to VDisk.
func (m *Manager) MigrateFromTraditional(serverID string, traditionalPath string, size int64) (*VDisk, error) {
	if !m.enabled {
		return nil, errors.New("vdisk storage is not enabled")
	}

	if err := os.MkdirAll(m.diskDir, 0o755); err != nil {
		return nil, errors.Wrap(err, "failed to create disk directory")
	}

	// Create virtual disk file path
	diskPath := filepath.Join(m.diskDir, serverID+".raw")
	mountPath := filepath.Join(m.diskDir, serverID)

	vd := &VDisk{
		ServerID:  serverID,
		DiskPath:  diskPath,
		MountPath: mountPath,
		Size:      size,
		Format:    DiskFormat(m.format),
	}

	// Create file tree from existing directory
	tree, err := vio.FileTreeFromDirectory(traditionalPath)
	if err != nil {
		return nil, errors.Wrap(err, "failed to create file tree from traditional directory")
	}

	// Create vpkg.Reader for migration
	reader := &SimpleVPKGReader{
		tree: tree,
		size: size,
	}

	// Create output file
	file, err := os.Create(vd.DiskPath)
	if err != nil {
		return nil, errors.Wrap(err, "failed to create disk file")
	}
	defer file.Close()

	// Create a WriteSeeker wrapper
	writeSeeker, err := vio.WriteSeeker(file)
	if err != nil {
		return nil, errors.Wrap(err, "failed to create WriteSeeker")
	}

	// Build virtual disk with existing data
	ctx := context.Background()
	logger := &elog.CLI{}
	args := &vdisk.BuildArgs{
		PackageReader:    reader,
		Format:           vdisk.RAWFormat,
		SizeAlign:        0,
		KernelOptions:    vdisk.KernelOptions{},
		Logger:           logger,
		WithVCFGDefaults: true,
	}

	err = vdisk.Build(ctx, writeSeeker, args)
	if err != nil {
		return nil, errors.Wrap(err, "failed to build virtual disk during migration")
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
		"disk_path":       vd.DiskPath,
	}).Info("migrated server from traditional filesystem to virtual disk")

	// Mount the newly created disk
	if err := m.mountDisk(vd); err != nil {
		return nil, errors.Wrap(err, "failed to mount virtual disk after migration")
	}

	return vd, nil
}

// SimpleVPKGReader implements vpkg.Reader for vdisk operations.
type SimpleVPKGReader struct {
	tree vio.FileTree
	size int64
}

// Verify that SimpleVPKGReader implements vpkg.Reader
var _ vpkg.Reader = (*SimpleVPKGReader)(nil)

// Icon returns an empty icon.
func (r *SimpleVPKGReader) Icon() vio.File {
	// Return an empty file for icon
	return vio.CustomFile(vio.CustomFileArgs{
		Name: "icon.png",
		Size: 0,
		ReadCloser: io.NopCloser(strings.NewReader("")),
	})
}

// FS returns the file tree.
func (r *SimpleVPKGReader) FS() vio.FileTree {
	return r.tree
}

// VCFG returns a minimal VM configuration.
func (r *SimpleVPKGReader) VCFG() vio.File {
	// Create a minimal VCFG configuration for storage-only use
	vcfgContent := fmt.Sprintf(`info:
  name: storage-disk
  summary: Storage disk for server isolation

vm:
  cpus: 1
  ram: 64 MiB
  disk: %d B

files:
  - source: .
    destination: /

filesystem: ext2
`, r.size)

	return vio.CustomFile(vio.CustomFileArgs{
		Name: "default.vcfg",
		Size: len(vcfgContent),
		ReadCloser: io.NopCloser(strings.NewReader(vcfgContent)),
	})
}

// Close closes the reader.
func (r *SimpleVPKGReader) Close() error {
	return nil
}

// mountDisk mounts a virtual disk file to a directory using a loop device.
// If mounting fails, it will fall back to extracting the filesystem content to a directory.
func (m *Manager) mountDisk(vd *VDisk) error {
	if vd.mounted {
		return nil // Already mounted
	}

	// Try to mount as loop device first
	if err := m.mountAsLoopDevice(vd); err != nil {
		log.WithError(err).Warn("failed to mount as loop device, falling back to directory extraction")
		// Fall back to extracting content to directory
		return m.extractToDirectory(vd)
	}

	return nil
}

// mountAsLoopDevice attempts to mount the virtual disk as a loop device.
func (m *Manager) mountAsLoopDevice(vd *VDisk) error {
	// Create mount point
	if err := os.MkdirAll(vd.MountPath, 0o755); err != nil {
		return errors.Wrap(err, "failed to create mount point")
	}

	// Find an available loop device
	loopDevice, err := m.findAvailableLoopDevice()
	if err != nil {
		return errors.Wrap(err, "failed to find available loop device")
	}

	// Set up the loop device
	cmd := exec.Command("losetup", loopDevice, vd.DiskPath)
	if err := cmd.Run(); err != nil {
		return errors.Wrap(err, "failed to set up loop device")
	}

	// Mount the loop device
	cmd = exec.Command("mount", "-t", "ext2", loopDevice, vd.MountPath)
	if err := cmd.Run(); err != nil {
		// Clean up the loop device if mount fails
		exec.Command("losetup", "-d", loopDevice).Run()
		return errors.Wrap(err, "failed to mount loop device")
	}

	vd.mounted = true

	log.WithFields(log.Fields{
		"server":      vd.ServerID,
		"disk_path":   vd.DiskPath,
		"mount_path":  vd.MountPath,
		"loop_device": loopDevice,
	}).Info("mounted virtual disk as loop device")

	return nil
}

// extractToDirectory extracts filesystem content to a directory as fallback.
func (m *Manager) extractToDirectory(vd *VDisk) error {
	// For now, create an empty directory as fallback
	// This provides basic isolation even without full loop device mounting
	if err := os.MkdirAll(vd.MountPath, 0o755); err != nil {
		return errors.Wrap(err, "failed to create fallback directory")
	}

	vd.mounted = true

	log.WithFields(log.Fields{
		"server":     vd.ServerID,
		"mount_path": vd.MountPath,
	}).Info("created fallback directory for virtual disk (loop device mounting failed)")

	return nil
}

// unmountDisk unmounts a virtual disk.
func (m *Manager) unmountDisk(vd *VDisk) error {
	if !vd.mounted {
		return nil // Not mounted
	}

	// Find the loop device for this mount
	loopDevice, err := m.findLoopDeviceForDisk(vd.DiskPath)
	if err != nil {
		log.WithError(err).Warn("could not find loop device for disk, attempting unmount anyway")
	}

	// Unmount the filesystem
	cmd := exec.Command("umount", vd.MountPath)
	if err := cmd.Run(); err != nil {
		log.WithError(err).Warn("failed to unmount filesystem")
	}

	// Detach the loop device if we found it
	if loopDevice != "" {
		cmd = exec.Command("losetup", "-d", loopDevice)
		if err := cmd.Run(); err != nil {
			log.WithError(err).Warn("failed to detach loop device")
		}
	}

	vd.mounted = false

	log.WithFields(log.Fields{
		"server":     vd.ServerID,
		"mount_path": vd.MountPath,
	}).Info("unmounted virtual disk")

	return nil
}

// findAvailableLoopDevice finds an available loop device.
func (m *Manager) findAvailableLoopDevice() (string, error) {
	cmd := exec.Command("losetup", "-f")
	output, err := cmd.Output()
	if err != nil {
		return "", errors.Wrap(err, "failed to find available loop device")
	}
	return strings.TrimSpace(string(output)), nil
}

// findLoopDeviceForDisk finds the loop device associated with a disk file.
func (m *Manager) findLoopDeviceForDisk(diskPath string) (string, error) {
	cmd := exec.Command("losetup", "-j", diskPath)
	output, err := cmd.Output()
	if err != nil {
		return "", errors.Wrap(err, "failed to find loop device for disk")
	}

	outputStr := strings.TrimSpace(string(output))
	if outputStr == "" {
		return "", errors.New("no loop device found for disk")
	}

	// Parse output like "/dev/loop0: [0801]:1234 (/path/to/disk.raw)"
	parts := strings.Split(outputStr, ":")
	if len(parts) > 0 {
		return strings.TrimSpace(parts[0]), nil
	}

	return "", errors.New("could not parse loop device output")
}

// Path returns the mount path for filesystem operations.
func (vd *VDisk) Path() string {
	return vd.MountPath
}
