package playliststore

import (
	"encoding/json"
	"fmt"
	"slices"
)

func decode(data []byte) (Document, error) {
	var doc Document
	if err := json.Unmarshal(data, &doc); err != nil {
		return Document{}, fmt.Errorf("decode: %w: %v", ErrCorrupt, err)
	}
	if doc.Version != CurrentVersion {
		return Document{}, fmt.Errorf("decode: %w: unsupported version %d", ErrCorrupt, doc.Version)
	}
	if err := validatePlaylists(doc.Playlists); err != nil {
		return Document{}, fmt.Errorf("decode: %w: %v", ErrCorrupt, err)
	}
	return normalizeDocument(doc), nil
}

func encode(playlists []Playlist) ([]byte, error) {
	playlists = slices.Clone(playlists)
	for i := range playlists {
		playlists[i] = playlists[i].Clone()
	}
	if playlists == nil {
		playlists = []Playlist{}
	}
	if err := validatePlaylists(playlists); err != nil {
		return nil, fmt.Errorf("encode: %w", err)
	}

	doc := normalizeDocument(Document{Version: CurrentVersion, Playlists: playlists})
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode: %w", err)
	}
	return append(data, '\n'), nil
}

func normalizeDocument(doc Document) Document {
	if doc.Playlists == nil {
		doc.Playlists = []Playlist{}
	}
	for i := range doc.Playlists {
		if doc.Playlists[i].Items == nil {
			doc.Playlists[i].Items = []Item{}
		}
	}
	return doc
}
