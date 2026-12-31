//go:build !(android || ios)

package gui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/alexballas/refyne/v2/lang"
	"github.com/alexballas/refyne/v2/widget"
)

func createPersistentSubtitleMedia(t *testing.T, ffmpeg, dir, name string, titles, captions []string) string {
	t.Helper()
	if len(titles) != 2 || len(captions) != 2 {
		t.Fatalf("test media needs two tracks")
	}
	args := []string{"-nostdin", "-loglevel", "error", "-f", "lavfi", "-i", "color=size=320x180:duration=1"}
	for i, caption := range captions {
		path := filepath.Join(dir, fmt.Sprintf("%s-%d.srt", name, i))
		if err := os.WriteFile(path, []byte("1\n00:00:00,000 --> 00:00:01,000\n"+caption+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		args = append(args, "-i", path)
	}
	media := filepath.Join(dir, name)
	args = append(args,
		"-map", "0:v", "-map", "1:s", "-map", "2:s",
		"-c:v", "mpeg4", "-c:s", "srt",
		"-metadata:s:s:0", "title="+titles[0],
		"-metadata:s:s:1", "title="+titles[1],
		media,
	)
	if output, err := exec.Command(ffmpeg, args...).CombinedOutput(); err != nil {
		t.Fatalf("create persistent subtitle media: %v: %s", err, output)
	}
	return media
}

func TestPersistentEmbeddedTrackAcrossPlaylist(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg unavailable")
	}
	tt := []struct {
		name         string
		nextTitles   []string
		nextCaptions []string
		wantSelected string
		wantCaption  string
		wantEmbedded int
	}{
		{
			name:         "same track names",
			nextTitles:   []string{"First", "Second"},
			nextCaptions: []string{"next first", "next second"},
			wantSelected: "Second",
			wantCaption:  "next second",
			wantEmbedded: 2,
		},
		{
			name:         "name matching survives reordered tracks",
			nextTitles:   []string{"Second", "First"},
			nextCaptions: []string{"next second", "next first"},
			wantSelected: "Second",
			wantCaption:  "next second",
			wantEmbedded: 1,
		},
		{
			name:         "numbered tracks use position fallback",
			nextTitles:   []string{"", ""},
			nextCaptions: []string{"next first", "next second"},
			wantSelected: "2",
			wantCaption:  "next second",
			wantEmbedded: 2,
		},
	}
	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			first := createPersistentSubtitleMedia(t, ffmpeg, dir, "first.mkv",
				[]string{"First", "Second"}, []string{"first first", "first second"})
			next := createPersistentSubtitleMedia(t, ffmpeg, dir, "next.mkv", tc.nextTitles, tc.nextCaptions)
			screen, card := newMediaCardTestScreen(t)
			screen.ffmpegPath = ffmpeg
			t.Cleanup(func() {
				for _, path := range screen.tempFiles {
					_ = os.Remove(path)
				}
			})
			if err := selectTestMedia(screen, first); err != nil {
				t.Fatal(err)
			}
			card.subtitles.SetSelected(lang.L(subtitleEmbedded))
			screen.SelectInternalSubs.SetSelected("Second")
			card.persistEmbedded.SetChecked(true)
			if !screen.persistEmbeddedSubtitle || screen.persistedEmbeddedTrack.name != "Second" {
				t.Fatalf("persistence was not saved: %+v", screen.persistedEmbeddedTrack)
			}

			if err := selectTestMedia(screen, next); err != nil {
				t.Fatal(err)
			}
			if got := screen.SelectInternalSubs.Selected; got != tc.wantSelected {
				t.Fatalf("selected track = %q, want %q (options %v)", got, tc.wantSelected, screen.SelectInternalSubs.Options)
			}
			_, embedded, err := prepareAirPlaySubtitles(screen, next)
			if err != nil || embedded != tc.wantEmbedded {
				t.Fatalf("AirPlay embedded track = %d, error = %v; want %d", embedded, err, tc.wantEmbedded)
			}
			if err := prepareDesktopSubtitles(screen, next, false, false); err != nil {
				t.Fatal(err)
			}
			assertDLNACaptionResponse(t, screen.subsfile, tc.wantCaption)
		})
	}
}

