package playliststore

import "testing"

func TestDocumentClone(t *testing.T) {
	tt := []struct {
		name      string
		playlists []Playlist
	}{
		{name: "empty"},
		{
			name: "populated",
			playlists: []Playlist{
				{ID: "one", Name: "First", Items: []Item{{Path: "one.mp4"}, {Path: "two.mp4"}}},
				{ID: "two", Name: "Second", Items: []Item{{Path: "three.mp4"}}},
			},
		},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			original := Document{Version: CurrentVersion, Playlists: tc.playlists}
			cloned := original.Clone()

			if len(cloned.Playlists) != len(original.Playlists) {
				t.Fatalf("cloned playlist count = %d, want %d", len(cloned.Playlists), len(original.Playlists))
			}
			if len(cloned.Playlists) == 0 {
				return
			}

			wantName := original.Playlists[0].Name
			wantPath := original.Playlists[0].Items[0].Path
			cloned.Playlists[0].Name = "changed"
			cloned.Playlists[0].Items[0].Path = "changed.mp4"
			if original.Playlists[0].Name != wantName {
				t.Fatalf("clone changed original playlist name to %q", original.Playlists[0].Name)
			}
			if original.Playlists[0].Items[0].Path != wantPath {
				t.Fatalf("clone changed original item path to %q", original.Playlists[0].Items[0].Path)
			}
		})
	}
}
