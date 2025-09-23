# VDisk Storage Isolation

This document describes the vdisk-based storage isolation feature in Wings, which provides filesystem isolation for game servers to prevent issues like fork bombs from affecting the host system or other servers.

## Overview

The vdisk storage isolation feature creates a virtual disk file for each server, which can be mounted as a filesystem. This provides several benefits:

- **Isolation**: Each server runs in its own isolated filesystem, preventing one server from affecting others
- **Security**: Fork bombs and similar attacks are contained within the server's virtual disk
- **Flexibility**: Support for multiple disk formats (raw, qcow2, etc.)
- **Management**: Better resource tracking and quota enforcement

## Configuration

Add the following configuration options to your Wings configuration file:

```yaml
system:
  # Directory where virtual disk files are stored
  disk_directory: "/var/lib/pelican/disks"
  
  # Virtual disk format (raw, qcow2, vmdk, etc.)
  disk_format: "raw"
  
  # Enable vdisk-based storage isolation
  enable_vdisk_storage: false
  
  # Use loop devices for migration (disable if causing issues)
  vdisk_migration_use_loop_devices: true
```

## Configuration Options

### `disk_directory`
- **Default**: `/var/lib/pelican/disks`
- **Description**: Directory where virtual disk files are stored
- **Example**: `/var/lib/pelican/disks`

### `disk_format`
- **Default**: `raw`
- **Description**: Format for virtual disk files
- **Supported formats**: 
  - `raw` - Raw disk image (recommended for performance)
  - `qcow2` - QEMU Copy On Write format (space efficient)
  - `vmdk` - VMware disk format
  - `vhd` - Virtual Hard Disk format
- **Example**: `raw`

### `enable_vdisk_storage`
- **Default**: `false`
- **Description**: Enable vdisk-based storage isolation
- **Note**: When disabled, Wings uses traditional directory-based storage

### `vdisk_migration_use_loop_devices`
- **Default**: `true`
- **Description**: Whether to use loop devices for migration operations
- **Note**: Set to `false` if loop device setup fails or causes issues

## Disk Formats

### Raw Format (Recommended)
- Best performance
- Direct file access
- Easy to resize
- Supported on all systems

### QCOW2 Format
- Space efficient (only allocates used space)
- Snapshot support
- Requires qemu-img for creation
- Good for development environments

## Requirements

### Basic Requirements (Raw format)
- Sufficient disk space in `disk_directory`
- File system permissions to create and modify files

### Mounting Requirements (Optional)
- Root privileges or appropriate sudo configuration
- Loop device support (`/dev/loop*`)
- `losetup` command available
- `mount`/`umount` commands available

### Format-Specific Requirements

#### QCOW2
- `qemu-img` command available
- For mounting: `qemu-nbd` or similar tools

## Usage Examples

### Basic Setup (Raw format, no mounting)

```yaml
system:
  enable_vdisk_storage: true
  disk_format: "raw"
  disk_directory: "/var/lib/pelican/disks"
  enable_disk_mounting: false
```

This configuration:
- Creates raw disk files in `/var/lib/pelican/disks/`
- Each server gets an isolated filesystem
- No mounting to folders (servers access disk directly)

### Advanced Setup (Raw format with mounting)

```yaml
system:
  enable_vdisk_storage: true
  disk_format: "raw"
  disk_directory: "/var/lib/pelican/disks"
  enable_disk_mounting: true
  data: "/var/lib/pelican/volumes"
```

This configuration:
- Creates raw disk files in `/var/lib/pelican/disks/`
- Mounts disk contents to `/var/lib/pelican/volumes/{server-id}/`
- Admins can browse server files through the mounted directories

### Space-Efficient Setup (QCOW2 format)

```yaml
system:
  enable_vdisk_storage: true
  disk_format: "qcow2"
  disk_directory: "/var/lib/pelican/disks"
  enable_disk_mounting: false
```

This configuration:
- Creates QCOW2 disk files (space efficient)
- Good for environments with many small servers

## File Structure

With vdisk storage enabled, the file structure looks like:

```
/var/lib/pelican/
├── disks/                          # Virtual disk files
│   ├── server-uuid-1.raw
│   ├── server-uuid-2.raw
│   └── server-uuid-3.qcow2
└── volumes/                        # Optional mount points
    ├── server-uuid-1/              # Mounted disk contents
    ├── server-uuid-2/
    └── server-uuid-3/
```

