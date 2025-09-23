package vdiskfs_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/vorteil/vorteil/pkg/vdisk"

	"github.com/pelican-dev/wings/internal/vdiskfs"
)

// TestVirtualDiskFilesystem tests basic virtual disk functionality
func TestVirtualDiskFilesystem(t *testing.T) {
	// Create a temporary directory for testing
	tmpDir, err := os.MkdirTemp(os.TempDir(), "vdisk_test")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	diskDir := filepath.Join(tmpDir, "disks")
	mountDir := filepath.Join(tmpDir, "mounts")

	// Create virtual disk configuration
	config := vdiskfs.VirtualDiskConfig{
		ServerID:   "test-server",
		DiskSize:   64 * 1024 * 1024, // 64MB
		Format:     vdisk.RAWFormat,
		DiskDir:    diskDir,
		MountDir:   mountDir,
		FileSystem: "ext4",
	}

	// Test would require root privileges for mounting, so we'll just test
	// the configuration and setup without actually mounting
	t.Logf("Virtual disk config: %+v", config)

	// Verify directories would be created
	if err := os.MkdirAll(diskDir, 0o755); err != nil {
		t.Fatalf("Failed to create disk directory: %v", err)
	}

	if err := os.MkdirAll(mountDir, 0o755); err != nil {
		t.Fatalf("Failed to create mount directory: %v", err)
	}

	// Test disk path generation
	expectedDiskPath := filepath.Join(diskDir, "test-server.raw")
	actualPath := filepath.Join(config.DiskDir, config.ServerID+config.Format.Suffix())
	
	if actualPath != expectedDiskPath {
		t.Fatalf("Expected disk path %s, got %s", expectedDiskPath, actualPath)
	}

	t.Log("✓ Virtual disk configuration test passed")
}

// TestVirtualDiskFormats tests that various disk formats are supported
func TestVirtualDiskFormats(t *testing.T) {
	formats := vdisk.AllFormatStrings()
	expectedFormats := []string{"raw", "qcow2", "vmdk"}

	for _, expected := range expectedFormats {
		found := false
		for _, format := range formats {
			if format == expected {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("Expected format %s not found in available formats: %v", expected, formats)
		}
	}

	// Test format parsing
	for _, formatStr := range expectedFormats {
		format, err := vdisk.ParseFormat(formatStr)
		if err != nil {
			t.Errorf("Failed to parse format %s: %v", formatStr, err)
		}
		if format.String() != formatStr {
			t.Errorf("Format string mismatch: expected %s, got %s", formatStr, format.String())
		}
	}

	t.Log("✓ Virtual disk format test passed")
}