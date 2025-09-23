package sftp_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pelican-dev/wings/internal/ufs"
	"github.com/pelican-dev/wings/sftp"
)

// Test that QuotaAwareWriter correctly enforces quotas for SFTP uploads
func TestQuotaAwareWriter(t *testing.T) {
	// Create a temporary directory for testing
	tmpDir, err := os.MkdirTemp(os.TempDir(), "sftp_quota_test")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	root := filepath.Join(tmpDir, "root")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}

	// Create filesystem with small quota to test enforcement
	fs, err := ufs.NewUnixFS(root, true)
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()

	quota := ufs.NewQuota(fs, 100) // 100 byte limit

	// Create a file for testing
	f, err := quota.OpenFile("test.txt", ufs.O_CREATE|ufs.O_WRONLY, 0o644)
	if err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	// Wrap with QuotaAwareWriter
	qaw := sftp.NewQuotaAwareWriter(f, quota)
	defer qaw.Close()

	// Test 1: WriteAt should succeed when under quota
	data1 := make([]byte, 50)
	for i := range data1 {
		data1[i] = 'A'
	}

	n, err := qaw.WriteAt(data1, 0)
	if err != nil {
		t.Fatalf("WriteAt should succeed when under quota: %v", err)
	}
	if n != 50 {
		t.Fatalf("Expected to write 50 bytes, wrote %d", n)
	}

	// Test 2: WriteAt should succeed when exactly at quota
	data2 := make([]byte, 50)
	for i := range data2 {
		data2[i] = 'B'
	}

	n, err = qaw.WriteAt(data2, 50)
	if err != nil {
		t.Fatalf("WriteAt should succeed when at quota limit: %v", err)
	}
	if n != 50 {
		t.Fatalf("Expected to write 50 bytes, wrote %d", n)
	}

	// Test 3: WriteAt should fail when exceeding quota
	data3 := []byte("X")
	_, err = qaw.WriteAt(data3, 100)
	if err == nil {
		t.Fatal("WriteAt should fail when exceeding quota")
	}
	if err != sftp.ErrSSHQuotaExceeded {
		t.Fatalf("Expected ErrSSHQuotaExceeded, got %v", err)
	}

	// Test 4: Write method should also fail when exceeding quota
	_, err = qaw.Write([]byte("Y"))
	if err == nil {
		t.Fatal("Write should fail when exceeding quota")
	}

	// Verify final quota usage
	if quota.Usage() != 100 {
		t.Fatalf("Expected quota usage of 100, got %d", quota.Usage())
	}

	t.Log("✓ SFTP quota enforcement working correctly!")
}