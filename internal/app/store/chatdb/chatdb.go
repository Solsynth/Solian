// Package chatdb persists chat message history in SQLite. The chat UI keeps
// only a sliding window of messages in memory and pages older or newer history
// back in from this store instead of holding every loaded timeline in RAM.
package chatdb

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	_ "modernc.org/sqlite" // pure-Go SQLite driver

	"solian/internal/network"
)

// DB is the per-account SQLite message store kept beside the session.
type DB struct {
	mu  sync.Mutex
	sql *sql.DB
}

const schema = `
CREATE TABLE IF NOT EXISTS chat_messages (
	room_id TEXT NOT NULL,
	message_id TEXT NOT NULL,
	created_at INTEGER NOT NULL,
	room_sequence INTEGER NOT NULL,
	payload BLOB NOT NULL,
	PRIMARY KEY (room_id, message_id)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS chat_messages_order
	ON chat_messages(room_id, created_at, room_sequence, message_id);
`

// Open opens (creating when missing) the message store at path.
func Open(path string) (*DB, error) {
	if path == "" {
		return nil, errors.New("chatdb: empty path")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	// One connection serializes writes and keeps an in-memory WAL cache hot.
	db.SetMaxOpenConns(1)
	for _, pragma := range []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA synchronous=NORMAL",
		"PRAGMA busy_timeout=3000",
	} {
		if _, err := db.Exec(pragma); err != nil {
			_ = db.Close()
			return nil, err
		}
	}
	if _, err := db.Exec(schema); err != nil {
		_ = db.Close()
		return nil, err
	}
	return &DB{sql: db}, nil
}

