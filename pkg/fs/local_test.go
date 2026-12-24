package fs

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
)

var (
	testCtx = context.Background()
)

func TestNewLocal(t *testing.T) {
	local, err := NewLocal("", false, false)
	assert.NoError(t, err)
	assert.NotNil(t, local)
}

func TestLocal_Create(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "")
	assert.NoError(t, err)

	stor, err := NewLocal(tmpDir, false, false)
	assert.NoError(t, err)

	written, err := stor.Create(testCtx, "1/test", bytes.NewBuffer([]byte{1, 5, 7, 8, 3}))
	assert.NoError(t, err)
	assert.EqualValues(t, 5, written)

	stat, err := os.Stat(filepath.Join(tmpDir, "1", "test"))
	assert.NoError(t, err)
	assert.EqualValues(t, 5, stat.Size())
}

func TestLocal_CreateFailedCopy(t *testing.T) {
	tmpDir := t.TempDir()

	stor, err := NewLocal(tmpDir, false, false)
	assert.NoError(t, err)

	broken := func() io.Reader {
		return io.MultiReader(bytes.NewBufferString("new"), iotest.ErrReader(errors.New("no space left on device")))
	}

	// No partial file for a new episode
	_, err = stor.Create(testCtx, "1/test", broken())
	assert.Error(t, err)
	_, err = stor.Size(testCtx, "1/test")
	assert.True(t, os.IsNotExist(err))

	// An existing file keeps its content
	_, err = stor.Create(testCtx, "1/test", bytes.NewBufferString("complete"))
	assert.NoError(t, err)
	_, err = stor.Create(testCtx, "1/test", broken())
	assert.Error(t, err)
	data, err := os.ReadFile(filepath.Join(tmpDir, "1", "test"))
	assert.NoError(t, err)
	assert.Equal(t, "complete", string(data))

	// No temporary files are left
	entries, err := os.ReadDir(filepath.Join(tmpDir, "1"))
	assert.NoError(t, err)
	assert.Len(t, entries, 1)
}

func TestLocal_CreateLongName(t *testing.T) {
	stor, err := NewLocal(t.TempDir(), false, false)
	assert.NoError(t, err)

	name := strings.Repeat("a", 251) + ".mp3"
	_, err = stor.Create(testCtx, name, bytes.NewBufferString("episode"))
	assert.NoError(t, err)

	size, err := stor.Size(testCtx, name)
	assert.NoError(t, err)
	assert.EqualValues(t, 7, size)
}

func TestLocal_CreateWhileOpen(t *testing.T) {
	tmpDir := t.TempDir()

	stor, err := NewLocal(tmpDir, false, false)
	assert.NoError(t, err)
	_, err = stor.Create(testCtx, "feed.xml", bytes.NewBufferString("old feed"))
	assert.NoError(t, err)

	reader, err := stor.Open("feed.xml")
	assert.NoError(t, err)
	defer reader.Close()

	_, err = stor.Create(testCtx, "feed.xml", bytes.NewBufferString("new"))
	assert.NoError(t, err)
	data, err := os.ReadFile(filepath.Join(tmpDir, "feed.xml"))
	assert.NoError(t, err)
	assert.Equal(t, "new", string(data))

	entries, err := os.ReadDir(tmpDir)
	assert.NoError(t, err)
	assert.Len(t, entries, 1)
}

func TestLocal_Size(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "")
	assert.NoError(t, err)

	defer os.RemoveAll(tmpDir)

	stor, err := NewLocal(tmpDir, false, false)
	assert.NoError(t, err)

	_, err = stor.Create(testCtx, "1/test", bytes.NewBuffer([]byte{1, 5, 7, 8, 3}))
	assert.NoError(t, err)

	sz, err := stor.Size(testCtx, "1/test")
	assert.NoError(t, err)
	assert.EqualValues(t, 5, sz)
}

func TestLocal_NoSize(t *testing.T) {
	stor, err := NewLocal("", false, false)
	assert.NoError(t, err)

	_, err = stor.Size(testCtx, "1/test")
	assert.True(t, os.IsNotExist(err))
}

func TestLocal_Delete(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "")
	assert.NoError(t, err)

	stor, err := NewLocal(tmpDir, false, false)
	assert.NoError(t, err)

	_, err = stor.Create(testCtx, "1/test", bytes.NewBuffer([]byte{1, 5, 7, 8, 3}))
	assert.NoError(t, err)

	err = stor.Delete(testCtx, "1/test")
	assert.NoError(t, err)

	_, err = stor.Size(testCtx, "1/test")
	assert.True(t, os.IsNotExist(err))

	_, err = os.Stat(filepath.Join(tmpDir, "1", "test"))
	assert.True(t, os.IsNotExist(err))

	err = stor.Delete(testCtx, "1/test")
	assert.True(t, errors.Is(err, os.ErrNotExist))
}

func TestLocal_copyFile(t *testing.T) {
	reader := bytes.NewReader([]byte{1, 2, 4})
	tmpDir, err := os.MkdirTemp("", "")
	assert.NoError(t, err)

	file := filepath.Join(tmpDir, "1")

	l := &Local{}
	size, err := l.copyFile(reader, file)
	assert.NoError(t, err)
	assert.EqualValues(t, 3, size)

	stat, err := os.Stat(file)
	assert.NoError(t, err)
	assert.EqualValues(t, 3, stat.Size())
}

func TestLocal_NoListing(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "")
	assert.NoError(t, err)
	defer os.RemoveAll(tmpDir)

	// Create a file inside a subdirectory
	stor, err := NewLocal(tmpDir, false, true)
	assert.NoError(t, err)

	_, err = stor.Create(testCtx, "feed1/episode.mp3", bytes.NewBuffer([]byte{1, 2, 3}))
	assert.NoError(t, err)

	// Opening a file should work
	file, err := stor.Open("/feed1/episode.mp3")
	assert.NoError(t, err)
	file.Close()

	// Opening a directory should return ErrNotExist when NoListing is enabled
	_, err = stor.Open("/feed1")
	assert.True(t, os.IsNotExist(err))

	// Opening root should also return ErrNotExist
	_, err = stor.Open("/")
	assert.True(t, os.IsNotExist(err))
}

func TestLocal_NoListing_Disabled(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "")
	assert.NoError(t, err)
	defer os.RemoveAll(tmpDir)

	// Create storage with NoListing disabled
	stor, err := NewLocal(tmpDir, false, false)
	assert.NoError(t, err)

	_, err = stor.Create(testCtx, "feed1/episode.mp3", bytes.NewBuffer([]byte{1, 2, 3}))
	assert.NoError(t, err)

	// Opening a directory should work when NoListing is disabled
	file, err := stor.Open("/feed1")
	assert.NoError(t, err)
	file.Close()
}
