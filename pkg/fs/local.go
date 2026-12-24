package fs

import (
	"context"
	"fmt"
	"hash/crc32"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/pkg/errors"
	log "github.com/sirupsen/logrus"
)

// LocalConfig is the storage configuration for local file system
type LocalConfig struct {
	DataDir string `toml:"data_dir"`
}

// Local implements local file storage
type Local struct {
	rootDir      string
	WebUIEnabled bool
	NoListing    bool
}

func NewLocal(rootDir string, webUIEnabled bool, noListing bool) (*Local, error) {
	return &Local{rootDir: rootDir, WebUIEnabled: webUIEnabled, NoListing: noListing}, nil
}

func (l *Local) Open(name string) (http.File, error) {
	if name == "/index.html" && l.WebUIEnabled {
		return os.Open("./html/index.html")
	}
	path := filepath.Join(l.rootDir, name)
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}

	// If NoListing is enabled, prevent directory listings by returning 404
	if l.NoListing {
		stat, err := file.Stat()
		if err != nil {
			file.Close()
			return nil, err
		}
		if stat.IsDir() {
			file.Close()
			return nil, os.ErrNotExist
		}
	}

	return file, nil
}

func (l *Local) Delete(_ctx context.Context, name string) error {
	path := filepath.Join(l.rootDir, name)
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("failed to delete file %s: %w", path, err)
	}
	return nil
}

func (l *Local) Create(_ctx context.Context, name string, reader io.Reader) (int64, error) {
	var (
		logger = log.WithField("name", name)
		path   = filepath.Join(l.rootDir, name)
	)

	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return 0, errors.Wrapf(err, "failed to mkdir: %s", path)
	}

	logger.Infof("creating file: %s", path)
	written, err := l.copyFile(reader, path)
	if err != nil {
		return 0, errors.Wrap(err, "failed to copy file")
	}

	logger.Debugf("written %d bytes", written)
	return written, nil
}

// copyFile writes to a temporary file and renames it when it is complete. A failed or interrupted
// copy must not leave a partial file at destinationPath, the updater treats any file it finds there
// as a downloaded episode.
func (l *Local) copyFile(source io.Reader, destinationPath string) (_ int64, err error) {
	// The name is short, because destinationPath can already have the longest name the file system allows
	dir, name := filepath.Split(destinationPath)
	tempPath := filepath.Join(dir, fmt.Sprintf(".%08x.tmp", crc32.ChecksumIEEE([]byte(name))))

	dest, err := os.Create(tempPath)
	if err != nil {
		return 0, errors.Wrap(err, "failed to create destination file")
	}

	defer func() {
		if err != nil {
			dest.Close()
			os.Remove(tempPath)
		}
	}()

	written, err := io.Copy(dest, source)
	if err != nil {
		return 0, errors.Wrap(err, "failed to copy data")
	}

	if err := dest.Close(); err != nil {
		return 0, errors.Wrap(err, "failed to close destination file")
	}

	if err := os.Rename(tempPath, destinationPath); err != nil {
		// Windows does not replace a file while it is open, for example a feed which is served right now
		if err := overwriteFile(tempPath, destinationPath); err != nil {
			return 0, errors.Wrap(err, "failed to replace destination file")
		}
	}

	return written, nil
}

func overwriteFile(sourcePath, destinationPath string) error {
	source, err := os.Open(sourcePath)
	if err != nil {
		return err
	}

	dest, err := os.Create(destinationPath)
	if err == nil {
		_, err = io.Copy(dest, source)
		if closeErr := dest.Close(); err == nil {
			err = closeErr
		}
	}

	source.Close()
	if err != nil {
		return err
	}
	return os.Remove(sourcePath)
}

func (l *Local) Size(_ctx context.Context, name string) (int64, error) {
	file, err := l.Open(name)
	if err != nil {
		return 0, err
	}
	defer file.Close()

	stat, err := file.Stat()
	if err != nil {
		return 0, err
	}

	return stat.Size(), nil
}
