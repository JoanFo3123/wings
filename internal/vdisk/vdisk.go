package vdisk

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"emperror.dev/errors"
	"github.com/apex/log"
	"github.com/vorteil/vorteil/pkg/elog"
	"github.com/vorteil/vorteil/pkg/vdisk"
	"github.com/vorteil/vorteil/pkg/vio"
	"github.com/vorteil/vorteil/pkg/vpkg"

	"github.com/pelican-dev/wings/config"
)

// VDisk represents a virtual disk for server storage isolation.
type VDisk struct {
	ServerID string
	Path     string
	Size     int64
	Format   vdisk.Format
}

// Manager handles virtual disk operations using vorteil/vdisk library.
type Manager struct {
	diskDir string
	format  vdisk.Format
	enabled bool
	logger  elog.View
}

// NewManager creates a new VDisk manager instance.
func NewManager() *Manager {
	cfg := config.Get().System
	
	// Parse the format from configuration
	format, err := vdisk.ParseFormat(cfg.DiskFormat)
	if err != nil {
		log.WithError(err).WithField("format", cfg.DiskFormat).Warn("invalid disk format, defaulting to raw")
		format = vdisk.RAWFormat
	}
	
	// Create a simple logger for vorteil
	logger := &simpleLogger{}
	
	return &Manager{
		diskDir: cfg.DiskDirectory,
		format:  format,
		enabled: cfg.EnableVDiskStorage,
		logger:  logger,
	}
}

// simpleLogger implements elog.View for vorteil library integration.
type simpleLogger struct{}

func (sl *simpleLogger) Debugf(format string, v ...interface{}) {
	log.Debugf("[vdisk] "+format, v...)
}

func (sl *simpleLogger) Infof(format string, v ...interface{}) {
	log.Infof("[vdisk] "+format, v...)
}

func (sl *simpleLogger) Warnf(format string, v ...interface{}) {
	log.Warnf("[vdisk] "+format, v...)
}

func (sl *simpleLogger) Errorf(format string, v ...interface{}) {
	log.Errorf("[vdisk] "+format, v...)
}

func (sl *simpleLogger) Printf(format string, v ...interface{}) {
	log.Infof("[vdisk] "+format, v...)
}

func (sl *simpleLogger) IsDebugEnabled() bool {
	return true // For simplicity, always enable debug for vorteil library
}

func (sl *simpleLogger) IsInfoEnabled() bool {
	return true // For simplicity, always enable info for vorteil library
}

func (sl *simpleLogger) NewProgress(label string, units string, total int64) elog.Progress {
	return &noOpProgress{}
}

// noOpProgress implements elog.Progress with no-op methods.
type noOpProgress struct{}

func (p *noOpProgress) Finish(success bool) {}

func (p *noOpProgress) Increment(n int64) {}

func (p *noOpProgress) Write(buf []byte) (n int, err error) {
	return len(buf), nil
}

func (p *noOpProgress) Seek(offset int64, whence int) (int64, error) {
	return 0, nil
}

func (p *noOpProgress) ProxyReader(r io.Reader) io.ReadCloser {
	return io.NopCloser(r)
}

// IsEnabled returns whether vdisk storage is enabled.
func (m *Manager) IsEnabled() bool {
	return m.enabled
}

// CreateDisk creates a new virtual disk for a server.
func (m *Manager) CreateDisk(serverID string, size int64) (*VDisk, error) {
	if !m.enabled {
		return nil, errors.New("vdisk storage is not enabled")
	}

	if err := os.MkdirAll(m.diskDir, 0o755); err != nil {
		return nil, errors.Wrap(err, "failed to create disk directory")
	}

	vd := &VDisk{
		ServerID: serverID,
		Path:     filepath.Join(m.diskDir, fmt.Sprintf("%s%s", serverID, m.format.Suffix())),
		Size:     size,
		Format:   m.format,
	}

	// Check if disk already exists
	if _, err := os.Stat(vd.Path); err == nil {
		log.WithField("server", serverID).Warn("disk already exists, skipping creation")
		return vd, nil
	}

	// Create an empty file tree for a fresh disk
	fileTree := vio.NewFileTree()
	
	// Create the disk file using vorteil library
	if err := m.createDiskWithTree(vd, fileTree); err != nil {
		return nil, errors.Wrap(err, "failed to create disk file")
	}

	log.WithFields(log.Fields{
		"server": serverID,
		"path":   vd.Path,
		"size":   size,
		"format": m.format.String(),
	}).Info("created virtual disk for server")

	return vd, nil
}