## Performance Considerations

### Raw Format
- **Pros**: Best performance, direct I/O
- **Cons**: Allocates full disk space immediately

### QCOW2 Format  
- **Pros**: Space efficient, only allocates used space
- **Cons**: Slight performance overhead, requires qemu-img

### Mounting
- **Pros**: Easy admin access to server files
- **Cons**: Requires root privileges, uses loop devices

## Migration

### From Traditional to VDisk Storage

When enabling VDisk storage on an existing Wings installation, the system automatically handles migration:

1. **Automatic Detection**: When VDisk is enabled, Wings automatically detects existing servers in `/var/lib/pelican/volumes/`
2. **Seamless Migration**: Each existing server directory is automatically migrated to a VDisk on first access
3. **Data Preservation**: All server files and directory structures are preserved during migration
4. **Backup Creation**: The original directory is renamed to `server-directory.migrated-backup` for safety

#### Migration Process

1. Enable VDisk storage in configuration:
```yaml
system:
  enable_vdisk_storage: true
  disk_format: "raw"
```

2. Restart Wings
3. On next server access, Wings will:
   - Detect existing traditional directory
   - Create a new VDisk with appropriate size
   - Copy all data to the VDisk
   - Back up the original directory
   - Continue with VDisk-based operation

#### Migration Requirements

- **Root privileges**: Required for loop device operations during migration
- **Sufficient disk space**: VDisk files require full allocation (for raw format)
- **Time**: Migration time depends on server data size

#### Migration Safety

- **Non-destructive**: Original directories are backed up, not deleted
- **Atomic**: Migration either completes fully or fails cleanly
- **Rollback**: Can disable VDisk storage to return to traditional mode
- **Logging**: Full migration process is logged for monitoring

### From VDisk to Traditional Storage

To revert from VDisk to traditional storage:

1. Stop all servers
2. Update configuration to disable vdisk storage:
```yaml
system:
  enable_vdisk_storage: false
```
3. Restart Wings
4. Restore backup directories if needed:
```bash
# For each server, restore from backup
mv /var/lib/pelican/volumes/server-id.migrated-backup /var/lib/pelican/volumes/server-id
```

### Troubleshooting Migration

#### "failed to migrate from traditional filesystem"
- **Primary solution**: Set `vdisk_migration_use_loop_devices: false` in config to use fallback migration
- Ensure Wings is running with root privileges
- Check available disk space in `disk_directory`
- Verify `/dev/loop*` devices are available: `losetup -f`
- Check Wings logs for detailed error information

#### "failed to set up loop device for migration"
- **Quick fix**: Set `vdisk_migration_use_loop_devices: false` in config
- Ensure running as root
- Check that loop device kernel module is loaded: `lsmod | grep loop`
- If not loaded, try: `modprobe loop`
- Verify loop devices are available: `losetup -f`
- Check for existing loop device usage: `losetup -l`

### Troubleshooting Migration

### Common Issues

#### "vdisk storage is not enabled"
- Check `enable_vdisk_storage` is set to `true`
- Restart Wings after configuration changes

#### "failed to set up loop device"
- Ensure running as root or with appropriate privileges
- Check `/dev/loop*` devices are available
- Verify `losetup` command is installed

#### "failed to mount disk"
- Check mount point permissions
- Ensure filesystem on disk is valid (ext4)
- Verify `mount` command is available

#### QCOW2 creation fails
- Install `qemu-img` command
- Check disk space in `disk_directory`

### Debugging

Enable debug logging to see vdisk operations:

```yaml
debug: true
```

Check Wings logs for vdisk-related messages:
```bash
tail -f /var/log/pelican/wings.log | grep -i vdisk
```

## Security Considerations

- Ensure `disk_directory` has appropriate permissions (750 or 755)
- Virtual disk files contain server data - protect accordingly
- Mounting requires root privileges - ensure proper sudo configuration
- Consider disk space limits and monitoring

## Performance Tuning

### For High I/O Workloads
- Use raw format for best performance
- Place `disk_directory` on fast storage (SSD)
- Consider disabling mounting if not needed

### For Space Efficiency
- Use qcow2 format
- Monitor actual disk usage vs allocated space
- Consider compression for archive/backup storage