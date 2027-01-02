// Package e2ee implements Matrix-style Olm/Megolm end-to-end encryption for
// SolianNext using the pure-Go maunium.net/go/mautrix/crypto/goolm library and
// transactional SQLite state persistence.
package e2ee

import (
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	_ "modernc.org/sqlite" // pure-Go SQLite driver
)

const localSchema = `
CREATE TABLE IF NOT EXISTS crypto_account (
	user_id         TEXT NOT NULL,
	device_id       TEXT NOT NULL,
	pickled_account BLOB NOT NULL,
	curve25519_key  TEXT NOT NULL,
	ed25519_key     TEXT NOT NULL,
	updated_at      INTEGER NOT NULL,
	PRIMARY KEY (user_id, device_id)
);

CREATE TABLE IF NOT EXISTS olm_sessions (
	remote_user_id   TEXT NOT NULL,
	remote_device_id TEXT NOT NULL,
	session_id       TEXT NOT NULL,
	pickled_session  BLOB NOT NULL,
	last_used_at     INTEGER NOT NULL,
	PRIMARY KEY (remote_user_id, remote_device_id, session_id)
);

CREATE INDEX IF NOT EXISTS ix_olm_sessions_remote_last_used
	ON olm_sessions (remote_user_id, remote_device_id, last_used_at DESC);

CREATE TABLE IF NOT EXISTS megolm_outbound (
	group_id                 TEXT NOT NULL,
	session_id               TEXT NOT NULL,
	pickled_ratchet          BLOB NOT NULL,
	message_count            INTEGER NOT NULL DEFAULT 0,
	created_at               INTEGER NOT NULL,
	shared_with_devices_json TEXT NOT NULL DEFAULT '{}',
	invalidated              INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (group_id, session_id)
);

CREATE INDEX IF NOT EXISTS ix_megolm_outbound_group_active
	ON megolm_outbound (group_id, invalidated, created_at DESC);

CREATE TABLE IF NOT EXISTS megolm_inbound (
	group_id          TEXT NOT NULL,
	sender_user_id    TEXT NOT NULL,
	sender_device_id  TEXT NOT NULL,
	session_id        TEXT NOT NULL,
	pickled_ratchet   BLOB NOT NULL,
	first_known_index INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (group_id, sender_user_id, sender_device_id, session_id)
);

CREATE TABLE IF NOT EXISTS known_devices (
	user_id        TEXT NOT NULL,
	device_id      TEXT NOT NULL,
	curve25519_key TEXT NOT NULL,
	ed25519_key    TEXT NOT NULL,
	trust_status   TEXT NOT NULL,
	updated_at     INTEGER NOT NULL,
	PRIMARY KEY (user_id, device_id)
);
`

const (
	TrustStatusTOFU       = "tofu"
	TrustStatusVerified   = "verified"
	TrustStatusKeyChanged = "key_changed"
)

// ErrDeviceKeyChanged signals a Trust-On-First-Use (TOFU) violation: a known
// (user_id, device_id) presented a different Curve25519 identity key.
var ErrDeviceKeyChanged = errors.New("e2ee: device identity key changed (TOFU violation)")

// ErrSessionMissing signals that no inbound Megolm session is available yet
// for the envelope's (group_id, sender_user_id, sender_device_id, session_id).
var ErrSessionMissing = errors.New("e2ee: inbound megolm session missing")

// store wraps the single-connection SQLite database and guarantees every
// ratchet/session update runs inside an explicit serialized transaction.
type store struct {
	mu  sync.Mutex
	db  *sql.DB
	key []byte
}

func openStore(dbPath string, pickleKey []byte) (*store, error) {
	if dbPath == "" {
		return nil, errors.New("e2ee: empty db path")
	}
	isMemory := dbPath == ":memory:"
	if !isMemory {
		if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
			return nil, err
		}
	}
	if len(pickleKey) == 0 {
		if isMemory {
			pickleKey = make([]byte, 32)
			if _, err := rand.Read(pickleKey); err != nil {
				return nil, err
			}
		} else {
			var err error
			pickleKey, err = loadOrCreatePickleKey(dbPath + ".key")
			if err != nil {
				return nil, err
			}
		}
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	pragmas := []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA synchronous=FULL",
		"PRAGMA busy_timeout=5000",
	}
	if isMemory {
		pragmas = []string{"PRAGMA busy_timeout=5000"}
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			_ = db.Close()
			return nil, err
		}
	}
	if _, err := db.Exec(localSchema); err != nil {
		_ = db.Close()
		return nil, err
	}
	return &store{db: db, key: append([]byte(nil), pickleKey...)}, nil
}