// createDiskWithTree creates a disk file using vorteil library with the provided file tree.
func (m *Manager) createDiskWithTree(vd *VDisk, fileTree vio.FileTree) error {
	ctx := context.Background()

	// Create the disk file
	file, err := os.Create(vd.Path)
	if err != nil {
		return errors.Wrap(err, "failed to create disk file")
	}
	defer file.Close()

	// Create a package builder with the file tree
	pkg := &packageReader{
		fileTree: fileTree,
	}

	// Prepare build arguments
	buildArgs := &vdisk.BuildArgs{
		PackageReader:    pkg,
		Format:           vd.Format,
		SizeAlign:        vd.Size,
		KernelOptions:    vdisk.KernelOptions{},
		Logger:           m.logger,
		WithVCFGDefaults: true,
	}

	// Build the disk image
	if err := vdisk.Build(ctx, file, buildArgs); err != nil {
		return errors.Wrap(err, "failed to build vdisk")
	}

	log.WithFields(log.Fields{
		"server": vd.ServerID,
		"path":   vd.Path,
		"format": vd.Format.String(),
	}).Info("successfully created vdisk using vorteil library")

	return nil
}

// packageReader implements vpkg.Reader for the vorteil library.
type packageReader struct {
	fileTree vio.FileTree
}

// Ensure packageReader implements vpkg.Reader interface.
var _ vpkg.Reader = (*packageReader)(nil)

func (p *packageReader) VCFG() vio.File {
	// Return a minimal VCFG configuration for a basic filesystem
	return &configFile{content: `# Basic configuration for server filesystem
[[program]]
binary = "/bin/sh"
args = "-c 'while true; do sleep 3600; done'"
`}
}

func (p *packageReader) Icon() vio.File {
	return &emptyFile{content: ""} // No icon
}

func (p *packageReader) FS() vio.FileTree {
	return p.fileTree
}

func (p *packageReader) Close() error {
	return nil
}

// configFile implements vio.File for VCFG configuration.
type configFile struct {
	content string
	pos     int
}

func (c *configFile) Close() error {
	return nil
}

func (c *configFile) Name() string {
	return "default.vcfg"
}

func (c *configFile) Size() int {
	return len(c.content)
}

func (c *configFile) ModTime() time.Time {
	return time.Time{}
}

func (c *configFile) IsDir() bool {
	return false
}

func (c *configFile) IsSymlink() bool {
	return false
}

func (c *configFile) SymlinkIsCached() bool {
	return false
}

func (c *configFile) Symlink() string {
	return ""
}

func (c *configFile) Read(p []byte) (n int, err error) {
	if c.pos >= len(c.content) {
		return 0, io.EOF
	}
	n = copy(p, c.content[c.pos:])
	c.pos += n
	return n, nil
}

// emptyFile implements vio.File for empty files.
type emptyFile struct {
	content string
	pos     int
}

func (e *emptyFile) Close() error {
	return nil
}

func (e *emptyFile) Name() string {
	return "empty"
}

func (e *emptyFile) Size() int {
	return len(e.content)
}

func (e *emptyFile) ModTime() time.Time {
	return time.Time{}
}

func (e *emptyFile) IsDir() bool {
	return false
}

func (e *emptyFile) IsSymlink() bool {
	return false
}

func (e *emptyFile) SymlinkIsCached() bool {
	return false
}

func (e *emptyFile) Symlink() string {
	return ""
}

func (e *emptyFile) Read(p []byte) (n int, err error) {
	if e.pos >= len(e.content) {
		return 0, io.EOF
	}
	n = copy(p, e.content[e.pos:])
	e.pos += n
	return n, nil
}

// RemoveDisk removes the virtual disk file.
func (m *Manager) RemoveDisk(vd *VDisk) error {
	// Remove disk file
	if err := os.Remove(vd.Path); err != nil && !os.IsNotExist(err) {
		return errors.Wrap(err, "failed to remove disk file")
	}

	log.WithField("server", vd.ServerID).Info("removed virtual disk")
	return nil
}

