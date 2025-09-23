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
	})

	serverID := "test-server-vdisk"
	fs, err := NewWithServerID(filepath.Join(tmpDir, "volumes", serverID), 10*1024*1024, []string{}, serverID)
	require.NoError(t, err)
	require.NotNil(t, fs)

	// Should use vdisk functionality
	assert.True(t, fs.IsVDiskEnabled())
	
	// Verify disk directory was created
	diskPath := filepath.Join(tmpDir, "disks", serverID)
	info, err := os.Stat(diskPath)
	assert.NoError(t, err, "vdisk directory should exist")
	assert.True(t, info.IsDir(), "vdisk path should be a directory")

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

func TestFilesystem_Migration(t *testing.T) {
	tmpDir := t.TempDir()

	// Test migration from traditional to VDisk
	t.Run("Migration from traditional to VDisk", func(t *testing.T) {
		// Skip if not running as root (required for migration)
		if os.Getuid() != 0 {
			t.Skip("Skipping test that requires root privileges for migration")
		}

		setupTestConfig(config.SystemConfiguration{
			Data:               filepath.Join(tmpDir, "volumes"),
			DiskDirectory:      filepath.Join(tmpDir, "disks"),
			DiskFormat:         "raw",
			EnableVDiskStorage: true,
		})

		serverID := "test-migration-server"
		traditionalPath := filepath.Join(tmpDir, "volumes", serverID)

		// Create traditional server directory with content
		require.NoError(t, os.MkdirAll(traditionalPath, 0755))
		testContent := "Traditional filesystem content"
		testFile := filepath.Join(traditionalPath, "important-file.txt")
		require.NoError(t, os.WriteFile(testFile, []byte(testContent), 0644))

		// Create filesystem with VDisk enabled - should trigger migration
		fs, err := NewWithServerID(traditionalPath, 100*1024*1024, []string{}, serverID)
		require.NoError(t, err)
		defer fs.Destroy()

		// Should use vdisk functionality after migration
		assert.True(t, fs.IsVDiskEnabled())

		// Verify the path points to the disk file
		expectedDiskPath := filepath.Join(tmpDir, "disks", serverID+".raw")
		assert.Equal(t, expectedDiskPath, fs.Path())

		// Verify traditional directory was backed up
		backupPath := traditionalPath + ".migrated-backup"
		assert.DirExists(t, backupPath)

		// Cleanup
		fs.RemoveDisk()
		os.RemoveAll(backupPath)
	})

	// Test migration detection without root privileges
	t.Run("Migration detection", func(t *testing.T) {
		setupTestConfig(config.SystemConfiguration{
			Data:               filepath.Join(tmpDir, "volumes"),
			DiskDirectory:      filepath.Join(tmpDir, "disks"),
			DiskFormat:         "raw",
			EnableVDiskStorage: true,
		})

		serverID := "test-migration-detection"
		traditionalPath := filepath.Join(tmpDir, "volumes", serverID)

		// Create traditional server directory with content
		require.NoError(t, os.MkdirAll(traditionalPath, 0755))
		testContent := "Traditional filesystem content"
		testFile := filepath.Join(traditionalPath, "important-file.txt")
		require.NoError(t, os.WriteFile(testFile, []byte(testContent), 0644))

		// Try to create filesystem with VDisk enabled - should detect migration need
		fs, err := NewWithServerID(traditionalPath, 100*1024*1024, []string{}, serverID)
		if err != nil {
			// Migration might fail due to various reasons (missing tools, permissions, etc.)
			// The important part is that it detected the need for migration
			assert.Contains(t, err.Error(), "failed to migrate from traditional filesystem")
			t.Log("Migration failed as expected in test environment")
		} else {
			// Migration succeeded - this is also valid if the environment supports it
			require.NotNil(t, fs)
			assert.True(t, fs.IsVDiskEnabled())
			
			// Verify traditional directory was backed up
			backupPath := traditionalPath + ".migrated-backup" 
			assert.DirExists(t, backupPath)
			
			// Cleanup
			fs.Destroy()
			fs.RemoveDisk()
			os.RemoveAll(backupPath)
			t.Log("Migration succeeded - cleanup completed")
		}

		// Cleanup traditional directory
		os.RemoveAll(traditionalPath)
	})
}