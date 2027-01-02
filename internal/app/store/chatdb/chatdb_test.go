package chatdb

import (
	"path/filepath"
	"testing"
	"time"

	"solian/internal/network"
)

func testMessages() []network.ChatMessage {
	base := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	msgs := make([]network.ChatMessage, 0, 5)
	for i := range 5 {
		msgs = append(msgs, network.ChatMessage{
			ID:           string(rune('a' + i)),
			ChatRoomID:   "r1",
			RoomSequence: int64(i + 1),
			Type:         "text",
			Content:      "message",
			CreatedAt:    base.Add(time.Duration(i) * time.Minute),
		})
	}
	return msgs
}

func TestStorePagesAndUpdatesMessages(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "chat-messages.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()

	msgs := testMessages()
	if err := db.Upsert("r1", msgs); err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	if n, err := db.Count("r1"); err != nil || n != 5 {
		t.Fatalf("Count = %d (err %v), want 5", n, err)
	}

	latest, err := db.Latest("r1", 2)
	if err != nil || len(latest) != 2 || latest[0].ID != "d" || latest[1].ID != "e" {
		t.Fatalf("Latest = %+v (err %v), want d,e", latest, err)
	}

	older, err := db.Older("r1", latest[0], 10)
	if err != nil || len(older) != 3 || older[0].ID != "a" || older[2].ID != "c" {
		t.Fatalf("Older = %+v (err %v), want a,b,c", older, err)
	}
	if has, err := db.HasOlder("r1", older[0]); err != nil || has {
		t.Fatalf("HasOlder(a) = %v (err %v), want false", has, err)
	}
	if has, err := db.HasNewer("r1", older[0]); err != nil || !has {
		t.Fatalf("HasNewer(a) = %v (err %v), want true", has, err)
	}

	newer, err := db.Newer("r1", older[2], 10)
	if err != nil || len(newer) != 2 || newer[0].ID != "d" || newer[1].ID != "e" {
		t.Fatalf("Newer(c) = %+v (err %v), want d,e", newer, err)
	}

	// Re-upserting an edit replaces the row instead of duplicating it.
	edited := msgs[1]
	edited.Content = "edited"
	if err := db.Upsert("r1", []network.ChatMessage{edited}); err != nil {
		t.Fatalf("Upsert edit: %v", err)
	}
	if n, _ := db.Count("r1"); n != 5 {
		t.Fatalf("Count after edit = %d, want 5", n)
	}
	found, ok, err := db.Find("r1", "b")
	if err != nil || !ok || found.Content != "edited" {
		t.Fatalf("Find(b) = %+v ok=%v err=%v, want edited", found, ok, err)
	}

	// Modify rewrites a stored row in place.
	if changed, err := db.Modify("r1", "c", func(m *network.ChatMessage) { m.Content = "touched" }); err != nil || !changed {
		t.Fatalf("Modify(c) = %v (err %v), want changed", changed, err)
	}
	found, _, _ = db.Find("r1", "c")
	if found.Content != "touched" {
		t.Fatalf("Find(c) content = %q, want touched", found.Content)
	}
	if changed, err := db.Modify("r1", "missing", func(m *network.ChatMessage) {}); err != nil || changed {
		t.Fatalf("Modify(missing) = %v (err %v), want unchanged", changed, err)
	}

	// A room with no stored messages reads empty.
	if msgs, err := db.Latest("other", 10); err != nil || len(msgs) != 0 {
		t.Fatalf("Latest(other) = %+v (err %v), want empty", msgs, err)
	}
}
