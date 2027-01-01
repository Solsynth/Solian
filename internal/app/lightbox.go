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
	}
}

// openLightbox opens the viewer on images[index], with the rest of the
// post's pictures a swipe or arrow away.
func (a *App) openLightbox(images []network.Attachment, index int) {
	if len(images) == 0 || a.shell.lightbox == nil {
		return
	}
	c := ui.Current()
	locale := c.Locale()
	msgs := locales.In(locale)
	items := make([]iui.LightboxItem, 0, len(images))
	for _, att := range images {
		url := network.AttachmentURL(a.session.server, att)
		if url == "" {
			continue
		}
		parts := []string{msgs.KindImage()}
		if att.Size > 0 {
			parts = append(parts, formatFileSize(att.Size))
		}
		items = append(items, iui.LightboxItem{
			URL:      url,
			Title:    strings.TrimSpace(att.Name),
			Blurhash: att.BlurHash(),
			Width:    att.Width,
			Height:   att.Height,
			Meta:     strings.Join(parts, " · "),
		})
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
