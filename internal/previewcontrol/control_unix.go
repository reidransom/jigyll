//go:build !windows

package previewcontrol

import (
	"os"
	"path/filepath"
	"strconv"
	"syscall"

	"golang.org/x/sys/unix"
)

const connectionRefused = syscall.ECONNREFUSED

func controlDirectory() (string, error) {
	return filepath.Join(os.TempDir(), "jigyll-"+strconv.Itoa(os.Geteuid())), nil
}

func createControlDirectory(dir string) error {
	return os.Mkdir(dir, 0o700)
}

func privateDirectory(_ string, info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(stat.Uid) == os.Geteuid() && info.Mode().Perm()&0o077 == 0
}

func lockFile(file *os.File) error {
	return unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB)
}
