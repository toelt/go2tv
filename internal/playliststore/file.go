package playliststore

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"go2tv.app/go2tv/v3/internal/filelock"
)

const fileName = "playlists.json"

// DefaultPath is os.UserConfigDir()/go2tv/playlists.json.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("DefaultPath: %w", err)
	}
	return filepath.Join(dir, "go2tv", fileName), nil
}

// FileStore persists playlists in one JSON file. Each operation reloads the
// file, and writers use a sidecar lock so separate processes do not lose updates.
type FileStore struct {
	path string
	mu   sync.Mutex
}

var _ Store = (*FileStore)(nil)

// NewFileStore returns a store backed by path. Nothing is read until used.
func NewFileStore(path string) *FileStore {
	return &FileStore{path: path}
}

// Path returns the backing file path.
func (s *FileStore) Path() string { return s.path }

// List implements Store.
func (s *FileStore) List() ([]Playlist, error) {
	doc, err := s.load()
	if err != nil {
		return nil, fmt.Errorf("FileStore.List: %w", err)
	}
	return doc.Clone().Playlists, nil
}

// Get implements Store.
func (s *FileStore) Get(id string) (Playlist, bool, error) {
	doc, err := s.load()
	if err != nil {
		return Playlist{}, false, fmt.Errorf("FileStore.Get: %w", err)
	}
	for _, playlist := range doc.Playlists {
		if playlist.ID == id {
			return playlist.Clone(), true, nil
		}
	}
	return Playlist{}, false, nil
}

// Save implements Store. Replacing a playlist keeps its position in the file.
func (s *FileStore) Save(playlist Playlist) error {
	playlist = playlist.Clone()
	if err := validatePlaylist(playlist); err != nil {
		return fmt.Errorf("FileStore.Save: %w", err)
	}

	err := s.update(func(doc Document) (Document, bool, error) {
		index := slices.IndexFunc(doc.Playlists, func(candidate Playlist) bool {
			return candidate.ID == playlist.ID
		})
		if index < 0 {
			doc.Playlists = append(doc.Playlists, playlist.Clone())
			return doc, true, nil
		}
		doc.Playlists[index] = playlist.Clone()
		return doc, true, nil
	})
	if err != nil {
		return fmt.Errorf("FileStore.Save: %w", err)
	}
	return nil
}

// Delete implements Store.
func (s *FileStore) Delete(id string) error {
	if strings.TrimSpace(id) == "" {
		return fmt.Errorf("FileStore.Delete: %w: playlist id is empty", ErrInvalid)
	}

	err := s.update(func(doc Document) (Document, bool, error) {
		index := slices.IndexFunc(doc.Playlists, func(candidate Playlist) bool {
			return candidate.ID == id
		})
		if index < 0 {
			return doc, false, nil
		}
		doc.Playlists = slices.Delete(doc.Playlists, index, index+1)
		return doc, true, nil
	})
	if err != nil {
		return fmt.Errorf("FileStore.Delete: %w", err)
	}
	return nil
}

func (s *FileStore) load() (Document, error) {
	if s.path == "" {
		return Document{}, fmt.Errorf("load: empty path")
	}
	data, err := os.ReadFile(s.path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return Document{Version: CurrentVersion, Playlists: []Playlist{}}, nil
	case err != nil:
		return Document{}, fmt.Errorf("load: %w", err)
	}
	doc, err := decode(data)
	if err != nil {
		return Document{}, fmt.Errorf("load: %w", err)
	}
	return doc, nil
}

// update serializes read-modify-write cycles within this instance and across
// processes. The lock file stays in place so all processes lock the same inode.
func (s *FileStore) update(modify func(Document) (Document, bool, error)) (err error) {
	if s.path == "" {
		return fmt.Errorf("update: empty path")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("update: %w", err)
	}
	lockFile, err := os.OpenFile(s.path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return fmt.Errorf("update: lock: %w", err)
	}
	defer lockFile.Close()
	if err := filelock.Lock(lockFile); err != nil {
		return fmt.Errorf("update: lock: %w", err)
	}
	defer func() {
		if unlockErr := filelock.Unlock(lockFile); unlockErr != nil && err == nil {
			err = fmt.Errorf("update: unlock: %w", unlockErr)
		}
	}()

	doc, err := s.load()
	if err != nil {
		return err
	}
	doc, changed, err := modify(doc)
	if err != nil {
		return err
	}
	if !changed {
		return nil
	}
	if err := s.write(doc); err != nil {
		return err
	}
	return nil
}

// write atomically replaces the file: temporary file, sync, close, rename.
func (s *FileStore) write(doc Document) error {
	data, err := encode(doc.Playlists)
	if err != nil {
		return fmt.Errorf("write: %w", err)
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("write: %w", err)
	}

	tmp, err := os.CreateTemp(dir, "."+fileName+"-*.tmp")
	if err != nil {
		return fmt.Errorf("write: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if err := writeSync(tmp, data); err != nil {
		return fmt.Errorf("write: %w", err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("write: rename: %w", err)
	}
	syncDir(dir)
	return nil
}

func writeSync(file *os.File, data []byte) error {
	if runtime.GOOS != "windows" {
		if err := file.Chmod(0o600); err != nil {
			_ = file.Close()
			return err
		}
	}
	n, err := file.Write(data)
	if err != nil {
		_ = file.Close()
		return err
	}
	if n != len(data) {
		_ = file.Close()
		return io.ErrShortWrite
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}

// syncDir persists the rename where directory syncing is supported.
func syncDir(dir string) {
	if runtime.GOOS == "windows" {
		return
	}
	directory, err := os.Open(dir)
	if err != nil {
		return
	}
	_ = directory.Sync()
	_ = directory.Close()
}
