// Package transport terminates Cypher HTTPS at its installation boundary.
package transport

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

func privateFile(f *os.File, directory bool) bool {
	info, err := f.Stat()
	if err != nil {
		return false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && (stat.Uid == 0 || stat.Uid == uint32(os.Geteuid())) &&
		info.Mode().Perm()&0077 == 0 &&
		((directory && info.IsDir()) || (!directory && info.Mode().IsRegular() && stat.Nlink == 1))
}

// Credential reads one named service credential from a supervisor-owned private directory.
// The supervisor owns the path's ancestors. Both final components are opened without following links.
func Credential(directory, name string) ([]byte, error) {
	denied := errors.New("private service credential unavailable")
	if !filepath.IsAbs(directory) || filepath.Base(name) != name || name == "." || name == ".." {
		return nil, denied
	}
	fd, err := syscall.Open(directory, syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, denied
	}
	dir := os.NewFile(uintptr(fd), "credentials")
	defer dir.Close()
	if !privateFile(dir, true) {
		return nil, denied
	}
	item, err := syscall.Openat(fd, name, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, denied
	}
	file := os.NewFile(uintptr(item), name)
	defer file.Close()
	if !privateFile(file, false) {
		return nil, denied
	}
	data, err := io.ReadAll(io.LimitReader(file, 65537))
	if err != nil || len(data) == 0 || len(data) > 65536 {
		return nil, denied
	}
	return data, nil
}
