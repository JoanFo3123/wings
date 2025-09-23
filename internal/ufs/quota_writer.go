// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: Copyright (c) 2024 Matthew Penner

package ufs

import (
	"io"
	"sync/atomic"
)

// CountedWriter is a writer that counts the amount of data written to the
// underlying writer.
type CountedWriter struct {
	File

	counter atomic.Int64
	err     error
}

// QuotaWriter is a writer that enforces disk quota limits in real-time during
// write operations to prevent quota bypass attacks.
type QuotaWriter struct {
	*CountedWriter
	quota *Quota
}

// NewCountedWriter returns a new countedWriter that counts the amount of bytes
// written to the underlying writer.
func NewCountedWriter(f File) *CountedWriter {
	return &CountedWriter{File: f}
}

// NewQuotaWriter returns a new quota-aware writer that enforces disk quotas
// in real-time during write operations.
func NewQuotaWriter(f File, quota *Quota) *QuotaWriter {
	return &QuotaWriter{
		CountedWriter: NewCountedWriter(f),
		quota:         quota,
	}
}

// BytesWritten returns the amount of bytes that have been written to the
// underlying writer.
func (w *CountedWriter) BytesWritten() int64 {
	return w.counter.Load()
}

// Error returns the error from the writer if any. If the error is an EOF, nil
// will be returned.
func (w *CountedWriter) Error() error {
	if w.err == io.EOF {
		return nil
	}
	return w.err
}

// Write writes bytes to the underlying writer while tracking the total amount
// of bytes written.
func (w *CountedWriter) Write(p []byte) (int, error) {
	if w.err != nil {
		return 0, io.EOF
	}

	// Write is a very simple operation for us to handle.
	n, err := w.File.Write(p)
	w.counter.Add(int64(n))
	w.err = err

	// TODO: is this how we actually want to handle errors with this?
	if err == io.EOF {
		return n, io.EOF
	}
	return n, nil
}

func (w *CountedWriter) ReadFrom(r io.Reader) (n int64, err error) {
	cr := NewCountedReader(r)
	n, err = w.File.ReadFrom(cr)
	w.counter.Add(n)
	return
}

// CountedReader is a reader that counts the amount of data read from the
// underlying reader.
type CountedReader struct {
	reader io.Reader

	counter atomic.Int64
	err     error
}

var _ io.Reader = (*CountedReader)(nil)

// NewCountedReader returns a new countedReader that counts the amount of bytes
// read from the underlying reader.
func NewCountedReader(r io.Reader) *CountedReader {
	return &CountedReader{reader: r}
}

// BytesRead returns the amount of bytes that have been read from the underlying
// reader.
func (r *CountedReader) BytesRead() int64 {
	return r.counter.Load()
}

// Error returns the error from the reader if any. If the error is an EOF, nil
// will be returned.
func (r *CountedReader) Error() error {
	if r.err == io.EOF {
		return nil
	}
	return r.err
}

// Read reads bytes from the underlying reader while tracking the total amount
// of bytes read.
func (r *CountedReader) Read(p []byte) (int, error) {
	if r.err != nil {
		return 0, io.EOF
	}

	n, err := r.reader.Read(p)
	r.counter.Add(int64(n))
	r.err = err

	// TODO: is this how we actually want to handle errors with this?
	if err == io.EOF {
		return n, io.EOF
	}
	return n, nil
}

// Write writes bytes to the underlying writer with real-time quota enforcement.
// This prevents quota bypass attacks by checking available space before each write.
func (w *QuotaWriter) Write(p []byte) (int, error) {
	if w.err != nil {
		return 0, io.EOF
	}

	// Enforce quota before writing - this is the key security enhancement
	if !w.quota.CanFit(int64(len(p))) {
		w.err = ErrDiskSpace
		return 0, &PathError{
			Op:   "write",
			Path: w.File.Name(),
			Err:  ErrDiskSpace,
		}
	}

	// Perform the write operation
	n, err := w.File.Write(p)
	if n > 0 {
		// Update both our counter and the quota's usage tracking
		w.counter.Add(int64(n))
		w.quota.Add(int64(n))
	}
	w.err = err

	if err == io.EOF {
		return n, io.EOF
	}
	return n, nil
}

// ReadFrom reads data from r and writes it to the underlying writer with quota enforcement.
func (w *QuotaWriter) ReadFrom(r io.Reader) (n int64, err error) {
	// For ReadFrom, we need to read in chunks and check quota for each chunk
	// to prevent large reads from bypassing quota limits
	buf := make([]byte, 8192) // 8KB chunks for reasonable performance
	var totalWritten int64

	for {
		nr, readErr := r.Read(buf)
		if nr > 0 {
			// Check quota before writing this chunk
			if !w.quota.CanFit(int64(nr)) {
				return totalWritten, &PathError{
					Op:   "readfrom",
					Path: w.File.Name(),
					Err:  ErrDiskSpace,
				}
			}

			nw, writeErr := w.File.Write(buf[:nr])
			if nw > 0 {
				w.counter.Add(int64(nw))
				w.quota.Add(int64(nw))
				totalWritten += int64(nw)
			}
			if writeErr != nil {
				return totalWritten, writeErr
			}
			if nr != nw {
				return totalWritten, io.ErrShortWrite
			}
		}
		if readErr != nil {
			if readErr == io.EOF {
				break
			}
			return totalWritten, readErr
		}
	}
	return totalWritten, nil
}
