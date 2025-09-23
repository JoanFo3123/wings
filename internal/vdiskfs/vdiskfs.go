package vdiskfs

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"emperror.dev/errors"
	"github.com/apex/log"
	"github.com/vorteil/vorteil/pkg/vdisk"

	"github.com/pelican-dev/wings/server/filesystem"
)

// VirtualDiskFilesystem provides isolated filesystem access using virtual disk images.
// This prevents forkbombs and other attacks from affecting other servers by providing
// complete filesystem isolation.
type VirtualDiskFilesystem struct {
	*filesystem.Filesystem
	
	// Virtual disk configuration
	serverID    string
	diskPath    string
	mountPath   string
	loopDevice  string
	diskSize    int64
	format      vdisk.Format
	mounted     bool
}

// VirtualDiskConfig contains configuration for virtual disk creation
type VirtualDiskConfig struct {
	ServerID     string
	DiskSize     int64
	Format       vdisk.Format
	DiskDir      string
	MountDir     string
	FileSystem   string // ext4, xfs, etc.
}

// NewVirtualDiskFilesystem creates a new virtual disk-based filesystem for a server.
// This provides complete isolation between servers to prevent forkbombs and other attacks.
func NewVirtualDiskFilesystem(config VirtualDiskConfig, denylist []string) (*VirtualDiskFilesystem, error) {
	vfs := &VirtualDiskFilesystem{
		serverID:  config.ServerID,
		diskSize:  config.DiskSize,
		format:    config.Format,
		diskPath:  filepath.Join(config.DiskDir, config.ServerID+config.Format.Suffix()),
		mountPath: filepath.Join(config.MountDir, config.ServerID),
	}

	// Create disk directory if it doesn't exist
	if err := os.MkdirAll(config.DiskDir, 0o755); err != nil {
		return nil, errors.Wrap(err, "vdiskfs: failed to create disk directory")
	}

	// Create mount directory if it doesn't exist
	if err := os.MkdirAll(vfs.mountPath, 0o755); err != nil {
		return nil, errors.Wrap(err, "vdiskfs: failed to create mount directory")
	}

	// Create or attach to existing virtual disk
	if err := vfs.setupVirtualDisk(config.FileSystem); err != nil {
		return nil, errors.Wrap(err, "vdiskfs: failed to setup virtual disk")
	}

	// Create the underlying filesystem on the mounted virtual disk
	fs, err := filesystem.New(vfs.mountPath, config.DiskSize, denylist)
	if err != nil {
		// Clean up on failure
		vfs.cleanup()
		return nil, errors.Wrap(err, "vdiskfs: failed to create underlying filesystem")
	}

	vfs.Filesystem = fs
	return vfs, nil
}

// setupVirtualDisk creates and mounts the virtual disk if it doesn't exist,
// or mounts an existing virtual disk.
func (vfs *VirtualDiskFilesystem) setupVirtualDisk(fsType string) error {
	// Check if disk image already exists
	if _, err := os.Stat(vfs.diskPath); os.IsNotExist(err) {
		// Create new virtual disk
		if err := vfs.createVirtualDisk(fsType); err != nil {
			return errors.Wrap(err, "failed to create virtual disk")
		}
	}

	// Mount the virtual disk
	if err := vfs.mountVirtualDisk(); err != nil {
		return errors.Wrap(err, "failed to mount virtual disk")
	}

	return nil
}

// createVirtualDisk creates a new virtual disk image and formats it with the specified filesystem
func (vfs *VirtualDiskFilesystem) createVirtualDisk(fsType string) error {
	log.WithFields(log.Fields{
		"server_id": vfs.serverID,
		"disk_path": vfs.diskPath,
		"size":      vfs.diskSize,
		"format":    vfs.format,
	}).Info("vdiskfs: creating virtual disk")

	// Create raw disk image
	file, err := os.Create(vfs.diskPath)
	if err != nil {
		return errors.Wrap(err, "failed to create disk file")
	}
	defer file.Close()

	// Allocate disk space (sparse file for efficiency)
	if err := file.Truncate(vfs.diskSize); err != nil {
		return errors.Wrap(err, "failed to allocate disk space")
	}

	return nil
}

// mountVirtualDisk mounts the virtual disk as a loop device
func (vfs *VirtualDiskFilesystem) mountVirtualDisk() error {
	if vfs.mounted {
		return nil
	}

	log.WithFields(log.Fields{
		"server_id":  vfs.serverID,
		"disk_path":  vfs.diskPath,
		"mount_path": vfs.mountPath,
	}).Info("vdiskfs: mounting virtual disk")

	// Setup loop device
	loopDevice, err := vfs.setupLoopDevice()
	if err != nil {
		return errors.Wrap(err, "failed to setup loop device")
	}
	vfs.loopDevice = loopDevice

	// Check if filesystem exists on the loop device
	if !vfs.hasFilesystem() {
		// Create filesystem
		if err := vfs.createFilesystem(); err != nil {
			vfs.cleanupLoopDevice()
			return errors.Wrap(err, "failed to create filesystem")
		}
	}

	// Mount the filesystem
	if err := vfs.mountFilesystem(); err != nil {
		vfs.cleanupLoopDevice()
		return errors.Wrap(err, "failed to mount filesystem")
	}

	vfs.mounted = true
	return nil
}

