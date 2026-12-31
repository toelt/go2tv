// Package playliststore defines saved playlists and their storage contract.
package playliststore

import (
	"errors"
	"slices"
)

const (
	// CurrentVersion is the version of the persisted playlist document.
	CurrentVersion = 1
)

var (
	// ErrInvalid reports a playlist or item that fails validation.
	ErrInvalid = errors.New("invalid playlist")
	// ErrNotFound reports a playlist ID that does not exist.
	ErrNotFound = errors.New("playlist not found")
	// ErrCorrupt reports a playlist document that cannot be decoded or validated.
	ErrCorrupt = errors.New("playlist store is corrupt")
)

// Item is one local media file in a playlist. Paths are ordered and may refer
// to files that are not currently present on disk.
type Item struct {
	Path string `json:"path"`
}

// Playlist is a named, ordered collection of local media files.
type Playlist struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Items []Item `json:"items"`
}

// Clone returns a playlist whose Items slice does not share storage with p.
func (p Playlist) Clone() Playlist {
	p.Items = slices.Clone(p.Items)
	return p
}

// Document is the versioned JSON representation of a playlist library.
type Document struct {
	Version   int        `json:"version"`
	Playlists []Playlist `json:"playlists"`
}

// Clone returns a document whose playlist and item slices do not share storage
// with d.
func (d Document) Clone() Document {
	d.Playlists = slices.Clone(d.Playlists)
	for i := range d.Playlists {
		d.Playlists[i] = d.Playlists[i].Clone()
	}
	return d
}
