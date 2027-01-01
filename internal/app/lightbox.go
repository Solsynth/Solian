package app

import (
	"strings"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/ui"
)

// lightboxLabels localizes the media viewer's controls.
func lightboxLabels(locale string) iui.LightboxLabels {
	msgs := locales.In(locale)
	return iui.LightboxLabels{
		Close:       msgs.Close(),
		Previous:    msgs.PreviousImage(),
		Next:        msgs.NextImage(),
		ZoomIn:      msgs.ZoomIn(),
		ZoomOut:     msgs.ZoomOut(),
		RotateLeft:  msgs.RotateLeft(),
		RotateRight: msgs.RotateRight(),
		Reset:       msgs.ResetView(),
		Image:       msgs.KindImage(),
		Video:       msgs.KindVideo(),
		Play:        msgs.Play(),
		Pause:       msgs.Pause(),
		Mute:        msgs.Mute(),
		Unmute:      msgs.Unmute(),
		Seek:        msgs.Seek(),
		VideoFailed: msgs.VideoPlaybackFailed(),
	}
}

// mediaHeroTag is a shared-element tag for a rendered picture preview. Each
// preview gets its own pointer, so even the same post shown twice (feed and
// detail) flies from the thumbnail that was clicked. It carries a byte
// because pointers to distinct zero-size allocations may compare equal,
// which made every post's attachment share one hero tag.
type mediaHeroTag struct{ _ byte }

// composeHeroTag ties a composer's attachment preview to the Lightbox
// picture opened from it.
type composeHeroTag struct{ att *composerAttachment }

// openLightbox opens the viewer on media[index], with the rest of the post's
// pictures and videos a swipe or arrow away. Pictures zoom and pan; videos
// play with transport controls. Optional hero tags, one per item, fly each
// preview from its thumbnail into place.
func (a *App) openLightbox(media []network.Attachment, index int, heroTags ...any) {
	if len(media) == 0 || a.shell.lightbox == nil {
		return
	}
	c := ui.Current()
	locale := c.Locale()
	msgs := locales.In(locale)
	items := make([]iui.LightboxItem, 0, len(media))
	for i, att := range media {
		url := network.AttachmentURL(a.session.server, att)
		if url == "" {
			continue
		}
		kind := msgs.KindImage()
		if att.IsVideo() {
			kind = msgs.KindVideo()
		}
		parts := []string{kind}
		if att.Size > 0 {
			parts = append(parts, formatFileSize(att.Size))
		}
		item := iui.LightboxItem{
			URL:      url,
			Title:    strings.TrimSpace(att.Name),
			Blurhash: att.BlurHash(),
			Width:    att.Width,
			Height:   att.Height,
			Meta:     strings.Join(parts, " · "),
		}
		if att.IsVideo() {
			u := url
			item.Thumbnail = attachmentThumbnailURL(a.session.server, att)
			item.Video = func() (*ui.VideoPlayer, error) { return a.openVideo(u) }
		}
		if i < len(heroTags) {
			item.Hero = heroTags[i]
		}
		items = append(items, item)
	}
	if len(items) == 0 {
		return
	}
	if index < 0 || index >= len(items) {
		index = 0
	}
	a.shell.lightbox.Set(&iui.LightboxState{Items: items, Index: index})
}

// lightboxView mounts the app's lightbox overlay above the frame.
func (a *App) lightboxView(c *ui.Context) {
	iui.Lightbox(a.shell.lightbox, iui.LightboxOptions{
		Labels:   lightboxLabels(c.Locale()),
		TopInset: iui.TitleBarHeight,
	})
}
