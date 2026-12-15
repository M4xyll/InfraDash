package steps

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// OSFS implements [FS] on the real filesystem below Root ("/" in production).
type OSFS struct {
	Root string
}

func (f OSFS) path(name string) string {
	if f.Root == "" || f.Root == "/" {
		return filepath.Clean(name)
	}
	// Join cleans the result, so ".." components cannot escape Root.
	return filepath.Join(f.Root, filepath.Clean("/"+name))
}

// logical converts a real path back to the path seen through the FS.
func (f OSFS) logical(real string) string {
	if f.Root == "" || f.Root == "/" {
		return real
	}
	rel := strings.TrimPrefix(real, filepath.Clean(f.Root))
	if rel == "" {
		return "/"
	}
	return rel
}

// Stat implements FS.
func (f OSFS) Stat(name string) (fs.FileInfo, error) { return os.Stat(f.path(name)) }

// ReadFile implements FS.
func (f OSFS) ReadFile(name string) ([]byte, error) { return os.ReadFile(f.path(name)) }

// Open implements FS.
func (f OSFS) Open(name string) (io.ReadCloser, error) { return os.Open(f.path(name)) }

// WriteFileAtomic implements FS.
func (f OSFS) WriteFileAtomic(name string, data []byte, perm fs.FileMode) (err error) {
	real := f.path(name)
	tmp, err := os.CreateTemp(filepath.Dir(real), "."+filepath.Base(real)+".tmp-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.Remove(tmp.Name())
		}
	}()
	if _, err = tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err = tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if err = tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), real)
}

// CreateTemp implements FS.
func (f OSFS) CreateTemp(dir, pattern string) (TempFile, error) {
	file, err := os.CreateTemp(f.path(dir), pattern)
	if err != nil {
		return nil, err
	}
	return &osTempFile{File: file, name: f.logical(file.Name())}, nil
}

type osTempFile struct {
	*os.File
	name string
}

func (t *osTempFile) Name() string { return t.name }

// OpenAppend implements FS. The mode is enforced even when the file already
// exists, so a log created with lax permissions is tightened.
func (f OSFS) OpenAppend(name string, perm fs.FileMode) (io.WriteCloser, error) {
	file, err := os.OpenFile(f.path(name), os.O_WRONLY|os.O_APPEND|os.O_CREATE, perm)
	if err != nil {
		return nil, err
	}
	if err := file.Chmod(perm); err != nil {
		_ = file.Close()
		return nil, err
	}
	return file, nil
}

// Rename implements FS.
func (f OSFS) Rename(oldName, newName string) error {
	return os.Rename(f.path(oldName), f.path(newName))
}

// Remove implements FS; a missing file is not an error.
func (f OSFS) Remove(name string) error {
	err := os.Remove(f.path(name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// RemoveAll implements FS.
func (f OSFS) RemoveAll(name string) error {
	p := f.path(name)
	if p == "/" || p == filepath.Clean(f.Root) {
		return errors.New("refusing to remove the filesystem root")
	}
	return os.RemoveAll(p)
}

// MkdirAll implements FS.
func (f OSFS) MkdirAll(name string, perm fs.FileMode) error { return os.MkdirAll(f.path(name), perm) }

// Chmod implements FS.
func (f OSFS) Chmod(name string, perm fs.FileMode) error { return os.Chmod(f.path(name), perm) }

// Chown implements FS (does not follow symlinks).
func (f OSFS) Chown(name string, uid, gid int) error { return os.Lchown(f.path(name), uid, gid) }
