package server

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pelican-dev/wings/config"
	"github.com/pelican-dev/wings/server/filesystem"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setupTestConfig sets up a basic test configuration
func setupTestConfig(systemConfig config.SystemConfiguration) {
	config.Set(&config.Configuration{
		AuthenticationToken: "test-token-for-jwt",
		System:              systemConfig,
		AllowedMounts:       []string{"/tmp"},
	})
}

func TestServer_VDiskMountIntegration(t *testing.T) {
	tmpDir := t.TempDir()

	// Test with VDisk disabled (traditional behavior)
	t.Run("Traditional filesystem path", func(t *testing.T) {
		setupTestConfig(config.SystemConfiguration{
			Data:               filepath.Join(tmpDir, "volumes"),
			EnableVDiskStorage: false,
		})

		fs, err := filesystem.NewWithServerID(
			filepath.Join(tmpDir, "volumes", "traditional-server"),
			100*1024*1024, // 100MB
			[]string{},
			"traditional-server",
		)
		require.NoError(t, err)
		defer fs.Destroy()

		// Check that the filesystem path is correct
		expectedPath := filepath.Join(tmpDir, "volumes", "traditional-server")
		assert.Equal(t, expectedPath, fs.Path())
		assert.False(t, fs.IsVDiskEnabled())
	})

	// Test with VDisk enabled but no mounting
	t.Run("VDisk without mounting", func(t *testing.T) {
		setupTestConfig(config.SystemConfiguration{
			Data:               filepath.Join(tmpDir, "volumes"),
			DiskDirectory:      filepath.Join(tmpDir, "disks"),
			DiskFormat:         "raw",
			EnableVDiskStorage: true,
			EnableDiskMounting: false,
		})

		fs, err := filesystem.NewWithServerID(
			filepath.Join(tmpDir, "volumes", "vdisk-server"),
			100*1024*1024, // 100MB
			[]string{},
			"vdisk-server",
		)
		require.NoError(t, err)
		defer fs.Destroy()

		// With VDisk enabled but no mounting, path should point to the expected location
		expectedPath := filepath.Join(tmpDir, "volumes", "vdisk-server")
		assert.Equal(t, expectedPath, fs.Path())
		assert.True(t, fs.IsVDiskEnabled())

		// Verify VDisk file was created
		diskPath := filepath.Join(tmpDir, "disks", "vdisk-server.raw")
		_, err = os.Stat(diskPath)
		assert.NoError(t, err, "VDisk file should be created")

		// Cleanup
		fs.RemoveDisk()
	})

	// Test with VDisk enabled and mounting enabled
	t.Run("VDisk with mounting", func(t *testing.T) {
		// Skip if not running as root (required for loop devices)
		if os.Getuid() != 0 {
			t.Skip("Skipping test that requires root privileges for loop device mounting")
		}

		setupTestConfig(config.SystemConfiguration{
			Data:               filepath.Join(tmpDir, "volumes"),
			DiskDirectory:      filepath.Join(tmpDir, "disks"),
			DiskFormat:         "raw",
			EnableVDiskStorage: true,
			EnableDiskMounting: true,
		})

		fs, err := filesystem.NewWithServerID(
			filepath.Join(tmpDir, "volumes", "vdisk-mounted-server"),
			100*1024*1024, // 100MB
			[]string{},
			"vdisk-mounted-server",
		)
		require.NoError(t, err)
		defer fs.Destroy()

		// With VDisk mounting enabled, path should point to mount location
		expectedPath := filepath.Join(tmpDir, "volumes", "vdisk-mounted-server")
		assert.Equal(t, expectedPath, fs.Path())
		assert.True(t, fs.IsVDiskEnabled())

		// Verify VDisk file was created
		diskPath := filepath.Join(tmpDir, "disks", "vdisk-mounted-server.raw")
		_, err = os.Stat(diskPath)
		assert.NoError(t, err, "VDisk file should be created")

		// Cleanup
		fs.RemoveDisk()
	})
}

// TestMountPathIntegration verifies that the mount system will work correctly with VDisk
// by testing that the filesystem path resolution is consistent
func TestMountPathIntegration(t *testing.T) {
	tmpDir := t.TempDir()
	
	// Mock server structure for testing mount path integration
	type mockServer struct {
		fs *filesystem.Filesystem
	}
	
	mockMountFunc := func(fs *filesystem.Filesystem) string {
		// This simulates what Server.Mounts() does - it calls s.Filesystem().Path()
		return fs.Path()
	}

	t.Run("Mount paths work with VDisk", func(t *testing.T) {
		setupTestConfig(config.SystemConfiguration{
			Data:               filepath.Join(tmpDir, "volumes"),
			DiskDirectory:      filepath.Join(tmpDir, "disks"),
			DiskFormat:         "raw",
			EnableVDiskStorage: true,
			EnableDiskMounting: false,
		})

		// Create a filesystem with VDisk (simulating server creation)
		fs, err := filesystem.NewWithServerID(
			filepath.Join(tmpDir, "volumes", "mount-test-server"),
			100*1024*1024, // 100MB
			[]string{},
			"mount-test-server",
		)
		require.NoError(t, err)
		defer fs.Destroy()

		// Test that mount path resolution works
		mountSource := mockMountFunc(fs)
		
		expectedPath := filepath.Join(tmpDir, "volumes", "mount-test-server")
		assert.Equal(t, expectedPath, mountSource)
		
		// This path should be valid for Docker container mounting
		assert.DirExists(t, mountSource)
		
		// Cleanup
		fs.RemoveDisk()
	})
}