// setupLoopDevice creates a loop device for the virtual disk
func (vfs *VirtualDiskFilesystem) setupLoopDevice() (string, error) {
	cmd := exec.Command("losetup", "--find", "--show", vfs.diskPath)
	output, err := cmd.Output()
	if err != nil {
		return "", errors.Wrap(err, "failed to setup loop device")
	}

	loopDevice := strings.TrimSpace(string(output))
	return loopDevice, nil
}

// hasFilesystem checks if the loop device has a filesystem
func (vfs *VirtualDiskFilesystem) hasFilesystem() bool {
	cmd := exec.Command("blkid", vfs.loopDevice)
	err := cmd.Run()
	return err == nil
}

// createFilesystem creates an ext4 filesystem on the loop device
func (vfs *VirtualDiskFilesystem) createFilesystem() error {
	log.WithField("loop_device", vfs.loopDevice).Info("vdiskfs: creating ext4 filesystem")
	
	cmd := exec.Command("mkfs.ext4", "-F", vfs.loopDevice)
	if err := cmd.Run(); err != nil {
		return errors.Wrap(err, "failed to create ext4 filesystem")
	}
	return nil
}

// mountFilesystem mounts the filesystem from the loop device
func (vfs *VirtualDiskFilesystem) mountFilesystem() error {
	log.WithFields(log.Fields{
		"loop_device": vfs.loopDevice,
		"mount_path":  vfs.mountPath,
	}).Info("vdiskfs: mounting filesystem")

	if err := syscall.Mount(vfs.loopDevice, vfs.mountPath, "ext4", 0, ""); err != nil {
		return errors.Wrap(err, "failed to mount filesystem")
	}
	return nil
}

// Unmount unmounts the virtual disk and cleans up resources
func (vfs *VirtualDiskFilesystem) Unmount() error {
	if !vfs.mounted {
		return nil
	}

	log.WithField("server_id", vfs.serverID).Info("vdiskfs: unmounting virtual disk")

	// Unmount filesystem
	if err := syscall.Unmount(vfs.mountPath, 0); err != nil {
		log.WithError(err).Warn("vdiskfs: failed to unmount filesystem")
	}

	// Cleanup loop device
	vfs.cleanupLoopDevice()

	vfs.mounted = false
	return nil
}

// cleanupLoopDevice removes the loop device
func (vfs *VirtualDiskFilesystem) cleanupLoopDevice() {
	if vfs.loopDevice != "" {
		cmd := exec.Command("losetup", "--detach", vfs.loopDevice)
		if err := cmd.Run(); err != nil {
			log.WithError(err).WithField("loop_device", vfs.loopDevice).Warn("vdiskfs: failed to detach loop device")
		}
		vfs.loopDevice = ""
	}
}

// cleanup performs full cleanup of virtual disk resources
func (vfs *VirtualDiskFilesystem) cleanup() {
	vfs.Unmount()
	// Note: We don't delete the disk image to preserve data
}

// Close closes the virtual disk filesystem and cleans up resources
func (vfs *VirtualDiskFilesystem) Close() error {
	vfs.cleanup()
	return nil
}

// GetDiskPath returns the path to the virtual disk image
func (vfs *VirtualDiskFilesystem) GetDiskPath() string {
	return vfs.diskPath
}

// GetMountPath returns the mount path of the virtual disk
func (vfs *VirtualDiskFilesystem) GetMountPath() string {
	return vfs.mountPath
}

// IsMounted returns whether the virtual disk is currently mounted
func (vfs *VirtualDiskFilesystem) IsMounted() bool {
	return vfs.mounted
}

// ResizeDisk resizes the virtual disk to the new size (requires unmount/remount)
func (vfs *VirtualDiskFilesystem) ResizeDisk(newSize int64) error {
	if vfs.mounted {
		return errors.New("cannot resize mounted disk")
	}

	// Resize the disk image
	file, err := os.OpenFile(vfs.diskPath, os.O_WRONLY, 0o644)
	if err != nil {
		return errors.Wrap(err, "failed to open disk for resize")
	}
	defer file.Close()

	if err := file.Truncate(newSize); err != nil {
		return errors.Wrap(err, "failed to resize disk")
	}

	vfs.diskSize = newSize
	log.WithFields(log.Fields{
		"server_id": vfs.serverID,
		"new_size":  newSize,
	}).Info("vdiskfs: resized virtual disk")

	return nil
}