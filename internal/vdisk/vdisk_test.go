package vdisk

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pelican-dev/wings/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setupTestConfig sets up a basic test configuration
func setupTestConfig(systemConfig config.SystemConfiguration) {
	config.Set(&config.Configuration{
		AuthenticationToken: "test-token-for-jwt",
		System: systemConfig,
	})
}

func TestNewManager(t *testing.T) {
	setupTestConfig(config.SystemConfiguration{
		DiskDirectory:      "/tmp/test-disks",
		Data:               "/tmp/test-volumes",
		DiskFormat:         "raw",
		EnableVDiskStorage: true,
		EnableDiskMounting: true,
	})

	manager := NewManager()
	assert.NotNil(t, manager)
	assert.True(t, manager.IsEnabled())
	assert.Equal(t, "/tmp/test-disks", manager.diskDir)
	assert.Equal(t, "/tmp/test-volumes", manager.mountDir)
	assert.Equal(t, "raw", manager.format)
	assert.True(t, manager.mountDisks)
}

func TestManager_CreateDisk_Disabled(t *testing.T) {
	setupTestConfig(config.SystemConfiguration{
		EnableVDiskStorage: false,
	})

	manager := NewManager()
	assert.False(t, manager.IsEnabled())

	_, err := manager.CreateDisk("test-server", 1024*1024*100) // 100MB
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "vdisk storage is not enabled")
}

func TestManager_CreateRawDisk(t *testing.T) {
	// Skip if not running as root (required for loop devices)
	if os.Getuid() != 0 {
		t.Skip("Skipping test that requires root privileges")
	}

	tmpDir := t.TempDir()
	
	setupTestConfig(config.SystemConfiguration{
		DiskDirectory:      filepath.Join(tmpDir, "disks"),
		Data:               filepath.Join(tmpDir, "volumes"),
		DiskFormat:         "raw",
		EnableVDiskStorage: true,
		EnableDiskMounting: false, // Disable mounting for test
	})

	manager := NewManager()
	
	serverID := "test-server-123"
	diskSize := int64(10 * 1024 * 1024) // 10MB

	vd, err := manager.CreateDisk(serverID, diskSize)
	require.NoError(t, err)
	require.NotNil(t, vd)

	// Verify disk properties
	assert.Equal(t, serverID, vd.ServerID)
	assert.Equal(t, "raw", vd.Format)
	assert.Equal(t, diskSize, vd.Size)
	assert.False(t, vd.Mounted)

	// Verify disk file exists
	_, err = os.Stat(vd.Path)
	assert.NoError(t, err)

	// Verify disk file size
	info, err := os.Stat(vd.Path)
	require.NoError(t, err)
	assert.Equal(t, diskSize, info.Size())

	// Clean up
	err = manager.RemoveDisk(vd)
	assert.NoError(t, err)

	// Verify disk file is removed
	_, err = os.Stat(vd.Path)
	assert.True(t, os.IsNotExist(err))
}

func TestManager_LoadDisk(t *testing.T) {
	tmpDir := t.TempDir()
	
	setupTestConfig(config.SystemConfiguration{
		DiskDirectory:      filepath.Join(tmpDir, "disks"),
		Data:               filepath.Join(tmpDir, "volumes"),
		DiskFormat:         "raw",
		EnableVDiskStorage: true,
		EnableDiskMounting: false,
	})

	manager := NewManager()
	serverID := "test-load-server"
	
	// Create a disk first
	originalVD, err := manager.CreateDisk(serverID, 5*1024*1024) // 5MB
	require.NoError(t, err)

	// Load the disk
	loadedVD, err := manager.LoadDisk(serverID)
	require.NoError(t, err)
	
	assert.Equal(t, originalVD.ServerID, loadedVD.ServerID)
	assert.Equal(t, originalVD.Path, loadedVD.Path)
	assert.Equal(t, originalVD.Format, loadedVD.Format)
	assert.False(t, loadedVD.Mounted)

	// Clean up
	err = manager.RemoveDisk(originalVD)
	assert.NoError(t, err)
}

func TestManager_GetDiskPath(t *testing.T) {
	tmpDir := t.TempDir()
	
	setupTestConfig(config.SystemConfiguration{
		Data:               filepath.Join(tmpDir, "volumes"),
		EnableVDiskStorage: true,
		EnableDiskMounting: true,
	})

	manager := NewManager()
	serverID := "test-path-server"
	
	expectedPath := filepath.Join(tmpDir, "volumes", serverID)
	actualPath := manager.GetDiskPath(serverID)
	
	assert.Equal(t, expectedPath, actualPath)
}

func TestManager_ResizeDisk(t *testing.T) {
	tmpDir := t.TempDir()
	
	setupTestConfig(config.SystemConfiguration{
		DiskDirectory:      filepath.Join(tmpDir, "disks"),
		DiskFormat:         "raw",
		EnableVDiskStorage: true,
		EnableDiskMounting: false,
	})

	manager := NewManager()
	serverID := "test-resize-server"
	initialSize := int64(5 * 1024 * 1024) // 5MB
	newSize := int64(10 * 1024 * 1024)    // 10MB
	
	// Create a disk
	vd, err := manager.CreateDisk(serverID, initialSize)
	require.NoError(t, err)

	// Verify initial size
	info, err := os.Stat(vd.Path)
	require.NoError(t, err)
	assert.Equal(t, initialSize, info.Size())

	// Resize the disk
	err = manager.ResizeDisk(vd, newSize)
	require.NoError(t, err)

	// Verify new size
	info, err = os.Stat(vd.Path)
	require.NoError(t, err)
	assert.Equal(t, newSize, info.Size())
	assert.Equal(t, newSize, vd.Size)

	// Clean up
	err = manager.RemoveDisk(vd)
	assert.NoError(t, err)
}