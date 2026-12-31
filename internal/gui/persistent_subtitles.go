//go:build !(android || ios)

package gui

// trackIndex finds the saved track by its displayed name, then falls back to
// its subtitle-relative position for files with different or missing labels.
func (c embeddedTrackChoice) trackIndex(options []string) int {
	if !c.valid {
		return -1
	}
	for index, option := range options {
		if option == c.name {
			return index
		}
	}
	if c.index >= 0 && c.index < len(options) {
		return c.index
	}
	return -1
}

// persistentEmbeddedTrackIndex resolves the playlist preference against a
// freshly probed track list. The boolean reports whether persistence is on.
func (s *FyneScreen) persistentEmbeddedTrackIndex(options []string) (int, bool) {
	if !s.persistEmbeddedSubtitle || !s.persistedEmbeddedTrack.valid {
		return -1, false
	}
	return s.persistedEmbeddedTrack.trackIndex(options), true
}

// rememberPersistentEmbeddedTrack saves the user's explicit embedded choice.
// It is called from the selection callback, never while a new file is probing,
// so a stale dropdown cannot overwrite the playlist preference.
func (s *FyneScreen) rememberPersistentEmbeddedTrack() {
	if !s.persistEmbeddedSubtitle || s.SelectInternalSubs == nil {
		return
	}
	index := s.SelectInternalSubs.SelectedIndex()
	if index < 0 {
		return
	}
	s.persistedEmbeddedTrack = embeddedTrackChoice{
		name:  s.SelectInternalSubs.Selected,
		index: index,
		valid: true,
	}
}

// restorePersistentEmbeddedTrack applies the saved choice after the new
// file's asynchronous track probe. A missing track simply leaves captions off;
// the saved choice remains available for later playlist files.
func (s *FyneScreen) restorePersistentEmbeddedTrack() {
	if !s.persistEmbeddedSubtitle || !s.persistedEmbeddedTrack.valid || s.SelectInternalSubs == nil {
		return
	}
	if s.ExternalMediaURL != nil && s.ExternalMediaURL.Checked {
		return
	}

	s.subsfile = ""
	s.embeddedSubtitle = nil
	s.subtitlesOff = false
	if s.CustomSubsCheck != nil {
		s.CustomSubsCheck.SetChecked(true)
	}
	index, _ := s.persistentEmbeddedTrackIndex(s.SelectInternalSubs.Options)
	if index < 0 {
		s.SelectInternalSubs.ClearSelected()
		return
	}

	// SetSelectedIndex invokes OnChanged. Do not let that programmatic restore
	// replace the saved name/index with a fallback from this particular file.
	s.restoringEmbeddedSubtitle = true
	s.SelectInternalSubs.SetSelectedIndex(index)
	s.restoringEmbeddedSubtitle = false
}
