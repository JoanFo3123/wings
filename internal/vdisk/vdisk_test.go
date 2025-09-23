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
	assert.Equal(t, "raw", manager.format.String())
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
	assert.Equal(t, "raw", vd.Format)
	assert.Equal(t, diskSize, vd.Size)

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
	err = manager.RemoveDisk(originalVD)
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
	
	expectedPath := filepath.Join(tmpDir, "disks", serverID+".raw")
	actualPath := manager.GetDiskPath(serverID)
	
	assert.Equal(t, expectedPath, actualPath)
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
	assert.Contains(t, err.Error(), "traditional path does not exist")

	// Test migration with VDisk disabled
	disabledManager := &Manager{enabled: false}
	_, err = disabledManager.MigrateFromTraditional(serverID, tmpDir, 50*1024*1024)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "vdisk storage is not enabled")
}

func TestManager_MigrateFromTraditional(t *testing.T) {
	// Skip if not running as root (required for loop devices in migration)
	if os.Getuid() != 0 {
		t.Skip("Skipping test that requires root privileges for migration")
	}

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
	assert.Equal(t, "raw", vd.Format)
	assert.FileExists(t, vd.Path)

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
	err = manager.RemoveDisk(vd)
	assert.NoError(t, err)
	os.RemoveAll(backupPath)
}