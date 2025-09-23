# Virtual Disk Isolation

This document describes the virtual disk isolation feature that provides enhanced security and isolation between servers.

## Overview

Virtual disk isolation creates separate virtual disk images for each server instead of using shared filesystem directories with quota enforcement. This provides complete filesystem isolation and prevents attacks like forkbombs from affecting other servers on the same node.

## Benefits

- **Complete Isolation**: Each server has its own virtual disk image and filesystem
- **Forkbomb Protection**: Filesystem-level attacks cannot affect other servers
- **Resource Control**: Better control over disk I/O and filesystem resources
- **Data Integrity**: Corruption in one server's filesystem doesn't affect others
- **Backup/Migration**: Easier to backup and migrate individual server data

## Configuration

Add the following to your Wings configuration file (`/etc/pelican/config.yml`):

```yaml
system:
  virtual_disk:
    # Enable virtual disk isolation
    enabled: true
    
    # Directory where virtual disk images are stored
    disk_directory: "/var/lib/pelican/disks"
    
    # Directory where virtual disks are mounted
    mount_directory: "/var/lib/pelican/mounts"
    
    # Virtual disk format (raw, qcow2, vmdk, etc.)
    format: "raw"
    
    # Filesystem type to create on virtual disks
    filesystem: "ext4"
    
    # Default size for new virtual disks (5GB)
    default_size: 5368709120
```

## Supported Formats

- **raw**: Uncompressed raw disk images (default)
- **qcow2**: QEMU Copy-on-Write format with compression
- **vmdk**: VMware virtual disk format
- **vhd**: Microsoft Virtual Hard Disk format

## Requirements

Virtual disk isolation requires:

- Root privileges for mounting/unmounting
- `losetup` command for loop device management
- `mkfs.ext4` (or other filesystem tools)
- Sufficient disk space for virtual disk images

## Performance Considerations

- **Disk Space**: Each server requires its own disk image
- **I/O Overhead**: Additional layer between filesystem and storage
- **Memory Usage**: Each mounted filesystem consumes kernel memory
- **Startup Time**: Servers take longer to start due to disk mounting

## Migration

When enabling virtual disk isolation on an existing Wings installation:

1. **Backup existing data** - Server files will be migrated to virtual disks
2. **Configure virtual disk settings** in Wings configuration
3. **Restart Wings** - Virtual disks will be created and data migrated
4. **Verify operation** - Check that servers start correctly with virtual disks

## Troubleshooting

### Mount Failures

If virtual disks fail to mount:

```bash
# Check available loop devices
sudo losetup -l

# Manually check disk image
sudo file /var/lib/pelican/disks/server-id.raw

# Check filesystem
sudo fsck /dev/loop0
```

### Performance Issues

If experiencing performance issues:

- Consider using faster storage for virtual disk images
- Tune filesystem mount options
- Monitor disk I/O using `iostat` or similar tools
- Consider using qcow2 format for better space efficiency

### Cleanup

To remove virtual disk for a server:

```bash
# Unmount (Wings handles this automatically)
sudo umount /var/lib/pelican/mounts/server-id

# Remove loop device
sudo losetup -d /dev/loopX

# Remove disk image (optional, for permanent deletion)
sudo rm /var/lib/pelican/disks/server-id.raw
```

## Security Benefits

Virtual disk isolation provides several security advantages:

1. **Filesystem Isolation**: Complete separation prevents cross-server attacks
2. **Resource Exhaustion Protection**: One server cannot exhaust inodes or filesystem resources for others
3. **Privilege Escalation Prevention**: Filesystem-level exploits are contained
4. **Data Leakage Prevention**: No shared directories that could expose data between servers

## Integration with Quota Enforcement

Virtual disk isolation works alongside the existing quota enforcement system:

- Virtual disks are created with the server's configured disk size
- Real-time quota enforcement still applies within each virtual disk
- SFTP uploads and decompression operations remain quota-aware
- Multiple layers of protection against disk space abuse