func loadOrCreatePickleKey(keyPath string) ([]byte, error) {
	if data, err := os.ReadFile(keyPath); err == nil && len(data) == 32 {
		return data, nil
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	if err := os.WriteFile(keyPath, key, 0o600); err != nil {
		return nil, fmt.Errorf("e2ee: write pickle key: %w", err)
	}
	return key, nil
}

func (s *store) close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return nil
	}
	err := s.db.Close()
	s.db = nil
	return err
}

func (s *store) withTx(fn func(tx *sql.Tx) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return errors.New("e2ee: store closed")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

type accountRecord struct {
	userID        string
	deviceID      string
	pickled       []byte
	curve25519Key string
	ed25519Key    string
}

func (s *store) loadAccountTx(tx *sql.Tx, userID, deviceID string) (*accountRecord, bool, error) {
	var rec accountRecord
	err := tx.QueryRow(`
		SELECT user_id, device_id, pickled_account, curve25519_key, ed25519_key
		FROM crypto_account WHERE user_id = ? AND device_id = ?`,
		userID, deviceID,
	).Scan(&rec.userID, &rec.deviceID, &rec.pickled, &rec.curve25519Key, &rec.ed25519Key)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return &rec, true, nil
}

func (s *store) saveAccountTx(tx *sql.Tx, rec accountRecord) error {
	_, err := tx.Exec(`
		INSERT INTO crypto_account (user_id, device_id, pickled_account, curve25519_key, ed25519_key, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (user_id, device_id) DO UPDATE SET
			pickled_account = excluded.pickled_account,
			curve25519_key  = excluded.curve25519_key,
			ed25519_key     = excluded.ed25519_key,
			updated_at      = excluded.updated_at`,
		rec.userID, rec.deviceID, rec.pickled, rec.curve25519Key, rec.ed25519Key, time.Now().UTC().UnixMilli(),
	)
	return err
}

type olmSessionRecord struct {
	remoteUserID   string
	remoteDeviceID string
	sessionID      string
	pickled        []byte
	lastUsedAt     int64
}

func (s *store) listOlmSessionsTx(tx *sql.Tx, remoteUserID, remoteDeviceID string) ([]olmSessionRecord, error) {
	rows, err := tx.Query(`
		SELECT remote_user_id, remote_device_id, session_id, pickled_session, last_used_at
		FROM olm_sessions
		WHERE remote_user_id = ? AND remote_device_id = ?
		ORDER BY last_used_at DESC`,
		remoteUserID, remoteDeviceID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []olmSessionRecord
	for rows.Next() {
		var r olmSessionRecord
		if err := rows.Scan(&r.remoteUserID, &r.remoteDeviceID, &r.sessionID, &r.pickled, &r.lastUsedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *store) saveOlmSessionTx(tx *sql.Tx, rec olmSessionRecord) error {
	_, err := tx.Exec(`
		INSERT INTO olm_sessions (remote_user_id, remote_device_id, session_id, pickled_session, last_used_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (remote_user_id, remote_device_id, session_id) DO UPDATE SET
			pickled_session = excluded.pickled_session,
			last_used_at    = excluded.last_used_at`,
		rec.remoteUserID, rec.remoteDeviceID, rec.sessionID, rec.pickled, rec.lastUsedAt,
	)
	return err
}

type megolmOutboundRecord struct {
	groupID     string
	sessionID   string
	pickled     []byte
	msgCount    int
	createdAt   int64
	sharedWith  map[string]bool // key: deviceKey(userID, deviceID)
	invalidated bool
}

func deviceMapKey(userID, deviceID string) string {
	return userID + "\x00" + deviceID
}

func (s *store) loadActiveOutboundTx(tx *sql.Tx, groupID string) (*megolmOutboundRecord, bool, error) {
	var (
		rec         megolmOutboundRecord
		sharedJSON  string
		invalidated int
	)
	err := tx.QueryRow(`
		SELECT group_id, session_id, pickled_ratchet, message_count, created_at, shared_with_devices_json, invalidated
		FROM megolm_outbound
		WHERE group_id = ? AND invalidated = 0
		ORDER BY created_at DESC
		LIMIT 1`,
		groupID,
	).Scan(&rec.groupID, &rec.sessionID, &rec.pickled, &rec.msgCount, &rec.createdAt, &sharedJSON, &invalidated)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	rec.invalidated = invalidated != 0
	rec.sharedWith = map[string]bool{}
	if sharedJSON != "" {
		_ = json.Unmarshal([]byte(sharedJSON), &rec.sharedWith)
	}
	return &rec, true, nil
}

func (s *store) saveOutboundTx(tx *sql.Tx, rec megolmOutboundRecord) error {
	if rec.sharedWith == nil {
		rec.sharedWith = map[string]bool{}
	}
	raw, err := json.Marshal(rec.sharedWith)
	if err != nil {
		return err
	}
	inv := 0
	if rec.invalidated {
		inv = 1
	}
	_, err = tx.Exec(`
		INSERT INTO megolm_outbound (group_id, session_id, pickled_ratchet, message_count, created_at, shared_with_devices_json, invalidated)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (group_id, session_id) DO UPDATE SET
			pickled_ratchet          = excluded.pickled_ratchet,
			message_count            = excluded.message_count,
			shared_with_devices_json = excluded.shared_with_devices_json,
			invalidated              = excluded.invalidated`,
		rec.groupID, rec.sessionID, rec.pickled, rec.msgCount, rec.createdAt, string(raw), inv,
	)
	return err
}

func (s *store) invalidateOutboundTx(tx *sql.Tx, groupID string) error {
	_, err := tx.Exec(`UPDATE megolm_outbound SET invalidated = 1 WHERE group_id = ? AND invalidated = 0`, groupID)
	return err
}

func (s *store) loadOutboundByIDTx(tx *sql.Tx, groupID, sessionID string) (*megolmOutboundRecord, bool, error) {
	var (
		rec         megolmOutboundRecord
		sharedJSON  string
		invalidated int
	)
	err := tx.QueryRow(`
		SELECT group_id, session_id, pickled_ratchet, message_count, created_at, shared_with_devices_json, invalidated
		FROM megolm_outbound
		WHERE group_id = ? AND session_id = ?`,
		groupID, sessionID,
	).Scan(&rec.groupID, &rec.sessionID, &rec.pickled, &rec.msgCount, &rec.createdAt, &sharedJSON, &invalidated)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	rec.invalidated = invalidated != 0
	rec.sharedWith = map[string]bool{}
	if sharedJSON != "" {
		_ = json.Unmarshal([]byte(sharedJSON), &rec.sharedWith)
	}
	return &rec, true, nil
}

type megolmInboundRecord struct {
	groupID         string
	senderUserID    string
	senderDeviceID  string
	sessionID       string
	pickled         []byte
	firstKnownIndex uint32
}

func (s *store) loadInboundTx(tx *sql.Tx, groupID, senderUserID, senderDeviceID, sessionID string) (*megolmInboundRecord, bool, error) {
	var rec megolmInboundRecord
	err := tx.QueryRow(`
		SELECT group_id, sender_user_id, sender_device_id, session_id, pickled_ratchet, first_known_index
		FROM megolm_inbound
		WHERE group_id = ? AND sender_user_id = ? AND sender_device_id = ? AND session_id = ?`,
		groupID, senderUserID, senderDeviceID, sessionID,
	).Scan(&rec.groupID, &rec.senderUserID, &rec.senderDeviceID, &rec.sessionID, &rec.pickled, &rec.firstKnownIndex)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return &rec, true, nil
}

func (s *store) saveInboundTx(tx *sql.Tx, rec megolmInboundRecord) error {
	_, err := tx.Exec(`
		INSERT INTO megolm_inbound (group_id, sender_user_id, sender_device_id, session_id, pickled_ratchet, first_known_index)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (group_id, sender_user_id, sender_device_id, session_id) DO UPDATE SET
			pickled_ratchet   = excluded.pickled_ratchet,
			first_known_index = MIN(megolm_inbound.first_known_index, excluded.first_known_index)`,
		rec.groupID, rec.senderUserID, rec.senderDeviceID, rec.sessionID, rec.pickled, rec.firstKnownIndex,
	)
	return err
}

// KnownDevice mirrors a row in known_devices for TOFU pinning and UI display.
type KnownDevice struct {
	UserID        string
	DeviceID      string
	Curve25519Key string
	Ed25519Key    string
	TrustStatus   string
	UpdatedAt     int64
}

func (s *store) getKnownDeviceTx(tx *sql.Tx, userID, deviceID string) (*KnownDevice, bool, error) {
	var d KnownDevice
	err := tx.QueryRow(`
		SELECT user_id, device_id, curve25519_key, ed25519_key, trust_status, updated_at
		FROM known_devices WHERE user_id = ? AND device_id = ?`,
		userID, deviceID,
	).Scan(&d.UserID, &d.DeviceID, &d.Curve25519Key, &d.Ed25519Key, &d.TrustStatus, &d.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return &d, true, nil
}

func (s *store) upsertKnownDeviceTx(tx *sql.Tx, d KnownDevice) error {
	if d.UpdatedAt == 0 {
		d.UpdatedAt = time.Now().UTC().UnixMilli()
	}
	_, err := tx.Exec(`
		INSERT INTO known_devices (user_id, device_id, curve25519_key, ed25519_key, trust_status, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (user_id, device_id) DO UPDATE SET
			curve25519_key = excluded.curve25519_key,
			ed25519_key    = excluded.ed25519_key,
			trust_status   = excluded.trust_status,
			updated_at     = excluded.updated_at`,
		d.UserID, d.DeviceID, d.Curve25519Key, d.Ed25519Key, d.TrustStatus, d.UpdatedAt,
	)
	return err
}
