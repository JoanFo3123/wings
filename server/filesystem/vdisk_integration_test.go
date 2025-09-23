package filesystem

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

func TestFilesystem_VDiskIntegration(t *testing.T) {
	tmpDir := t.TempDir()
	
	// Test with vdisk disabled (traditional mode)
	setupTestConfig(config.SystemConfiguration{
		Data:               filepath.Join(tmpDir, "volumes"),
		DiskDirectory:      filepath.Join(tmpDir, "disks"),
		DiskFormat:         "raw",
		EnableVDiskStorage: false,
		EnableDiskMounting: false,
	})

	serverID := "test-server-traditional"
	fs, err := NewWithServerID(filepath.Join(tmpDir, "volumes", serverID), 10*1024*1024, []string{}, serverID)
	require.NoError(t, err)
	require.NotNil(t, fs)

	// Should use traditional path
	assert.Contains(t, fs.Path(), "volumes")
	assert.False(t, fs.IsVDiskEnabled())

	// Cleanup
	err = fs.Destroy()
	assert.NoError(t, err)
}

func TestFilesystem_VDiskEnabled(t *testing.T) {
	tmpDir := t.TempDir()
	
	// Test with vdisk enabled
	setupTestConfig(config.SystemConfiguration{
		Data:               filepath.Join(tmpDir, "volumes"),
		DiskDirectory:      filepath.Join(tmpDir, "disks"),
		DiskFormat:         "raw",
		EnableVDiskStorage: true,
		EnableDiskMounting: false, // Don't mount for this test
	})

	serverID := "test-server-vdisk"
	fs, err := NewWithServerID(filepath.Join(tmpDir, "volumes", serverID), 10*1024*1024, []string{}, serverID)
	require.NoError(t, err)
	require.NotNil(t, fs)

	// Should use vdisk functionality
	assert.True(t, fs.IsVDiskEnabled())
	
	// Verify disk file was created
	diskPath := filepath.Join(tmpDir, "disks", serverID+".raw")
	_, err = os.Stat(diskPath)
	assert.NoError(t, err, "vdisk file should exist")

	// Test resize functionality
	err = fs.ResizeDisk(20 * 1024 * 1024) // 20MB
	assert.NoError(t, err)

	// Cleanup
	err = fs.Destroy()
	assert.NoError(t, err)

	// Clean up disk
	err = fs.RemoveDisk()
	assert.NoError(t, err)

	// Verify disk file is removed
	_, err = os.Stat(diskPath)
	assert.True(t, os.IsNotExist(err), "vdisk file should be removed")
}

func TestFilesystem_VDiskWithMounting(t *testing.T) {
	tmpDir := t.TempDir()
	
	// Skip if not running as root (required for loop devices)
	if os.Getuid() != 0 {
		t.Skip("Skipping test that requires root privileges for mounting")
	}
	
	// Test with vdisk enabled and mounting
	setupTestConfig(config.SystemConfiguration{
		Data:               filepath.Join(tmpDir, "volumes"),
		DiskDirectory:      filepath.Join(tmpDir, "disks"),
		DiskFormat:         "raw",
		EnableVDiskStorage: true,
		EnableDiskMounting: true,
	})

	serverID := "test-server-mounted"
	fs, err := NewWithServerID(filepath.Join(tmpDir, "volumes", serverID), 10*1024*1024, []string{}, serverID)
	require.NoError(t, err)
	require.NotNil(t, fs)

	// Should use vdisk functionality with mounting
	assert.True(t, fs.IsVDiskEnabled())
	
	// Verify mount path
	expectedMountPath := filepath.Join(tmpDir, "volumes", serverID)
	assert.Equal(t, expectedMountPath, fs.Path())

	// Cleanup
	err = fs.Destroy()
	assert.NoError(t, err)

	// Clean up disk
	err = fs.RemoveDisk()
	assert.NoError(t, err)
}