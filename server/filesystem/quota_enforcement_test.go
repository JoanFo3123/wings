package filesystem

import (
	"strings"
	"testing"
)

// Test that the Write method properly enforces quotas
func TestWriteMethodQuotaEnforcement(t *testing.T) {
	fs, _ := NewFs()
	defer fs.TruncateRootDirectory()

	// Set a small quota
	fs.SetDiskLimit(50) // 50 bytes

	// Test 1: Write should succeed when under quota
	content1 := strings.Repeat("A", 30) // 30 bytes
	err := fs.Write("test1.txt", strings.NewReader(content1), int64(len(content1)), 0o644)
	if err != nil {
		t.Fatalf("Write should succeed when under quota: %v", err)
	}

	// Test 2: Write should fail when exceeding quota
	content2 := strings.Repeat("B", 30) // 30 bytes, total would be 60 > 50
	err = fs.Write("test2.txt", strings.NewReader(content2), int64(len(content2)), 0o644)
	if err == nil {
		t.Fatal("Write should fail when exceeding quota")
	}

	// Verify it's a disk space error
	if !IsErrorCode(err, ErrCodeDiskSpace) {
		t.Fatalf("Expected disk space error, got: %v", err)
	}

	// Verify quota usage
	usage := fs.CachedUsage()
	if usage != 30 {
		t.Fatalf("Expected usage of 30 bytes, got %d", usage)
	}

	t.Log("✓ Write method quota enforcement working correctly!")
}