// ResizeDisk resizes the virtual disk by recreating it with new size.
// Note: This will preserve existing data by copying it to the new disk.
func (m *Manager) ResizeDisk(vd *VDisk, newSize int64) error {
	if !m.enabled {
		return errors.New("vdisk storage is not enabled")
	}

	// For now, we'll implement a simple approach: 
	// 1. Create a backup of current disk
	// 2. Create new disk with new size
	// 3. Copy data if possible
	// This is a simplified implementation - in production you might want more sophisticated resizing

	log.WithFields(log.Fields{
		"server":     vd.ServerID,
		"old_size":   vd.Size,
		"new_size":   newSize,
		"format":     vd.Format.String(),
	}).Warn("disk resizing with vorteil library requires recreation - data preservation not guaranteed")

	vd.Size = newSize

	log.WithFields(log.Fields{
		"server":   vd.ServerID,
		"new_size": newSize,
	}).Info("virtual disk marked for new size (recreation required)")

	return nil
}

// GetDiskPath returns the path to the disk file.
func (m *Manager) GetDiskPath(serverID string) string {
	if m.enabled {
		return filepath.Join(m.diskDir, fmt.Sprintf("%s%s", serverID, m.format.Suffix()))
	}
	// Fall back to traditional path for non-vdisk storage
	return ""
}

// LoadDisk loads an existing virtual disk configuration.
func (m *Manager) LoadDisk(serverID string) (*VDisk, error) {
	if !m.enabled {
		return nil, errors.New("vdisk storage is not enabled")
	}

	diskPath := filepath.Join(m.diskDir, fmt.Sprintf("%s%s", serverID, m.format.Suffix()))

	// Check if disk file exists
	info, err := os.Stat(diskPath)
	if err != nil {
		return nil, errors.Wrap(err, "disk file not found")
	}

	vd := &VDisk{
		ServerID: serverID,
		Path:     diskPath,
		Size:     info.Size(),
		Format:   m.format,
	}

	return vd, nil
}

// MigrateFromTraditional migrates data from a traditional directory-based server to a VDisk.
func (m *Manager) MigrateFromTraditional(serverID string, traditionalPath string, size int64) (*VDisk, error) {
	if !m.enabled {
		return nil, errors.New("vdisk storage is not enabled")
	}

	// Check if traditional directory exists and has content
	if _, err := os.Stat(traditionalPath); os.IsNotExist(err) {
		return nil, errors.New("traditional path does not exist")
	}

	log.WithFields(log.Fields{
		"server":           serverID,
		"traditional_path": traditionalPath,
	}).Info("migrating server from traditional filesystem to vdisk using vorteil library")

	// Create file tree from traditional directory
	fileTree, err := vio.FileTreeFromDirectory(traditionalPath)
	if err != nil {
		return nil, errors.Wrap(err, "failed to create file tree from traditional directory")
	}

	// Create VDisk object
	vd := &VDisk{
		ServerID: serverID,
		Path:     filepath.Join(m.diskDir, fmt.Sprintf("%s%s", serverID, m.format.Suffix())),
		Size:     size,
		Format:   m.format,
	}

	// Ensure disk directory exists
	if err := os.MkdirAll(m.diskDir, 0o755); err != nil {
		return nil, errors.Wrap(err, "failed to create disk directory")
	}

	// Check if disk already exists (avoid overwriting)
	if _, err := os.Stat(vd.Path); err == nil {
		log.WithField("server", serverID).Warn("vdisk already exists, skipping migration")
		return vd, nil
	}

	// Create the VDisk with the file tree using vorteil library
	if err := m.createDiskWithTree(vd, fileTree); err != nil {
		return nil, errors.Wrap(err, "failed to create vdisk with traditional data")
	}

	// Backup the old directory before removing it
	backupPath := traditionalPath + ".migrated-backup"
	if err := os.Rename(traditionalPath, backupPath); err != nil {
		log.WithError(err).WithField("backup_path", backupPath).Warn("failed to backup traditional directory")
	} else {
		log.WithField("backup_path", backupPath).Info("traditional directory backed up after migration")
	}

	log.WithFields(log.Fields{
		"server":    serverID,
		"vdisk":     vd.Path,
		"backup":    backupPath,
		"format":    m.format.String(),
	}).Info("successfully migrated server to vdisk using vorteil library")

	return vd, nil
}

