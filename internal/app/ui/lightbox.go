package ui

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
		Loading:     msgs.Loading(),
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

// lightboxItem builds the viewer item for one media attachment, reporting
// false when it has no playable address.
func (a *App) lightboxItem(msgs locales.Messages, att network.Attachment) (iui.LightboxItem, bool) {
	url := network.AttachmentURL(a.session.Server, att)
	if url == "" {
		return iui.LightboxItem{}, false
	}
	if !att.IsVideo() {
		// The viewer shows pictures at their original quality: the drive
		// file's original bytes instead of the compressed preview the cards
		// load.
		if original := attachmentOriginalURL(a.session.Server, att); original != "" {
			url = original
		}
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
		item.Thumbnail = attachmentThumbnailURL(a.session.Server, att)
		item.Video = func() (*ui.VideoPlayer, error) { return a.openVideo(u) }
	}
	return item, true
}

// openLightbox opens the viewer on media[index], with the rest of the post's
// pictures and videos a swipe or arrow away. Pictures zoom and pan; videos
// play with transport controls. Optional hero tags, one per item, fly each
// preview from its thumbnail into place.
func (a *App) openLightbox(media []network.Attachment, index int, heroTags ...any) {
	if len(media) == 0 || a.shell.lightbox == nil {
		return
	}
	c := ui.Current()
	msgs := locales.In(c.Locale())
	items := make([]iui.LightboxItem, 0, len(media))
	for i, att := range media {
		item, ok := a.lightboxItem(msgs, att)
		if !ok {
			continue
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
	a.shell.lightboxJump = nil
	a.shell.lightbox.Set(&iui.LightboxState{Items: items, Index: index})
}

// chatMediaSlot locates one media attachment in the room's loaded messages:
// the entry's index in the room snapshot and the attachment's media ordinal
// among that message's lightbox media.
type chatMediaSlot struct {
	entry int
	media int
}

// chatLightboxJump remembers which chat message owns each media slot the
// Lightbox is showing, so closing it scrolls the room timeline to the message
// that was last viewed. Items are built on demand from the room snapshot.
type chatLightboxJump struct {
	st           *chatStore
	msgs         locales.Messages
	roomID       string
	originMsgID  string
	currentMsgID string
	entries      []chatEntry
	slots        []chatMediaSlot
	originHeroes []any
}

func (j *chatLightboxJump) owner(index int) string {
	if j == nil || index < 0 || index >= len(j.slots) {
		return ""
	}
	slot := j.slots[index]
	if slot.entry < 0 || slot.entry >= len(j.entries) {
		return ""
	}
	return j.entries[slot.entry].msg.ID
}

// openChatLightbox opens the viewer on media[index] of msgID, with every
// picture and video in the room's loaded timeline a swipe or arrow away. Only
// a compact slot index is built here; items are made on demand as the
// Lightbox shows or preloads them.
func (a *App) openChatLightbox(st *chatStore, roomID, msgID string, media []network.Attachment, index int, heroTags ...any) {
	if len(media) == 0 || st == nil || a.shell.lightbox == nil {
		return
	}
	entries := st.messagesByRoom.Peek()[roomID]
	var (
		slots []chatMediaSlot
		start = -1
	)
	for ei, e := range entries {
		if e.state != chatStateSent || e.msg.ID == "" || e.msg.IsDeleted() {
			continue
		}
		count := 0
		for _, att := range e.msg.Attachments {
			if att.IsLightboxMedia() && network.AttachmentURL(a.session.Server, att) != "" {
				count++
			}
		}
		if count == 0 {
			continue
		}
		if e.msg.ID == msgID && index >= 0 && index < count {
			start = len(slots) + index
		}
		for mi := range count {
			slots = append(slots, chatMediaSlot{entry: ei, media: mi})
		}
	}
	if start < 0 {
		a.openLightbox(media, index, heroTags...)
		return
	}
	j := &chatLightboxJump{
		st:           st,
		msgs:         locales.In(ui.Current().Locale()),
		roomID:       roomID,
		originMsgID:  msgID,
		currentMsgID: msgID,
		entries:      entries,
		slots:        slots,
		originHeroes: heroTags,
	}
	a.shell.lightboxJump = j
	a.shell.lightbox.Set(&iui.LightboxState{
		Index: start,
		Count: len(slots),
		Load:  func(i int) iui.LightboxItem { return a.chatLightboxItem(j, i) },
	})
}

// chatLightboxItem builds one viewer item from the room snapshot, so opening
// or paging the viewer never builds the whole room's media list at once.
func (a *App) chatLightboxItem(j *chatLightboxJump, index int) iui.LightboxItem {
	if j == nil || index < 0 || index >= len(j.slots) {
		return iui.LightboxItem{}
	}
	slot := j.slots[index]
	if slot.entry < 0 || slot.entry >= len(j.entries) {
		return iui.LightboxItem{}
	}
	e := j.entries[slot.entry]
	media := a.splitAttachments(e.msg.Attachments).media
	if slot.media < 0 || slot.media >= len(media) {
		return iui.LightboxItem{}
	}
	item, ok := a.lightboxItem(j.msgs, media[slot.media])
	if !ok {
		return iui.LightboxItem{}
	}
	if e.msg.ID == j.originMsgID && slot.media < len(j.originHeroes) {
		item.Hero = j.originHeroes[slot.media]
	}
	return item
}

// lightboxNavigate follows the Lightbox to item index, remembering the chat
// message that owns its media.
func (a *App) lightboxNavigate(index int) {
	j := a.shell.lightboxJump
	if id := j.owner(index); id != "" {
		j.currentMsgID = id
	}
}

// finishLightboxJump reveals the message whose media the Lightbox closed on,
// unless it is the message the viewer was opened from.
func (a *App) finishLightboxJump() {
	j := a.shell.lightboxJump
	a.shell.lightboxJump = nil
	if j == nil || j.currentMsgID == "" || j.currentMsgID == j.originMsgID {
		return
	}
	j.st.revealMessage(j.roomID, j.currentMsgID)
}

// lightboxView mounts the app's lightbox overlay above the frame.
func (a *App) lightboxView(c *ui.Context) {
	ui.Watch(func() *iui.LightboxState { return a.shell.lightbox.Get() }, func(cur, prev *iui.LightboxState) {
		if cur == nil && prev != nil {
			a.finishLightboxJump()
		}
	})
	iui.Lightbox(a.shell.lightbox, iui.LightboxOptions{
		Labels:     lightboxLabels(c.Locale()),
		TopInset:   iui.TitleBarHeight,
		OnNavigate: a.lightboxNavigate,
	})
}
