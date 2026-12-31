package playliststore

// Store defines persistence operations for saved playlists. Implementations
// must return cloned playlists and must not retain caller-owned item slices.
type Store interface {
	// List returns all playlists in storage order.
	List() ([]Playlist, error)
	// Get returns the playlist with id. The boolean is false when no such
	// playlist exists.
	Get(id string) (Playlist, bool, error)
	// Save inserts a playlist or replaces the playlist with the same ID. IDs
	// must be nonempty and remain stable when a playlist is renamed or edited.
	Save(playlist Playlist) error
	// Delete removes the playlist with id. Unknown IDs are not an error.
	Delete(id string) error
}