// Close closes the store.
func (d *DB) Close() error {
	if d == nil || d.sql == nil {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.sql == nil {
		return nil
	}
	err := d.sql.Close()
	d.sql = nil
	return err
}

// storeKey is one message's position in a room's timeline.
type storeKey struct {
	createdAt int64
	sequence  int64
	id        string
}

func keyOf(m network.ChatMessage) storeKey {
	return storeKey{createdAt: m.CreatedAt.UTC().UnixNano(), sequence: m.RoomSequence, id: m.ID}
}

// Upsert stores or replaces msgs in room. Messages without an ID are skipped.
func (d *DB) Upsert(roomID string, msgs []network.ChatMessage) error {
	if d == nil || roomID == "" || len(msgs) == 0 {
		return nil
	}
	type row struct {
		key     storeKey
		payload []byte
	}
	rows := make([]row, 0, len(msgs))
	for _, m := range msgs {
		if m.ID == "" {
			continue
		}
		raw, err := json.Marshal(m)
		if err != nil {
			continue
		}
		rows = append(rows, row{key: keyOf(m), payload: raw})
	}
	if len(rows) == 0 {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.sql == nil {
		return errors.New("chatdb: closed")
	}
	tx, err := d.sql.Begin()
	if err != nil {
		return err
	}
	stmt, err := tx.Prepare(`INSERT INTO chat_messages(room_id, message_id, created_at, room_sequence, payload)
		VALUES(?, ?, ?, ?, ?)
		ON CONFLICT(room_id, message_id) DO UPDATE SET
			created_at = excluded.created_at,
			room_sequence = excluded.room_sequence,
			payload = excluded.payload`)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	defer stmt.Close()
	for _, r := range rows {
		if _, err := stmt.Exec(roomID, r.key.id, r.key.createdAt, r.key.sequence, r.payload); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

func (d *DB) query(roomID string, tail string, args ...any) ([]network.ChatMessage, error) {
	if d == nil || roomID == "" {
		return nil, nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.sql == nil {
		return nil, errors.New("chatdb: closed")
	}
	queryArgs := append([]any{roomID}, args...)
	rows, err := d.sql.Query(`SELECT payload FROM chat_messages WHERE room_id = ? `+tail, queryArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []network.ChatMessage
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var m network.ChatMessage
		if err := json.Unmarshal(raw, &m); err != nil {
			continue
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func reverseMessages(msgs []network.ChatMessage) {
	for i, j := 0, len(msgs)-1; i < j; i, j = i+1, j-1 {
		msgs[i], msgs[j] = msgs[j], msgs[i]
	}
}

// Latest returns up to limit of the room's newest messages in chronological
// order.
func (d *DB) Latest(roomID string, limit int) ([]network.ChatMessage, error) {
	if limit <= 0 {
		return nil, nil
	}
	msgs, err := d.query(roomID, `ORDER BY created_at DESC, room_sequence DESC, message_id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	reverseMessages(msgs)
	return msgs, nil
}

// Older returns up to limit messages created before before, closest first in
// chronological order.
func (d *DB) Older(roomID string, before network.ChatMessage, limit int) ([]network.ChatMessage, error) {
	if limit <= 0 || before.ID == "" {
		return nil, nil
	}
	k := keyOf(before)
	msgs, err := d.query(roomID,
		`AND (created_at, room_sequence, message_id) < (?, ?, ?)
		 ORDER BY created_at DESC, room_sequence DESC, message_id DESC LIMIT ?`,
		k.createdAt, k.sequence, k.id, limit)
	if err != nil {
		return nil, err
	}
	reverseMessages(msgs)
	return msgs, nil
}

// Newer returns up to limit of the messages right after after in chronological
// order.
func (d *DB) Newer(roomID string, after network.ChatMessage, limit int) ([]network.ChatMessage, error) {
	if limit <= 0 || after.ID == "" {
		return nil, nil
	}
	k := keyOf(after)
	return d.query(roomID,
		`AND (created_at, room_sequence, message_id) > (?, ?, ?)
		 ORDER BY created_at ASC, room_sequence ASC, message_id ASC LIMIT ?`,
		k.createdAt, k.sequence, k.id, limit)
}

// HasOlder reports whether the store holds a message older than before.
func (d *DB) HasOlder(roomID string, before network.ChatMessage) (bool, error) {
	if before.ID == "" {
		return false, nil
	}
	k := keyOf(before)
	msgs, err := d.query(roomID,
		`AND (created_at, room_sequence, message_id) < (?, ?, ?) LIMIT 1`,
		k.createdAt, k.sequence, k.id)
	if err != nil {
		return false, err
	}
	return len(msgs) > 0, nil
}

// HasNewer reports whether the store holds a message newer than after.
func (d *DB) HasNewer(roomID string, after network.ChatMessage) (bool, error) {
	if after.ID == "" {
		return false, nil
	}
	k := keyOf(after)
	msgs, err := d.query(roomID,
		`AND (created_at, room_sequence, message_id) > (?, ?, ?) LIMIT 1`,
		k.createdAt, k.sequence, k.id)
	if err != nil {
		return false, err
	}
	return len(msgs) > 0, nil
}

// Count returns how many messages are stored for room.
func (d *DB) Count(roomID string) (int, error) {
	if d == nil || roomID == "" {
		return 0, nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.sql == nil {
		return 0, errors.New("chatdb: closed")
	}
	var n int
	err := d.sql.QueryRow(`SELECT COUNT(*) FROM chat_messages WHERE room_id = ?`, roomID).Scan(&n)
	return n, err
}

// Find loads one stored message by ID.
func (d *DB) Find(roomID, messageID string) (network.ChatMessage, bool, error) {
	if d == nil || roomID == "" || messageID == "" {
		return network.ChatMessage{}, false, nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.sql == nil {
		return network.ChatMessage{}, false, errors.New("chatdb: closed")
	}
	var raw []byte
	err := d.sql.QueryRow(
		`SELECT payload FROM chat_messages WHERE room_id = ? AND message_id = ?`,
		roomID, messageID,
	).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return network.ChatMessage{}, false, nil
	}
	if err != nil {
		return network.ChatMessage{}, false, err
	}
	var m network.ChatMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return network.ChatMessage{}, false, fmt.Errorf("chatdb: decode %s: %w", messageID, err)
	}
	return m, true, nil
}

// Modify rewrites a stored message in place with fn when it exists, reporting
// whether the row was found.
func (d *DB) Modify(roomID, messageID string, fn func(*network.ChatMessage)) (bool, error) {
	if d == nil || roomID == "" || messageID == "" || fn == nil {
		return false, nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.sql == nil {
		return false, errors.New("chatdb: closed")
	}
	var raw []byte
	err := d.sql.QueryRow(
		`SELECT payload FROM chat_messages WHERE room_id = ? AND message_id = ?`,
		roomID, messageID,
	).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var m network.ChatMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return false, nil
	}
	fn(&m)
	updated, err := json.Marshal(m)
	if err != nil {
		return false, err
	}
	k := keyOf(m)
	if _, err := d.sql.Exec(
		`UPDATE chat_messages SET created_at = ?, room_sequence = ?, payload = ? WHERE room_id = ? AND message_id = ?`,
		k.createdAt, k.sequence, updated, roomID, messageID,
	); err != nil {
		return false, err
	}
	return true, nil
}
