package repositories

import (
	"os"
	"path/filepath"
	"syscall"
)

// writeAtomic writes via a temp file and rename, so a crash never leaves a
// half-written file. With chownToDir, a file written by root (sudo) gets the
// folder's owner, so the service can still read it.
func writeAtomic(path string, data []byte, chownToDir bool) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	fail := func(err error) error {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		return fail(err)
	}
	if chownToDir && os.Geteuid() == 0 {
		if st, err := os.Stat(dir); err == nil {
			if sys, ok := st.Sys().(*syscall.Stat_t); ok {
				if err := tmp.Chown(int(sys.Uid), int(sys.Gid)); err != nil {
					return fail(err)
				}
			}
		}
	}
	if _, err := tmp.Write(data); err != nil {
		return fail(err)
	}
	if err := tmp.Sync(); err != nil {
		return fail(err)
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
