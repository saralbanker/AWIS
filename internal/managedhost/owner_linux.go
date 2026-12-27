package managedhost

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"golang.org/x/sys/unix"
)

// owner holds an inode-level lease on the dedicated directory. Keeping the
// inode open avoids lock-file replacement and makes path aliases contend.
type owner struct {
	fd int
}

func takeOwnership(path string, attestation Ownership) (*owner, error) {
	if !attestation.DedicatedUID || attestation.UID <= 0 ||
		os.Getuid() != attestation.UID || os.Geteuid() != attestation.UID {
		return nil, errors.New("an attested dedicated non-root service UID is required")
	}
	if !filepath.IsAbs(path) || path != filepath.Clean(path) || !databaseName(filepath.Base(path)) {
		return nil, errors.New("database requires a clean absolute path and a plain filename")
	}
	dir := filepath.Dir(path)
	if err := verifyAncestors(filepath.Dir(dir), uint32(attestation.UID)); err != nil {
		return nil, err
	}
	fd, err := unix.Open(dir, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("open dedicated database directory: %w", err)
	}
	lease := &owner{fd: fd}
	if err := lease.prepare(filepath.Base(path), uint32(attestation.UID)); err != nil {
		return nil, errors.Join(err, lease.close())
	}
	return lease, nil
}

func verifyAncestors(path string, uid uint32) error {
	for {
		var stat unix.Stat_t
		if err := unix.Lstat(path, &stat); err != nil {
			return fmt.Errorf("inspect database ancestor %q: %w", path, err)
		}
		if stat.Mode&unix.S_IFMT != unix.S_IFDIR || (stat.Uid != 0 && stat.Uid != uid) {
			return fmt.Errorf("database ancestor %q is replaceable by another UID", path)
		}
		writableByOthers := stat.Mode&0o022 != 0
		rootSticky := stat.Uid == 0 && stat.Mode&unix.S_ISVTX != 0
		if writableByOthers && !rootSticky {
			return fmt.Errorf("database ancestor %q is writable by another UID", path)
		}
		if path == "/" {
			return nil
		}
		path = filepath.Dir(path)
	}
}

func databaseName(name string) bool {
	if name == "" || strings.HasPrefix(name, ".") ||
		strings.HasSuffix(name, "-wal") || strings.HasSuffix(name, "-shm") ||
		strings.HasSuffix(name, "-journal") {
		return false
	}
	for _, char := range name {
		if char > unicode.MaxASCII || (!unicode.IsLetter(char) && !unicode.IsDigit(char) &&
			!strings.ContainsRune("._-", char)) {
			return false
		}
	}
	return true
}

func (o *owner) prepare(name string, uid uint32) error {
	var dir unix.Stat_t
	if err := unix.Fstat(o.fd, &dir); err != nil {
		return fmt.Errorf("inspect dedicated database directory: %w", err)
	}
	if dir.Uid != uid || dir.Mode&0o7777 != 0o700 {
		return errors.New("database directory must be owned by the service UID with mode 0700")
	}
	var filesystem unix.Statfs_t
	if err := unix.Fstatfs(o.fd, &filesystem); err != nil {
		return fmt.Errorf("identify database filesystem: %w", err)
	}
	switch filesystem.Type {
	case unix.EXT4_SUPER_MAGIC, unix.XFS_SUPER_MAGIC, unix.BTRFS_SUPER_MAGIC,
		unix.TMPFS_MAGIC, unix.OVERLAYFS_SUPER_MAGIC:
	default:
		return fmt.Errorf("database filesystem %#x is outside the local ownership profile", filesystem.Type)
	}
	if err := unix.Flock(o.fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		if errors.Is(err, unix.EWOULDBLOCK) {
			return ErrOwned
		}
		return fmt.Errorf("lease dedicated database directory: %w", err)
	}
	if err := o.checkFiles(name, dir.Dev, uid); err != nil {
		return err
	}
	return o.ensureDatabaseFile(name)
}

func (o *owner) checkFiles(name string, device uint64, uid uint32) error {
	mainExists := false
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		var stat unix.Stat_t
		err := unix.Fstatat(o.fd, name+suffix, &stat, unix.AT_SYMLINK_NOFOLLOW)
		if errors.Is(err, unix.ENOENT) {
			continue
		}
		if err != nil {
			return fmt.Errorf("inspect database file %q: %w", name+suffix, err)
		}
		if stat.Uid != uid || stat.Dev != device || stat.Nlink != 1 ||
			stat.Mode&unix.S_IFMT != unix.S_IFREG || stat.Mode&0o7777 != 0o600 {
			return fmt.Errorf("database file %q must be a private, single-link regular file", name+suffix)
		}
		if suffix != "" && !mainExists {
			return fmt.Errorf("database sidecar %q has no main database", name+suffix)
		}
		mainExists = true
	}
	return nil
}

func (o *owner) ensureDatabaseFile(name string) error {
	fd, err := unix.Openat(o.fd, name, unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC|unix.O_RDWR, 0o600)
	if errors.Is(err, unix.EEXIST) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("create private database file: %w", err)
	}
	return errors.Join(unix.Fchmod(fd, 0o600), unix.Close(fd))
}

func (o *owner) close() error { return unix.Close(o.fd) }
