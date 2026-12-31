package playliststore

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func playlistForTest(id string) Playlist {
	return Playlist{
		ID:   id,
		Name: "Playlist " + id,
		Items: []Item{
			{Path: "/media/" + id + ".mp4"},
		},
	}
}

func TestDefaultPath(t *testing.T) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		t.Fatalf("UserConfigDir: %v", err)
	}
	got, err := DefaultPath()
	if err != nil {
		t.Fatalf("DefaultPath: %v", err)
	}
	want := filepath.Join(configDir, "go2tv", "playlists.json")
	if got != want {
		t.Fatalf("DefaultPath = %q, want %q", got, want)
	}
}

func TestFileStoreLifecycle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "playlists.json")
	store := NewFileStore(path)
	if playlists, err := store.List(); err != nil || len(playlists) != 0 {
		t.Fatalf("empty List = %v, %v; want no playlists", playlists, err)
	}

	first := playlistForTest("first")
	first.Items = append(first.Items, Item{Path: "/media/unicode-💾.mp4"})
	if err := store.Save(first); err != nil {
		t.Fatalf("Save first: %v", err)
	}
	first.Items[0].Path = "caller mutation"
	got, ok, err := store.Get("first")
	if err != nil || !ok {
		t.Fatalf("Get first = %v, %v, %v; want found", got, ok, err)
	}
	if got.Items[0].Path != "/media/first.mp4" {
		t.Fatalf("stored path = %q, want original caller path", got.Items[0].Path)
	}

	if err := store.Save(playlistForTest("second")); err != nil {
		t.Fatalf("Save second: %v", err)
	}
	replacement := playlistForTest("first")
	replacement.Name = "Renamed"
	replacement.Items = []Item{{Path: "/media/replacement.mp4"}}
	if err := store.Save(replacement); err != nil {
		t.Fatalf("Save replacement: %v", err)
	}
	playlists, err := store.List()
	if err != nil || len(playlists) != 2 {
		t.Fatalf("List after replacement = %v, %v; want two playlists", playlists, err)
	}
	if playlists[0].ID != "first" || playlists[0].Name != "Renamed" || playlists[1].ID != "second" {
		t.Fatalf("replacement changed order or identity: %+v", playlists)
	}

	if err := store.Delete("missing"); err != nil {
		t.Fatalf("Delete missing: %v", err)
	}
	if err := store.Delete("first"); err != nil {
		t.Fatalf("Delete first: %v", err)
	}
	if _, ok, err := store.Get("first"); err != nil || ok {
		t.Fatalf("Get deleted = ok %v, err %v; want absent", ok, err)
	}
	fresh := NewFileStore(path)
	playlists, err = fresh.List()
	if err != nil || len(playlists) != 1 || playlists[0].ID != "second" {
		t.Fatalf("fresh List = %v, %v; want only second", playlists, err)
	}
}

func TestFileStoreRejectsInvalidPlaylists(t *testing.T) {
	tooManyItems := make([]Item, MaxItemsPerPlaylist+1)
	tt := []struct {
		name     string
		playlist Playlist
	}{
		{name: "empty id", playlist: Playlist{Name: "Name"}},
		{name: "blank name", playlist: Playlist{ID: "id", Name: " \t"}},
		{name: "empty path", playlist: Playlist{ID: "id", Name: "Name", Items: []Item{{Path: " "}}}},
		{name: "duplicate path", playlist: Playlist{ID: "id", Name: "Name", Items: []Item{{Path: "a"}, {Path: "a"}}}},
		{name: "too many items", playlist: Playlist{ID: "id", Name: "Name", Items: tooManyItems}},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			store := NewFileStore(filepath.Join(t.TempDir(), "playlists.json"))
			if err := store.Save(tc.playlist); !errors.Is(err, ErrInvalid) {
				t.Fatalf("Save error = %v, want ErrInvalid", err)
			}
			if _, err := os.Stat(store.Path()); !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("invalid Save created a file: %v", err)
			}
		})
	}
}

