package ui

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"solian/internal/iosnative"
	"solian/internal/network"

	"src.solsynth.dev/islandui/iuf/plugins/sharetarget"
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

// DonateChatConversation donates a chat room to iOS Siri/Share suggestions
// through plugins/sharetarget.
func (a *App) DonateChatConversation(room network.ChatRoom, me *network.CurrentAccount) {
	if !sharetarget.Supported() || a == nil || strings.TrimSpace(room.ID) == "" {
		return
	}
	server := a.session.Server
	displayName := chatRoomSuggestionDisplayName(room, me)
	var pictureURL string
	if room.Picture != nil {
		pictureURL = chatFileURL(server, room.Picture)
	}
	s := sharetarget.Suggestion{
		ConversationID: room.ID,
		DisplayName:    displayName,
		IsGroup:        !room.IsDirect(),
	}
	if room.IsDirect() {
		others := room.OtherMembers(currentAccountID(me))
		if len(others) > 0 {
			other := others[0]
			id := other.AccountID
			name := firstNonEmptyString(other.Nick, other.Username, displayName)
			if other.Account != nil {
				if id == "" {
					id = other.Account.ID
				}
				name = firstNonEmptyString(other.Nick, other.Account.Nick, other.Username, other.Account.Name, displayName)
				if pictureURL == "" && other.Account.Profile != nil && other.Account.Profile.Picture != nil {
					pictureURL = chatFileURL(server, other.Account.Profile.Picture)
				}
			}
			if id == "" {
				id = firstNonEmptyString(other.Username, room.ID)
			}
			s.Recipients = []sharetarget.Recipient{{ID: id, Name: name}}
		}
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if avatar := fetchSuggestionAvatar(ctx, pictureURL); len(avatar) > 0 {
			s.Avatar = avatar
			if len(s.Recipients) == 1 {
				s.Recipients[0].Avatar = avatar
			}
		}
		_ = sharetarget.DonateSuggestion(ctx, s)
	}()
}

func fetchSuggestionAvatar(ctx context.Context, rawURL string) []byte {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if resp != nil {
			resp.Body.Close()
		}
		return nil
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil
	}
	return data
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

// EnableIOSShareTarget registers the plugins/sharetarget listener so shares
// sent through ShareExtension (including cold-start shares) open in Solian.
func (a *App) EnableIOSShareTarget() {
	if !sharetarget.Supported() || a == nil {
		return
	}
	sharetarget.OnReceived(func(share sharetarget.IncomingShare) {
		if !hasIncomingShareContent(share) {
			return
		}
		a.postUI(func() { a.openSharedInCompose(share) })
	})
}

func hasIncomingShareContent(share sharetarget.IncomingShare) bool {
	if strings.TrimSpace(share.Text) != "" || len(share.Texts) > 0 || len(share.URLs) > 0 || len(share.Files) > 0 {
		return true
	}
	return false
}

// OpenPendingIOSShare consumes content shared through plugins/sharetarget and
// opens it in the Moments composer.
func (a *App) OpenPendingIOSShare() {
	if !sharetarget.Supported() || a == nil {
		return
	}
	go func() {
		shares, err := sharetarget.ConsumePending(context.Background())
		if err != nil {
			return
		}
		for _, share := range shares {
			if !hasIncomingShareContent(share) {
				continue
			}
			a.postUI(func() { a.openSharedInCompose(share) })
		}
	}()
}

func (a *App) openSharedInCompose(share sharetarget.IncomingShare) {
	c := ui.Current()
	if c == nil {
		return
	}
	a.openMomentComposeWithTarget(nil)
	st := a.compose.momentState
	if st == nil {
		return
	}
	lines := make([]string, 0, len(share.Texts)+len(share.URLs)+1)
	if len(share.Texts) > 0 {
		for _, t := range share.Texts {
			if trimmed := strings.TrimSpace(t); trimmed != "" {
				lines = append(lines, trimmed)
			}
		}
	} else if text := strings.TrimSpace(share.Text); text != "" {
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
	for _, rawPath := range share.Files {
		path := strings.TrimSpace(rawPath)
		if path == "" {
			continue
		}
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			continue
		}
		name := filepath.Base(path)
		items = append(items, pendingAttachment{
			Name:     name,
			MimeType: guessMimeType(name),
			Path:     path,
			Size:     info.Size(),
		})
	}
	if len(items) > 0 {
		a.addAttachments(c, st.attachments, items, "post")
	}
}