func TestPersistentEmbeddedTrackGapless(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg unavailable")
	}
	for _, transcode := range []bool{false, true} {
		t.Run(fmt.Sprintf("transcode=%v", transcode), func(t *testing.T) {
			dir := t.TempDir()
			current := createPersistentSubtitleMedia(t, ffmpeg, dir, "current.mkv",
				[]string{"First", "Second"}, []string{"current first", "current second"})
			next := createPersistentSubtitleMedia(t, ffmpeg, dir, "next.mkv",
				[]string{"First", "Second"}, []string{"next first", "next second"})
			screen, _ := newQueueArtworkTestScreen(t, []string{current, next})
			screen.ffmpegPath = ffmpeg
			screen.Transcode = transcode
			screen.CustomSubsCheck = widget.NewCheck("", nil)
			screen.CustomSubsCheck.SetChecked(true)
			screen.persistEmbeddedSubtitle = true
			screen.persistedEmbeddedTrack = embeddedTrackChoice{name: "Second", index: 1, valid: true}
			t.Cleanup(func() {
				for _, path := range screen.tempFiles {
					_ = os.Remove(path)
				}
			})

			queued, err := queueNext(screen, false)
			if err != nil {
				t.Fatal(err)
			}
			if transcode {
				if queued.FFmpegEmbeddedSubtitle == nil || queued.FFmpegEmbeddedSubtitle.Track != 1 || queued.FFmpegEmbeddedSubtitle.Path != next {
					t.Fatalf("queued embedded subtitle = %+v, want next track 1", queued.FFmpegEmbeddedSubtitle)
				}
				return
			}
			assertDLNACaptionResponse(t, queued.FFmpegSubsPath, "next second")
		})
	}
}

func TestPersistentEmbeddedTrackMissingAndDisabled(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg unavailable")
	}
	dir := t.TempDir()
	first := createPersistentSubtitleMedia(t, ffmpeg, dir, "first.mkv",
		[]string{"First", "Second"}, []string{"first first", "first second"})
	next := createPersistentSubtitleMedia(t, ffmpeg, dir, "next.mkv",
		[]string{"First", "Second"}, []string{"next first", "next second"})
	last := createPersistentSubtitleMedia(t, ffmpeg, dir, "last.mkv",
		[]string{"First", "Second"}, []string{"last first", "last second"})
	withoutSubs := filepath.Join(dir, "without-subs.mkv")
	if output, err := exec.Command(ffmpeg, "-nostdin", "-loglevel", "error", "-i", first,
		"-map", "0:v", "-c", "copy", withoutSubs).CombinedOutput(); err != nil {
		t.Fatalf("create media without subtitles: %v: %s", err, output)
	}

	screen, card := newMediaCardTestScreen(t)
	screen.ffmpegPath = ffmpeg
	t.Cleanup(func() {
		for _, path := range screen.tempFiles {
			_ = os.Remove(path)
		}
	})
	if err := selectTestMedia(screen, first); err != nil {
		t.Fatal(err)
	}
	card.subtitles.SetSelected(lang.L(subtitleEmbedded))
	screen.SelectInternalSubs.SetSelected("Second")
	card.persistEmbedded.SetChecked(true)

	if err := selectTestMedia(screen, withoutSubs); err != nil {
		t.Fatal(err)
	}
	if screen.SelectInternalSubs.Selected != "" || screen.subsfile != "" {
		t.Fatalf("missing track retained captions: selected=%q file=%q", screen.SelectInternalSubs.Selected, screen.subsfile)
	}
	if err := selectTestMedia(screen, next); err != nil {
		t.Fatal(err)
	}
	if got := screen.SelectInternalSubs.Selected; got != "Second" {
		t.Fatalf("saved choice was not retained after missing track: %q", got)
	}

	card.persistEmbedded.SetChecked(false)
	if err := selectTestMedia(screen, last); err != nil {
		t.Fatal(err)
	}
	if got := screen.SelectInternalSubs.Selected; got != "" {
		t.Fatalf("disabled persistence restored track %q", got)
	}
}
