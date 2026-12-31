package playliststore

import (
	"fmt"
	"strings"
)

const (
	// MaxPlaylists is the maximum number of playlists in one document.
	MaxPlaylists = 1000
	// MaxItemsPerPlaylist is the maximum number of entries in one playlist.
	MaxItemsPerPlaylist = 1000
)

func validatePlaylist(playlist Playlist) error {
	switch {
	case strings.TrimSpace(playlist.ID) == "":
		return fmt.Errorf("%w: playlist id is empty", ErrInvalid)
	case strings.TrimSpace(playlist.Name) == "":
		return fmt.Errorf("%w: playlist %q has an empty name", ErrInvalid, playlist.ID)
	case len(playlist.Items) > MaxItemsPerPlaylist:
		return fmt.Errorf("%w: playlist %q has %d items; maximum is %d", ErrInvalid, playlist.ID, len(playlist.Items), MaxItemsPerPlaylist)
	}

	seenPaths := make(map[string]struct{}, len(playlist.Items))
	for i, item := range playlist.Items {
		if strings.TrimSpace(item.Path) == "" {
			return fmt.Errorf("%w: playlist %q item %d has an empty path", ErrInvalid, playlist.ID, i)
		}
		if _, exists := seenPaths[item.Path]; exists {
			return fmt.Errorf("%w: playlist %q item %d duplicates a path", ErrInvalid, playlist.ID, i)
		}
		seenPaths[item.Path] = struct{}{}
	}
	return nil
}

func validatePlaylists(playlists []Playlist) error {
	if len(playlists) > MaxPlaylists {
		return fmt.Errorf("%w: too many playlists; maximum is %d", ErrInvalid, MaxPlaylists)
	}

	seenIDs := make(map[string]struct{}, len(playlists))
	for i, playlist := range playlists {
		if err := validatePlaylist(playlist); err != nil {
			return fmt.Errorf("playlist %d: %w", i, err)
		}
		if _, exists := seenIDs[playlist.ID]; exists {
			return fmt.Errorf("%w: duplicate playlist id at index %d", ErrInvalid, i)
		}
		seenIDs[playlist.ID] = struct{}{}
	}
	return nil
}
