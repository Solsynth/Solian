package app

import (
	"bytes"
	"context"
	"math"
	"strings"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/audio"
	_ "src.solsynth.dev/islandui/iuf/audio/aac"
	_ "src.solsynth.dev/islandui/iuf/audio/flac"
	_ "src.solsynth.dev/islandui/iuf/audio/mp3"
	_ "src.solsynth.dev/islandui/iuf/audio/vorbis"
	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// audioFileLimit is the largest audio attachment the inline player decodes
// into memory.
const audioFileLimit = 64 << 20

// audioControl is the subset of audio.Player the inline preview drives, so
// tests can supply a silent stub through audioStore.open.
type audioControl interface {
	Play()
	Pause()
	Seek(time.Duration)
	Playing() bool
	Position() time.Duration
	Duration() time.Duration
	Err() error
	Close()
}

var _ audioControl = (*audio.Player)(nil)

// audioState is where one attachment's audio playback stands.
type audioState uint8

const (
	audioIdle audioState = iota
	audioLoading
	audioPlaying
	audioPaused
	audioFailed
)

// audioSnapshot is the single audio player's state. Cards read it to show
// which attachment plays, its time and any failure.
type audioSnapshot struct {
	URL      string
	State    audioState
	Position time.Duration
	Duration time.Duration
	Error    string
}

// audioStore owns SolianNext's one audio preview player. Playing another
// attachment stops the previous one, as Solian's shared media playback
// controller does for post and chat audio.
type audioStore struct {
	app      *App
	open     func(data []byte) (audioControl, error)
	snapshot *ui.Signal[audioSnapshot]
	player   audioControl
	gen      int
	c        *ui.Context
	pollStop func()
}

func newAudioStore(app *App) *audioStore {
	return &audioStore{
		app:      app,
		open:     func(data []byte) (audioControl, error) { return audio.OpenStream(bytes.NewReader(data)) },
		snapshot: ui.NewSignal(audioSnapshot{}),
	}
}

// attach gives the store the window context async opens post results to.
func (s *audioStore) attach(c *ui.Context) { s.c = c }

// close stops playback as the window closes.
func (s *audioStore) close() {
	s.gen++
	s.stopPoll()
	if s.player != nil {
		s.player.Close()
		s.player = nil
	}
}

// stopPlayback halts the current attachment and resets the shared state.
func (s *audioStore) stopPlayback() {
	s.stopPoll()
	s.gen++
	if s.player != nil {
		s.player.Close()
		s.player = nil
	}
	if s.snapshot.Peek() != (audioSnapshot{}) {
		s.snapshot.Set(audioSnapshot{})
	}
}

func (s *audioStore) stopPoll() {
	if s.pollStop != nil {
		s.pollStop()
		s.pollStop = nil
	}
}

// startPoll updates the position while the player plays. It runs on the UI
// thread through the window's timer, and stops once the sound ends or
// pauses.
func (s *audioStore) startPoll() {
	s.stopPoll()
	c := s.c
	if c == nil {
		return
	}
	var tick func()
	tick = func() {
		s.pollStop = nil
		p := s.player
		if p == nil {
			return
		}
		snap := s.snapshot.Peek()
		if snap.URL == "" || snap.State == audioFailed || snap.State == audioIdle {
			return
		}
		if err := p.Err(); err != nil {
			snap.State = audioFailed
			snap.Error = err.Error()
			s.snapshot.Set(snap)
			return
		}
		playing := p.Playing()
		pos, dur := p.Position(), p.Duration()
		if playing {
			snap.State = audioPlaying
		} else if snap.State == audioPlaying {
			snap.State = audioPaused
		}
		snap.Position = pos
		if dur > 0 {
			snap.Duration = dur
		}
		if snap.State == audioPaused && snap.Duration > 0 && pos >= snap.Duration-100*time.Millisecond {
			snap.Position = snap.Duration
		}
		s.snapshot.Set(snap)
		if playing {
			s.pollStop = c.After(200*time.Millisecond, tick)
		}
	}
	s.pollStop = c.After(200*time.Millisecond, tick)
}

// toggle starts, pauses or resumes the audio at url.
func (s *audioStore) toggle(url string) {
	if url == "" {
		return
	}
	snap := s.snapshot.Peek()
	if snap.URL == url && s.player != nil {
		if s.player.Playing() {
			s.player.Pause()
			snap.State = audioPaused
			snap.Position = s.player.Position()
			s.snapshot.Set(snap)
			s.stopPoll()
			return
		}
		if snap.Duration > 0 && snap.Position >= snap.Duration {
			snap.Position = 0
		}
		s.player.Play()
		snap.State = audioPlaying
		s.snapshot.Set(snap)
		s.startPoll()
		return
	}
	s.stopPlayback()
	s.gen++
	gen := s.gen
	s.snapshot.Set(audioSnapshot{URL: url, State: audioLoading})
	c := s.c
	go func() {
		data, err := s.app.fetchAttachment(context.Background(), url, audioFileLimit)
		var p audioControl
		if err == nil {
			p, err = s.open(data)
		}
		if c == nil {
			if p != nil {
				p.Close()
			}
			return
		}
		c.Post(func() {
			if gen != s.gen {
				if p != nil {
					p.Close()
				}
				return
			}
			if err != nil {
				s.snapshot.Set(audioSnapshot{URL: url, State: audioFailed, Error: err.Error()})
				return
			}
			s.player = p
			s.snapshot.Set(audioSnapshot{URL: url, State: audioPlaying, Duration: p.Duration()})
			p.Play()
			s.startPoll()
		})
	}()
}

// seek moves the current audio to t.
func (s *audioStore) seek(t time.Duration) {
	if s.player == nil {
		return
	}
	if t < 0 {
		t = 0
	}
	s.player.Seek(t)
	snap := s.snapshot.Peek()
	if snap.URL != "" {
		snap.Position = t
		s.snapshot.Set(snap)
	}
}

// audioAttachmentCard renders an audio attachment as Solian's inline player
// card: the kind and size, the transport button, a seek bar and the time.
func (a *App) audioAttachmentCard(att network.Attachment, compact bool) ui.Element {
	c := ui.Current()
	locale := c.Locale()
	msgs := locales.In(locale)
	url := network.AttachmentURL(a.session.server, att)
	if url == "" {
		return a.attachmentFileCard(att, compact)
	}
	name := attachmentDisplayName(locale, att)
	meta := attachmentExtension(att)
	if att.Size > 0 {
		meta += " · " + formatFileSize(att.Size)
	}
	st := a.audio
	snapFor := func() audioSnapshot {
		snap := st.snapshot.Get()
		if snap.URL != url {
			return audioSnapshot{}
		}
		return snap
	}
	active := func() bool {
		snap := st.snapshot.Get()
		return snap.URL == url
	}
	playing := func() bool {
		snap := st.snapshot.Get()
		return snap.URL == url && snap.State == audioPlaying
	}
	status := func() string {
		snap := snapFor()
		switch snap.State {
		case audioLoading:
			return msgs.Loading()
		case audioPlaying, audioPaused:
			return compactDuration(snap.Position) + " / " + compactDuration(snap.Duration)
		case audioFailed:
			return msgs.AudioFailed()
		default:
			return msgs.AudioReady()
		}
	}

	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Gap(6), s.Padding(10, 12, 8, 12),
		s.Radius(iui.RadiusCard), s.Background(iui.Base200Soft),

		s.When(active, s.Background(iui.PrimarySoft.Alpha(0.35))),
		iui.CardMotion,
	))
	card.Children(func() {
		top := ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
		)).PassThrough(true)
		top.Children(func() {
			iconBox := ui.Box().Style(s.Of(
				s.Width(38), s.Height(38), s.Radius(10), s.NoShrink(true),
				s.Align(s.Center), s.Justify(s.Center), s.Background(iui.Base300),
				s.When(active, s.Background(iui.PrimarySoft)),
			))
			iconBox.Children(func() {
				ui.Dynamic(func() {
					icon := iui.GlyphIcon(icons.MaterialMusicNote)
					ink := iui.Dim
					if playing() {
						icon = iui.GlyphIcon(icons.MaterialGraphicEq)
						ink = iui.Primary
					} else if active() {
						ink = iui.Primary
					}
					icon.Element(20).Style(s.TextColor(ink))
				})
			})
			col := ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).PassThrough(true)
			col.Children(func() {
				ui.Text(name).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				ui.Text(func() string {
					line := meta
					if st := status(); st != "" {
						if strings.TrimSpace(line) != "" {
							line += " · "
						}
						line += st
					}
					return line
				}).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11.5),
					s.TextColor(func() s.Color {
						snap := snapFor()
						if snap.State == audioFailed {
							return iui.Error
						}
						if snap.URL == url && snap.State != audioIdle {
							return iui.Primary
						}
						return iui.Dim
					}),
					s.SingleLine(true),
				))
			})
		})
		row := ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(6),
		)).PassThrough(true)
		row.Children(func() {
			playLabel := func() string {
				if playing() {
					return msgs.AudioPause(name)
				}
				return msgs.AudioPlay(name)
			}
			playBtn := ui.ButtonBase().Label(playLabel).Tooltip(playLabel).Style(s.Of(
				s.Width(34), s.Height(34), s.NoShrink(true), s.Radius(17),
				s.Align(s.Center), s.Justify(s.Center),
				s.Background(func() s.Color {
					if playing() {
						return iui.Primary
					}
					return iui.Base300
				}),
				s.TextColor(func() s.Color {
					if playing() {
						return iui.PrimaryContent
					}
					return iui.BaseContent
				}),
				s.Hover(s.Background(iui.Primary)),
				iui.CardMotion,
			))
			playBtn.OnClick(func() { st.toggle(url) })
			playBtn.Children(func() {
				ui.Dynamic(func() {
					snap := snapFor()
					if snap.URL == url && snap.State == audioLoading {
						box := ui.Box().Style(s.Of(s.Width(20), s.Height(20)))
						box.Children(func() {
							iui.OutlineSpinner(iui.OutlineSpinnerOptions{
								Radius: 17, Stroke: 2, Label: msgs.Loading(),
							})
						})
						return
					}
					icon := iui.FilledGlyphIcon(icons.MaterialPlayArrow)
					ink := iui.BaseContent
					if snap.URL == url && snap.State == audioPlaying {
						icon = iui.FilledGlyphIcon(icons.MaterialPause)
						ink = iui.PrimaryContent
					} else if snap.URL == url {
						ink = iui.Dim
					}
					icon.Element(20).Style(s.TextColor(ink))
				})
			})
			seek := ui.NewSignal(0.0)
			ui.Watch(func() float64 {
				snap := snapFor()
				if snap.URL != url {
					return 0
				}
				return snap.Position.Seconds()
			}, func(v, _ float64) {
				seek.Set(v)
			})
			ui.Watch(func() float64 { return seek.Get() }, func(v, _ float64) {
				snap := st.snapshot.Peek()
				if snap.URL != url || snap.Duration <= 0 {
					return
				}
				if math.Abs(v-snap.Position.Seconds()) > 0.4 {
					st.seek(time.Duration(v * float64(time.Second)))
				}
			})
			ui.Dynamic(func() {
				snap := snapFor()
				maxDur := snap.Duration.Seconds()
				if maxDur <= 0 {
					maxDur = 1
				}
				iui.Slider(seek, 0, maxDur, iui.SliderOptions{Label: msgs.Seek()}).
					Style(s.Of(s.Grow(1), s.MinWidth(80)))
			})
		})
	})
	return card
}
