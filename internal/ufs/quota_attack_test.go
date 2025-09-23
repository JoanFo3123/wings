package ufs_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pelican-dev/wings/internal/ufs"
)

// Test realistic quota bypass attack scenario
func TestQuotaBypassPrevention(t *testing.T) {
	// Create a temporary directory for testing
	tmpDir, err := os.MkdirTemp(os.TempDir(), "quota_attack_test")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	root := filepath.Join(tmpDir, "root")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}

	// Create filesystem with small quota to simulate attack scenario
	fs, err := ufs.NewUnixFS(root, true)
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()

	quota := ufs.NewQuota(fs, 50) // 50 byte limit

	// Scenario 1: Fill up quota partially
	f1, err := quota.OpenFile("file1.txt", ufs.O_CREATE|ufs.O_WRONLY, 0o644)
	if err != nil {
		t.Fatalf("Failed to create initial file: %v", err)
	}

	qw1 := ufs.NewQuotaWriter(f1, quota)
	data1 := make([]byte, 40) // Use 40 bytes of quota
	for i := range data1 {
		data1[i] = 'A'
	}

	_, err = qw1.Write(data1)
	if err != nil {
		t.Fatalf("Failed to write initial data: %v", err)
	}
	f1.Close()

	// Scenario 2: Try to create new file when near limit - this should succeed,
	// but writes to it should be controlled by QuotaWriter
	f2, err := quota.OpenFile("attack.txt", ufs.O_CREATE|ufs.O_WRONLY, 0o644)
	if err != nil {
		t.Fatalf("File creation should be allowed when under quota: %v", err)
	}
	
	// But trying to write beyond quota should fail
	qw2 := ufs.NewQuotaWriter(f2, quota)
	attackData := make([]byte, 20) // 40 + 20 = 60 > 50, should fail
	for i := range attackData {
		attackData[i] = 'X'
	}
	
	_, err = qw2.Write(attackData)
	if err == nil {
		t.Fatal("Security issue: Write should have been blocked when exceeding quota")
	}
	f2.Close()
	t.Logf("✓ Correctly blocked write that would exceed quota")

	// Scenario 3: Test that we can write within remaining quota
	f3, err := quota.OpenFile("small.txt", ufs.O_WRONLY|ufs.O_CREATE, 0o644)
	if err != nil {
		t.Fatalf("Failed to create small file: %v", err)
	}

	qw3 := ufs.NewQuotaWriter(f3, quota)
	validData := make([]byte, 5) // 40 + 5 = 45 < 50, should succeed
	for i := range validData {
		validData[i] = 'V'
	}

	_, err = qw3.Write(validData)
	if err != nil {
		t.Fatalf("Valid write within quota should succeed: %v", err)
	}
	f3.Close()
	t.Logf("✓ Valid write within quota succeeded (usage: %d/%d)", quota.Usage(), quota.Limit())

	// Scenario 4: Now try to exceed quota
	f4, err := quota.OpenFile("final.txt", ufs.O_WRONLY|ufs.O_CREATE, 0o644)
	if err != nil {
		t.Fatalf("Failed to create final file: %v", err)
	}

	qw4 := ufs.NewQuotaWriter(f4, quota)
	
	// Try to write 10 bytes (45 + 10 = 55 > 50, should fail)
	excessData := make([]byte, 10)
	for i := range excessData {
		excessData[i] = 'E'
	}

	_, err = qw4.Write(excessData)
	if err == nil {
		t.Fatal("Security issue: Write should have been blocked when exceeding quota")
	}
	f4.Close()
	t.Logf("✓ Correctly blocked write that would exceed quota")

	// Verify final quota usage
	expectedUsage := int64(45) // 40 + 5 from valid write
	if quota.Usage() != expectedUsage {
		t.Fatalf("Quota usage should be %d bytes, got %d", expectedUsage, quota.Usage())
	}

	t.Log("✓ All quota bypass attack scenarios successfully prevented")
}