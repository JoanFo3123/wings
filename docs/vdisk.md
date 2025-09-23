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
  
  # Mount disk contents to folders for admin visibility (optional)
  enable_disk_mounting: false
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

### `enable_disk_mounting`
- **Default**: `false`
- **Description**: Whether to mount disk contents to folders for admin visibility
- **Note**: Requires root privileges and loop device support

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

1. Stop all servers
2. Update configuration to enable vdisk storage
3. Restart Wings
4. Wings will automatically create vdisks for existing servers
5. Server data will be copied to new vdisks on first start

### From VDisk to Traditional Storage

1. Stop all servers
2. Update configuration to disable vdisk storage
3. Restart Wings
4. Existing vdisk files remain but are not used

## Troubleshooting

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