func TestFileStoreCorruptDocumentsArePreserved(t *testing.T) {
	tt := []struct {
		name    string
		content string
	}{
		{name: "empty file", content: ""},
		{name: "bad json", content: "{"},
		{name: "future version", content: `{"version":2,"playlists":[]}`},
		{name: "duplicate id", content: `{"version":1,"playlists":[{"id":"same","name":"one","items":[]},{"id":"same","name":"two","items":[]}]}`},
		{name: "duplicate path", content: `{"version":1,"playlists":[{"id":"one","name":"one","items":[{"path":"a"},{"path":"a"}]}]}`},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "playlists.json")
			if err := os.WriteFile(path, []byte(tc.content), 0o600); err != nil {
				t.Fatalf("WriteFile: %v", err)
			}
			store := NewFileStore(path)
			if _, err := store.List(); !errors.Is(err, ErrCorrupt) {
				t.Fatalf("List error = %v, want ErrCorrupt", err)
			}
			if _, _, err := store.Get("one"); !errors.Is(err, ErrCorrupt) {
				t.Fatalf("Get error = %v, want ErrCorrupt", err)
			}
			if err := store.Save(playlistForTest("new")); !errors.Is(err, ErrCorrupt) {
				t.Fatalf("Save error = %v, want ErrCorrupt", err)
			}
			if err := store.Delete("one"); !errors.Is(err, ErrCorrupt) {
				t.Fatalf("Delete error = %v, want ErrCorrupt", err)
			}
			content, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("ReadFile: %v", err)
			}
			if string(content) != tc.content {
				t.Fatalf("corrupt file overwritten: %q", content)
			}

			repaired := `{"version":1,"playlists":[]}`
			if err := os.WriteFile(path, []byte(repaired), 0o600); err != nil {
				t.Fatalf("repair WriteFile: %v", err)
			}
			if playlists, err := store.List(); err != nil || len(playlists) != 0 {
				t.Fatalf("List after repair = %v, %v; want empty", playlists, err)
			}
		})
	}
}

func TestFileStoreSharedInstances(t *testing.T) {
	path := filepath.Join(t.TempDir(), "playlists.json")
	a, b := NewFileStore(path), NewFileStore(path)
	if err := a.Save(playlistForTest("a")); err != nil {
		t.Fatalf("A Save: %v", err)
	}
	if _, ok, err := b.Get("a"); err != nil || !ok {
		t.Fatalf("B Get after A Save = ok %v, err %v", ok, err)
	}
	if err := b.Save(playlistForTest("b")); err != nil {
		t.Fatalf("B Save: %v", err)
	}
	if playlists, err := a.List(); err != nil || len(playlists) != 2 {
		t.Fatalf("A List = %v, %v; want both playlists", playlists, err)
	}
	if err := b.Delete("a"); err != nil {
		t.Fatalf("B Delete: %v", err)
	}
	if _, ok, err := a.Get("a"); err != nil || ok {
		t.Fatalf("A Get after B Delete = ok %v, err %v", ok, err)
	}
}

func TestFileStoreConcurrentInstancesKeepEveryChange(t *testing.T) {
	for range 10 {
		path := filepath.Join(t.TempDir(), "playlists.json")
		a, b := NewFileStore(path), NewFileStore(path)
		start := make(chan struct{})
		errs := make(chan error, 2)
		go func() {
			<-start
			errs <- a.Save(playlistForTest("a"))
		}()
		go func() {
			<-start
			errs <- b.Save(playlistForTest("b"))
		}()
		close(start)
		for range 2 {
			if err := <-errs; err != nil {
				t.Fatalf("concurrent Save: %v", err)
			}
		}
		playlists, err := NewFileStore(path).List()
		if err != nil || len(playlists) != 2 {
			t.Fatalf("List after concurrent Saves = %v, %v; want both", playlists, err)
		}
	}
}

func TestFileStorePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix permissions")
	}
	path := filepath.Join(t.TempDir(), "go2tv", "playlists.json")
	if err := NewFileStore(path).Save(playlistForTest("one")); err != nil {
		t.Fatalf("Save: %v", err)
	}
	tt := []struct {
		name string
		path string
		want os.FileMode
	}{
		{name: "directory", path: filepath.Dir(path), want: 0o700},
		{name: "store", path: path, want: 0o600},
		{name: "lock", path: path + ".lock", want: 0o600},
	}
	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			info, err := os.Stat(tc.path)
			if err != nil {
				t.Fatalf("Stat: %v", err)
			}
			if got := info.Mode().Perm(); got != tc.want {
				t.Fatalf("mode = %o, want %o", got, tc.want)
			}
		})
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("directory has %d entries, want store and lock only", len(entries))
	}
}
