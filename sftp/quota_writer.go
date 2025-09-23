package sftp

import (
	"io"

	"github.com/pelican-dev/wings/internal/ufs"
)

// QuotaAwareWriter wraps a file with quota enforcement for SFTP uploads.
// It implements io.WriterAt to be compatible with SFTP expectations while
// providing real-time quota enforcement to prevent quota bypass attacks.
type QuotaAwareWriter struct {
	file        ufs.File
	quota       *ufs.Quota
	quotaWriter *ufs.QuotaWriter
}

// NewQuotaAwareWriter creates a new quota-aware writer for SFTP file uploads.
func NewQuotaAwareWriter(file ufs.File, quota *ufs.Quota) *QuotaAwareWriter {
	return &QuotaAwareWriter{
		file:        file,
		quota:       quota,
		quotaWriter: ufs.NewQuotaWriter(file, quota),
	}
}

// WriteAt implements io.WriterAt for SFTP compatibility while enforcing quotas.
// This is the primary method used by SFTP clients for uploading files.
func (qw *QuotaAwareWriter) WriteAt(p []byte, off int64) (n int, err error) {
	// First check if this write would exceed quota
	if !qw.quota.CanFit(int64(len(p))) {
		return 0, ErrSSHQuotaExceeded
	}

	// Seek to the correct position for WriteAt semantics
	if _, err := qw.file.Seek(off, io.SeekStart); err != nil {
		return 0, err
	}

	// Use the quota writer for the actual write to ensure quota enforcement
	return qw.quotaWriter.Write(p)
}

// Write implements io.Writer for direct writes (some SFTP operations may use this)
func (qw *QuotaAwareWriter) Write(p []byte) (n int, err error) {
	return qw.quotaWriter.Write(p)
}

// Close closes the underlying file
func (qw *QuotaAwareWriter) Close() error {
	return qw.file.Close()
}

// All other File methods are delegated to the underlying file
func (qw *QuotaAwareWriter) Name() string {
	return qw.file.Name()
}

func (qw *QuotaAwareWriter) Stat() (ufs.FileInfo, error) {
	return qw.file.Stat()
}

func (qw *QuotaAwareWriter) ReadDir(n int) ([]ufs.DirEntry, error) {
	return qw.file.ReadDir(n)
}

func (qw *QuotaAwareWriter) Readdirnames(n int) (names []string, err error) {
	return qw.file.Readdirnames(n)
}

func (qw *QuotaAwareWriter) Fd() uintptr {
	return qw.file.Fd()
}

func (qw *QuotaAwareWriter) Truncate(size int64) error {
	return qw.file.Truncate(size)
}

func (qw *QuotaAwareWriter) Read(p []byte) (n int, err error) {
	return qw.file.Read(p)
}

func (qw *QuotaAwareWriter) ReadAt(p []byte, off int64) (n int, err error) {
	return qw.file.ReadAt(p, off)
}

func (qw *QuotaAwareWriter) ReadFrom(r io.Reader) (n int64, err error) {
	return qw.quotaWriter.ReadFrom(r)
}

func (qw *QuotaAwareWriter) Seek(offset int64, whence int) (int64, error) {
	return qw.file.Seek(offset, whence)
}