package ufs_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pelican-dev/wings/internal/ufs"
)

// Test to verify quota enforcement works as expected
func TestQuotaEnforcement(t *testing.T) {
	// Create a temporary directory for testing
	tmpDir, err := os.MkdirTemp(os.TempDir(), "quota_test")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	root := filepath.Join(tmpDir, "root")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}

	// Create a UnixFS and wrap it with quota (100 bytes limit)
	fs, err := ufs.NewUnixFS(root, true)
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()

	quota := ufs.NewQuota(fs, 100) // 100 byte limit

	// Test 1: Should be able to open file for writing when under quota
	f, err := quota.OpenFile("test.txt", ufs.O_CREATE|ufs.O_WRONLY, 0o644)
	if err != nil {
		t.Fatalf("Failed to open file when under quota: %v", err)
	}

	// Test 2: Create a QuotaWriter and try to write exactly at the limit
	qw := ufs.NewQuotaWriter(f, quota)
	data := make([]byte, 50) // Half the quota
	for i := range data {
		data[i] = 'A'
	}

	// This should succeed (50 bytes)
	_, err = qw.Write(data)
	if err != nil {
		t.Fatalf("Failed to write when under quota: %v", err)
	}

	// This should also succeed (50 more bytes = 100 total)
	_, err = qw.Write(data)
	if err != nil {
		t.Fatalf("Failed to write when at quota limit: %v", err)
	}

	// Test 3: This should fail (exceeding quota)
	_, err = qw.Write([]byte("X"))
	if err == nil {
		t.Fatal("Expected write to fail when exceeding quota, but it succeeded")
	}

	f.Close()

	// Test 4: Should fail to open new file for writing when quota exceeded
	_, err = quota.OpenFile("test2.txt", ufs.O_CREATE|ufs.O_WRONLY, 0o644)
	if err == nil {
		t.Fatal("Expected file creation to fail when quota exceeded, but it succeeded")
	}

	t.Log("All quota enforcement tests passed!")
}