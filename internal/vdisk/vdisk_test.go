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
		DiskFormat:         "raw",
		EnableVDiskStorage: true,
	})

	manager := NewManager()
	assert.NotNil(t, manager)
	assert.True(t, manager.IsEnabled())
	assert.Equal(t, "/tmp/test-disks", manager.diskDir)
	assert.Equal(t, "raw", manager.format)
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
	tmpDir := t.TempDir()
	
	setupTestConfig(config.SystemConfiguration{
		DiskDirectory:      filepath.Join(tmpDir, "disks"),
		DiskFormat:         "raw",
		EnableVDiskStorage: true,
	})

	manager := NewManager()
	
	serverID := "test-server-123"
	diskSize := int64(10 * 1024 * 1024) // 10MB

	vd, err := manager.CreateDisk(serverID, diskSize)
	require.NoError(t, err)
	require.NotNil(t, vd)

	// Verify disk properties
	assert.Equal(t, serverID, vd.ServerID)
	assert.Equal(t, RawFormat, vd.Format)
	assert.Equal(t, diskSize, vd.Size)

	// Verify disk directory exists
	_, err = os.Stat(vd.Path)
	assert.NoError(t, err)

	// Verify disk directory is a directory
	info, err := os.Stat(vd.Path)
	require.NoError(t, err)
	assert.True(t, info.IsDir())

	// Clean up
	err = manager.DeleteDisk(serverID)
	assert.NoError(t, err)

	// Verify disk directory is removed
	_, err = os.Stat(vd.Path)
	assert.True(t, os.IsNotExist(err))
}

func TestManager_LoadDisk(t *testing.T) {
	tmpDir := t.TempDir()
	
	setupTestConfig(config.SystemConfiguration{
		DiskDirectory:      filepath.Join(tmpDir, "disks"),
		DiskFormat:         "raw",
		EnableVDiskStorage: true,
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

	// Clean up
	err = manager.DeleteDisk(serverID)
	assert.NoError(t, err)
}

func TestManager_GetDiskPath(t *testing.T) {
	tmpDir := t.TempDir()
	
	setupTestConfig(config.SystemConfiguration{
		DiskDirectory:      filepath.Join(tmpDir, "disks"),
		DiskFormat:         "raw",
		EnableVDiskStorage: true,
	})

	manager := NewManager()
	serverID := "test-path-server"
	
	// For pure Go implementation, we check the expected path format
	vd, err := manager.CreateDisk(serverID, 1024*1024) // 1MB
	require.NoError(t, err)
	
	expectedPath := filepath.Join(tmpDir, "disks", serverID)
	assert.Equal(t, expectedPath, vd.Path)
	
	// Clean up
	err = manager.DeleteDisk(serverID)
	assert.NoError(t, err)
}

func TestManager_ResizeDisk(t *testing.T) {
	tmpDir := t.TempDir()
	
	setupTestConfig(config.SystemConfiguration{
		DiskDirectory:      filepath.Join(tmpDir, "disks"),
		DiskFormat:         "raw",
		EnableVDiskStorage: true,
	})

	manager := NewManager()
	serverID := "test-resize-server"
	initialSize := int64(5 * 1024 * 1024) // 5MB
	newSize := int64(10 * 1024 * 1024)    // 10MB
	
	// Create a disk
	vd, err := manager.CreateDisk(serverID, initialSize)
	require.NoError(t, err)

	// Verify initial directory exists
	info, err := os.Stat(vd.Path)
	require.NoError(t, err)
	assert.True(t, info.IsDir())

	// Resize the disk (for directories this is a no-op but should not error)
	err = manager.ResizeDisk(serverID, newSize)
	require.NoError(t, err)

	// Verify directory still exists and is still a directory
	info, err = os.Stat(vd.Path)
	require.NoError(t, err)
	assert.True(t, info.IsDir())

	// Clean up
	err = manager.DeleteDisk(serverID)
	assert.NoError(t, err)
}

func TestManager_MigrateFromTraditional_ErrorHandling(t *testing.T) {
	tmpDir := t.TempDir()

	setupTestConfig(config.SystemConfiguration{
		DiskDirectory:      filepath.Join(tmpDir, "disks"),
		DiskFormat:         "raw",
		EnableVDiskStorage: true,
	})

	manager := NewManager()
	serverID := "test-migration-error"

	// Test migration with non-existent traditional path
	_, err := manager.MigrateFromTraditional(serverID, "/nonexistent/path", 50*1024*1024)
	assert.Error(t, err)

	// Test migration with VDisk disabled
	setupTestConfig(config.SystemConfiguration{
		EnableVDiskStorage: false,
	})
	disabledManager := NewManager()
	_, err = disabledManager.MigrateFromTraditional(serverID, tmpDir, 50*1024*1024)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "vdisk storage is not enabled")
}

func TestManager_MigrateFromTraditional(t *testing.T) {
	tmpDir := t.TempDir()

	setupTestConfig(config.SystemConfiguration{
		DiskDirectory:      filepath.Join(tmpDir, "disks"),
		DiskFormat:         "raw",
		EnableVDiskStorage: true,
	})

	manager := NewManager()
	serverID := "test-migration-server"

	// Create a traditional server directory with some test files
	traditionalPath := filepath.Join(tmpDir, "volumes", serverID)
	require.NoError(t, os.MkdirAll(traditionalPath, 0755))

	// Add some test content
	testContent := "Hello from traditional filesystem!"
	testFile := filepath.Join(traditionalPath, "test.txt")
	require.NoError(t, os.WriteFile(testFile, []byte(testContent), 0644))

	subDir := filepath.Join(traditionalPath, "subdir")
	require.NoError(t, os.MkdirAll(subDir, 0755))
	subFile := filepath.Join(subDir, "subfile.txt")
	require.NoError(t, os.WriteFile(subFile, []byte("Content in subdirectory"), 0644))

	// Perform migration
	vd, err := manager.MigrateFromTraditional(serverID, traditionalPath, 50*1024*1024) // 50MB
	require.NoError(t, err)
	require.NotNil(t, vd)

	// Verify VDisk was created
	assert.Equal(t, serverID, vd.ServerID)
	assert.Equal(t, RawFormat, vd.Format)
	assert.DirExists(t, vd.Path)

	// Verify traditional directory was backed up
	backupPath := traditionalPath + ".migrated-backup"
	assert.DirExists(t, backupPath)

	// Verify backup contains the original content
	backupTestFile := filepath.Join(backupPath, "test.txt")
	assert.FileExists(t, backupTestFile)
	content, err := os.ReadFile(backupTestFile)
	require.NoError(t, err)
	assert.Equal(t, testContent, string(content))

	// Clean up
	err = manager.DeleteDisk(serverID)
	assert.NoError(t, err)
	os.RemoveAll(backupPath)
}