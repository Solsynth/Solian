package ui

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"solian/internal/iosnative"
	"solian/internal/network"

	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/richtext"
)

// SyncIOSConfig pushes the active server and session to the shared iOS app
// group and reloads widgets/App Intents. It is a no-op off iOS and never
// blocks the UI thread: the native call waits for the main thread to answer.
func (a *App) SyncIOSConfig() {
	if !iosnative.Supported() || a == nil || a.session == nil {
		return
	}
	cfg := iosnative.Config{
		Server:       a.session.Server,
		Token:        a.session.Token,
		RefreshToken: a.session.RefreshToken,
	}
	if a.prefs != nil {
		cfg.Language = a.prefs.Peek().Language
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = iosnative.SyncConfig(ctx, cfg)
	}()
	a.uploadIOSPushToken()
}

func (a *App) iosPushActive() bool {
	return runtime.GOOS == "ios"
}

// OpenPendingIOSDeepLink consumes a URL queued in the shared app group by an
// App Intent, the Share extension or the watch app and routes it.
func (a *App) OpenPendingIOSDeepLink() {
	if !iosnative.Supported() || a == nil {
		return
	}
	go func() {
		raw, err := iosnative.ConsumePendingDeepLink(context.Background())
		if err != nil || strings.TrimSpace(raw) == "" {
			return
		}
		a.postUI(func() { a.OpenDeepLink(raw) })
	}()
}

// OpenIOSNotificationPayload resolves the action URI stored for a local
// notification the user tapped and opens it.
func (a *App) OpenIOSNotificationPayload(id string) {
	if !iosnative.Supported() || a == nil || strings.TrimSpace(id) == "" {
		return
	}
	go func() {
		raw, err := iosnative.ConsumePendingNotificationPayload(context.Background(), id)
		if err != nil || strings.TrimSpace(raw) == "" {
			return
		}
		a.postUI(func() { a.OpenDeepLink(raw) })
	}()
}

// DonateChatConversation donates a chat room to iOS Siri/Share suggestions.
// It mirrors Solian's IosShareSuggestionsService.donateChatRoom payload.
func (a *App) DonateChatConversation(room network.ChatRoom, me *network.CurrentAccount) {
	if !iosnative.Supported() || a == nil || strings.TrimSpace(room.ID) == "" {
		return
	}
	server := a.session.Server
	d := iosnative.Donation{
		RoomID:      room.ID,
		DisplayName: chatRoomSuggestionDisplayName(room, me),
		IsDirect:    room.IsDirect(),
	}
	if room.Picture != nil {
		d.RoomPictureURL = chatFileURL(server, room.Picture)
	}
	d.AvatarFallbackText = chatRoomSuggestionAvatarText(room, me)
	if me != nil {
		d.SenderName = firstNonEmptyString(me.Nick, me.Name)
		if me.Profile != nil && me.Profile.Picture != nil {
			d.SenderPictureURL = chatFileURL(server, me.Profile.Picture)
		}
	}
	if room.IsDirect() {
		others := room.OtherMembers(currentAccountID(me))
		if len(others) > 0 {
			other := others[0]
			d.RecipientAccountID = other.AccountID
			d.RecipientNick = other.Nick
			d.RecipientAccountName = other.Username
			if other.Account != nil {
				if d.RecipientAccountID == "" {
					d.RecipientAccountID = other.Account.ID
				}
				if d.RecipientAccountName == "" {
					d.RecipientAccountName = other.Account.Name
				}
				if d.RecipientNick == "" {
					d.RecipientNick = other.Account.Nick
				}
				if other.Account.Profile != nil && other.Account.Profile.Picture != nil {
					d.RecipientPictureURL = chatFileURL(server, other.Account.Profile.Picture)
				}
			}
		}
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = iosnative.DonateChatConversation(ctx, d)
	}()
}

func currentAccountID(me *network.CurrentAccount) string {
	if me == nil {
		return ""
	}
	return me.ID
}

func firstNonEmptyString(values ...string) string {
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func chatRoomSuggestionDisplayName(room network.ChatRoom, me *network.CurrentAccount) string {
	if name := strings.TrimSpace(room.Name); name != "" {
		return name
	}
	if room.IsDirect() {
		if other := room.OtherMembers(currentAccountID(me)); len(other) > 0 {
			if name := strings.TrimSpace(other[0].DisplayName()); name != "" {
				return name
			}
			if name := strings.TrimSpace(other[0].Username); name != "" {
				return "@" + name
			}
		}
	}
	return "Chat " + room.ID
}

func chatRoomSuggestionAvatarText(room network.ChatRoom, me *network.CurrentAccount) string {
	name := chatRoomSuggestionDisplayName(room, me)
	runes := []rune(strings.TrimSpace(name))
	if len(runes) == 0 {
		return "?"
	}
	if runes[0] < 128 {
		n := min(2, len(runes))
		return strings.ToUpper(string(runes[:n]))
	}
	return strings.ToUpper(string(runes[0]))
}

// OpenPendingIOSShare consumes content shared through the Share extension and
// opens it in the Moments composer.
func (a *App) OpenPendingIOSShare() {
	if !iosnative.Supported() || a == nil {
		return
	}
	go func() {
		share, err := iosnative.ConsumePendingShare(context.Background())
		if err != nil {
			return
		}
		if strings.TrimSpace(share.Text) == "" && len(share.URLs) == 0 && len(share.Files) == 0 {
			return
		}
		a.postUI(func() { a.openSharedInCompose(share) })
	}()
}

func (a *App) openSharedInCompose(share iosnative.PendingShare) {
	c := ui.Current()
	if c == nil {
		return
	}
	a.openMomentComposeWithTarget(nil)
	st := a.compose.momentState
	if st == nil {
		return
	}
	lines := make([]string, 0, 1+len(share.URLs))
	if text := strings.TrimSpace(share.Text); text != "" {
		lines = append(lines, text)
	}
	for _, raw := range share.URLs {
		if link := strings.TrimSpace(raw); link != "" {
			lines = append(lines, link)
		}
	}
	if text := strings.Join(lines, "\n"); text != "" {
		st.doc = richtext.NewDocument(richtext.ParseMarkdown(text))
	}
	var items []pendingAttachment
	for _, f := range share.Files {
		path := strings.TrimSpace(f.Path)
		if path == "" {
			continue
		}
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			continue
		}
		name := strings.TrimSpace(f.Name)
		if name == "" {
			name = filepath.Base(path)
		}
		mimeType := strings.TrimSpace(f.Mime)
		if mimeType == "" {
			mimeType = guessMimeType(name)
		}
		items = append(items, pendingAttachment{
			Name:     name,
			MimeType: mimeType,
			Path:     path,
			Size:     info.Size(),
		})
	}
	if len(items) > 0 {
		a.addAttachments(c, st.attachments, items, "post")
	}
}
