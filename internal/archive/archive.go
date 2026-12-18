// Package archive implements the per-account local SQLite store of chats,
// messages, contacts, reactions, and raw protobuf payloads.
//
// Each message retains its raw protobuf bytes so media decryption keys remain
// available long after history sync.
package archive

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/skantuz/gosapp/internal/model"
	_ "modernc.org/sqlite"
)

// Archive wraps an account's local SQLite message database.
type Archive struct {
	mu   sync.RWMutex
	db   *sql.DB
	path string
}

const schemaSQL = `
PRAGMA journal_mode = WAL;
PRAGMA foreign_keys = ON;
PRAGMA synchronous = NORMAL;
PRAGMA busy_timeout = 5000;

CREATE TABLE IF NOT EXISTS chats (
	id             TEXT PRIMARY KEY,
	kind           TEXT NOT NULL DEFAULT 'direct',
	name           TEXT NOT NULL DEFAULT '',
	phone          TEXT NOT NULL DEFAULT '',
	avatar_path    TEXT NOT NULL DEFAULT '',
	last_message   TEXT NOT NULL DEFAULT '',
	last_timestamp INTEGER NOT NULL DEFAULT 0,
	last_from_me   INTEGER NOT NULL DEFAULT 0,
	unread_count   INTEGER NOT NULL DEFAULT 0,
	pinned         INTEGER NOT NULL DEFAULT 0,
	archived       INTEGER NOT NULL DEFAULT 0,
	muted          INTEGER NOT NULL DEFAULT 0,
	member_count   INTEGER NOT NULL DEFAULT 0,
	description    TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS messages (
	id           TEXT NOT NULL,
	chat_id      TEXT NOT NULL,
	sender_id    TEXT NOT NULL DEFAULT '',
	sender_name  TEXT NOT NULL DEFAULT '',
	from_me      INTEGER NOT NULL DEFAULT 0,
	timestamp    INTEGER NOT NULL DEFAULT 0,
	content_json TEXT NOT NULL,
	quote_json   TEXT NOT NULL DEFAULT '',
	delivery     INTEGER NOT NULL DEFAULT 0,
	edited       INTEGER NOT NULL DEFAULT 0,
	starred      INTEGER NOT NULL DEFAULT 0,
	search_text  TEXT NOT NULL DEFAULT '',
	raw_proto    BLOB,
	PRIMARY KEY (chat_id, id)
);

CREATE INDEX IF NOT EXISTS idx_messages_chat_ts ON messages (chat_id, timestamp DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_messages_search ON messages (chat_id, search_text);
CREATE INDEX IF NOT EXISTS idx_messages_starred ON messages (starred, timestamp DESC);

CREATE TABLE IF NOT EXISTS reactions (
	chat_id     TEXT NOT NULL,
	message_id  TEXT NOT NULL,
	sender_id   TEXT NOT NULL,
	sender_name TEXT NOT NULL DEFAULT '',
	emoji       TEXT NOT NULL,
	timestamp   INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (chat_id, message_id, sender_id)
);

CREATE TABLE IF NOT EXISTS contacts (
	jid         TEXT PRIMARY KEY,
	name        TEXT NOT NULL DEFAULT '',
	push_name   TEXT NOT NULL DEFAULT '',
	phone       TEXT NOT NULL DEFAULT '',
	avatar_path TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS lid_map (
	lid TEXT PRIMARY KEY,
	pn  TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS deleted_barriers (
	chat_id    TEXT NOT NULL,
	message_id TEXT NOT NULL,
	deleted_at INTEGER NOT NULL,
	PRIMARY KEY (chat_id, message_id)
);
`

// Open opens or initializes the SQLite archive at dbPath.
func Open(dbPath string) (*Archive, error) {
	if dbPath != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
			return nil, fmt.Errorf("create archive dir: %w", err)
		}
	}
	dsn := dbPath
	if dbPath != ":memory:" {
		dsn = fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)", dbPath)
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite archive: %w", err)
	}
	// Single writer connection prevents SQLITE_BUSY under concurrent worker + UI queries.
	db.SetMaxOpenConns(1)

	if _, err := db.Exec(schemaSQL); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate archive schema: %w", err)
	}
	return &Archive{db: db, path: dbPath}, nil
}

// Close closes the underlying SQLite connection.
func (a *Archive) Close() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.db == nil {
		return nil
	}
	err := a.db.Close()
	a.db = nil
	return err
}

// UpsertChat creates or updates a chat row while preserving existing metadata when blank.
func (a *Archive) UpsertChat(chat model.Chat) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.upsertChatLocked(a.db, chat)
}

type sqlExecer interface {
	Exec(query string, args ...any) (sql.Result, error)
	QueryRow(query string, args ...any) *sql.Row
}

func (a *Archive) upsertChatLocked(exec sqlExecer, chat model.Chat) error {
	if chat.Kind == "" {
		chat.Kind = model.ChatKindFromID(chat.ID)
	}
	_, err := exec.Exec(`
		INSERT INTO chats (id, kind, name, phone, avatar_path, last_message, last_timestamp, last_from_me, unread_count, pinned, archived, muted, member_count, description)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			kind = CASE WHEN excluded.kind != '' THEN excluded.kind ELSE chats.kind END,
			name = CASE WHEN excluded.name != '' THEN excluded.name ELSE chats.name END,
			phone = CASE WHEN excluded.phone != '' THEN excluded.phone ELSE chats.phone END,
			avatar_path = CASE WHEN excluded.avatar_path != '' THEN excluded.avatar_path ELSE chats.avatar_path END,
			last_message = CASE WHEN excluded.last_timestamp >= chats.last_timestamp AND excluded.last_message != '' THEN excluded.last_message ELSE chats.last_message END,
			last_timestamp = MAX(chats.last_timestamp, excluded.last_timestamp),
			last_from_me = CASE WHEN excluded.last_timestamp >= chats.last_timestamp THEN excluded.last_from_me ELSE chats.last_from_me END,
			unread_count = MAX(chats.unread_count, excluded.unread_count),
			pinned = CASE WHEN excluded.pinned != 0 THEN excluded.pinned ELSE chats.pinned END,
			archived = CASE WHEN excluded.archived != 0 THEN excluded.archived ELSE chats.archived END,
			muted = CASE WHEN excluded.muted != 0 THEN excluded.muted ELSE chats.muted END,
			member_count = CASE WHEN excluded.member_count > 0 THEN excluded.member_count ELSE chats.member_count END,
			description = CASE WHEN excluded.description != '' THEN excluded.description ELSE chats.description END
	`,
		chat.ID, string(chat.Kind), chat.Name, chat.Phone, chat.AvatarPath,
		chat.LastMessage, chat.LastTimestamp, boolInt(chat.LastFromMe),
		chat.UnreadCount, boolInt(chat.Pinned), boolInt(chat.Archived),
		boolInt(chat.Muted), chat.MemberCount, chat.Description,
	)
	return err
}

// UpsertMessage saves a message (and optional raw protobuf) and updates its parent chat summary.
// Messages blocked by a deletion barrier are skipped so history replay cannot resurrect them.
func (a *Archive) UpsertMessage(msg model.Message, rawProto []byte) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := a.upsertMessageLocked(tx, msg, rawProto, true); err != nil {
		return err
	}
	return tx.Commit()
}

// UpsertMessageBatch inserts a slice of messages inside a single SQLite transaction
// to minimize disk writes during history sync.
func (a *Archive) UpsertMessageBatch(items []BatchMessage) error {
	if len(items) == 0 {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	touchedChats := make(map[model.ChatID]bool)
	for _, it := range items {
		if err := a.upsertMessageLocked(tx, it.Message, it.RawProto, it.IncrementUnread); err != nil {
			return err
		}
		touchedChats[it.Message.ChatID] = true
	}
	for chatID := range touchedChats {
		if err := a.refreshChatSummaryLocked(tx, chatID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// BatchMessage bundles a message with its raw protobuf and unread flag for batched writes.
type BatchMessage struct {
	Message         model.Message
	RawProto        []byte
	IncrementUnread bool
}

func (a *Archive) upsertMessageLocked(exec sqlExecer, msg model.Message, rawProto []byte, refreshChat bool) error {
	// Respect local deletion barrier so history sync cannot resurrect deleted messages.
	var barrier int
	if err := exec.QueryRow(`SELECT 1 FROM deleted_barriers WHERE chat_id = ? AND message_id = ?`, msg.ChatID, msg.ID).Scan(&barrier); err == nil {
		return nil
	}

	contentBytes, err := json.Marshal(msg.Content)
	if err != nil {
		return err
	}
	quoteStr := ""
	if msg.Quote != nil {
		qb, err := json.Marshal(msg.Quote)
		if err != nil {
			return err
		}
		quoteStr = string(qb)
	}
	searchText := buildSearchText(msg)

	// Ensure chat row exists before updating summary.
	chatName := ""
	if msg.ChatID != "" && model.ChatKindFromID(msg.ChatID) == model.ChatKindDirect && !msg.FromMe {
		chatName = msg.SenderName
	}
	if err := a.upsertChatLocked(exec, model.Chat{
		ID:            msg.ChatID,
		Kind:          model.ChatKindFromID(msg.ChatID),
		Name:          chatName,
		LastMessage:   msg.Content.PreviewText(),
		LastTimestamp: msg.Timestamp,
		LastFromMe:    msg.FromMe,
	}); err != nil {
		return err
	}

	_, err = exec.Exec(`
		INSERT INTO messages (id, chat_id, sender_id, sender_name, from_me, timestamp, content_json, quote_json, delivery, edited, starred, search_text, raw_proto)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(chat_id, id) DO UPDATE SET
			sender_name = CASE WHEN excluded.sender_name != '' THEN excluded.sender_name ELSE messages.sender_name END,
			content_json = CASE WHEN messages.edited = 0 OR excluded.edited = 1 THEN excluded.content_json ELSE messages.content_json END,
			quote_json = CASE WHEN excluded.quote_json != '' THEN excluded.quote_json ELSE messages.quote_json END,
			delivery = MAX(messages.delivery, excluded.delivery),
			edited = MAX(messages.edited, excluded.edited),
			starred = MAX(messages.starred, excluded.starred),
			search_text = CASE WHEN messages.edited = 0 OR excluded.edited = 1 THEN excluded.search_text ELSE messages.search_text END,
			raw_proto = COALESCE(excluded.raw_proto, messages.raw_proto)
	`,
		msg.ID, msg.ChatID, msg.SenderID, msg.SenderName, boolInt(msg.FromMe),
		msg.Timestamp, string(contentBytes), quoteStr, int(msg.Delivery),
		boolInt(msg.Edited), boolInt(msg.Starred), searchText, rawProto,
	)
	if err != nil {
		return err
	}

	if refreshChat {
		if err := a.refreshChatSummaryLocked(exec, msg.ChatID); err != nil {
			return err
		}
	}
	return nil
}

func (a *Archive) refreshChatSummaryLocked(exec sqlExecer, chatID model.ChatID) error {
	var contentJSON string
	var ts int64
	var fromMe int
	err := exec.QueryRow(`
		SELECT content_json, timestamp, from_me
		FROM messages
		WHERE chat_id = ?
		ORDER BY timestamp DESC, id DESC
		LIMIT 1
	`, chatID).Scan(&contentJSON, &ts, &fromMe)
	if errors.Is(err, sql.ErrNoRows) {
		_, err = exec.Exec(`UPDATE chats SET last_message = '', last_timestamp = 0, last_from_me = 0 WHERE id = ?`, chatID)
		return err
	}
	if err != nil {
		return err
	}
	var content model.Content
	_ = json.Unmarshal([]byte(contentJSON), &content)
	_, err = exec.Exec(`
		UPDATE chats SET last_message = ?, last_timestamp = ?, last_from_me = ?
		WHERE id = ?
	`, content.PreviewText(), ts, fromMe, chatID)
	return err
}

// ListChats returns chats ordered by pinned first, then newest activity.
func (a *Archive) ListChats(filter model.ChatFilter, query string) ([]model.Chat, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()

	var where []string
	var args []any

	switch filter {
	case model.FilterArchived:
		where = append(where, "archived = 1")
	case model.FilterUnread:
		where = append(where, "archived = 0 AND unread_count > 0")
	case model.FilterGroups:
		where = append(where, "archived = 0 AND kind = 'group'")
	default:
		where = append(where, "archived = 0")
	}

	q := strings.TrimSpace(strings.ToLower(query))
	if q != "" {
		where = append(where, "(LOWER(name) LIKE ? OR LOWER(phone) LIKE ? OR LOWER(id) LIKE ? OR LOWER(last_message) LIKE ?)")
		pat := "%" + q + "%"
		args = append(args, pat, pat, pat, pat)
	}

	sqlQuery := `
		SELECT id, kind, name, phone, avatar_path, last_message, last_timestamp, last_from_me, unread_count, pinned, archived, muted, member_count, description
		FROM chats
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY pinned DESC, last_timestamp DESC, name ASC
	`
	rows, err := a.db.Query(sqlQuery, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var chats []model.Chat
	for rows.Next() {
		var c model.Chat
		var kind string
		var lastFromMe, pinned, archived, muted int
		if err := rows.Scan(
			&c.ID, &kind, &c.Name, &c.Phone, &c.AvatarPath, &c.LastMessage,
			&c.LastTimestamp, &lastFromMe, &c.UnreadCount, &pinned, &archived,
			&muted, &c.MemberCount, &c.Description,
		); err != nil {
			return nil, err
		}
		c.Kind = model.ChatKind(kind)
		c.LastFromMe = lastFromMe != 0
		c.Pinned = pinned != 0
		c.Archived = archived != 0
		c.Muted = muted != 0
		chats = append(chats, c)
	}
	return chats, rows.Err()
}

// GetChat returns a single chat by ID.
func (a *Archive) GetChat(chatID model.ChatID) (model.Chat, bool, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()

	var c model.Chat
	var kind string
	var lastFromMe, pinned, archived, muted int
	err := a.db.QueryRow(`
		SELECT id, kind, name, phone, avatar_path, last_message, last_timestamp, last_from_me, unread_count, pinned, archived, muted, member_count, description
		FROM chats WHERE id = ?
	`, chatID).Scan(
		&c.ID, &kind, &c.Name, &c.Phone, &c.AvatarPath, &c.LastMessage,
		&c.LastTimestamp, &lastFromMe, &c.UnreadCount, &pinned, &archived,
		&muted, &c.MemberCount, &c.Description,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Chat{}, false, nil
	}
	if err != nil {
		return model.Chat{}, false, err
	}
	c.Kind = model.ChatKind(kind)
	c.LastFromMe = lastFromMe != 0
	c.Pinned = pinned != 0
	c.Archived = archived != 0
	c.Muted = muted != 0
	return c, true, nil
}

// LoadMessages loads up to limit messages for chatID in chronological order (oldest -> newest).
// If beforeTS > 0, returns messages strictly older than (beforeTS, beforeID).
func (a *Archive) LoadMessages(chatID model.ChatID, beforeTS int64, beforeID string, limit int) ([]model.Message, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()

	if limit <= 0 {
		limit = 60
	}

	var (
		rows *sql.Rows
		err  error
	)
	if beforeTS > 0 {
		rows, err = a.db.Query(`
			SELECT id, chat_id, sender_id, sender_name, from_me, timestamp, content_json, quote_json, delivery, edited, starred, (raw_proto IS NOT NULL)
			FROM messages
			WHERE chat_id = ? AND (timestamp < ? OR (timestamp = ? AND id < ?))
			ORDER BY timestamp DESC, id DESC
			LIMIT ?
		`, chatID, beforeTS, beforeTS, beforeID, limit)
	} else {
		rows, err = a.db.Query(`
			SELECT id, chat_id, sender_id, sender_name, from_me, timestamp, content_json, quote_json, delivery, edited, starred, (raw_proto IS NOT NULL)
			FROM messages
			WHERE chat_id = ?
			ORDER BY timestamp DESC, id DESC
			LIMIT ?
		`, chatID, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var msgs []model.Message
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, err
		}
		msgs = append(msgs, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Reverse to chronological order (oldest first).
	for i, j := 0, len(msgs)-1; i < j; i, j = i+1, j-1 {
		msgs[i], msgs[j] = msgs[j], msgs[i]
	}

	// Attach reactions for loaded messages.
	if err := a.attachReactionsLocked(chatID, msgs); err != nil {
		return nil, err
	}
	return msgs, nil
}

// LoadStarredMessages returns starred messages across all chats (newest first).
func (a *Archive) LoadStarredMessages(limit int) ([]model.Message, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if limit <= 0 {
		limit = 100
	}
	rows, err := a.db.Query(`
		SELECT id, chat_id, sender_id, sender_name, from_me, timestamp, content_json, quote_json, delivery, edited, starred, (raw_proto IS NOT NULL)
		FROM messages
		WHERE starred = 1
		ORDER BY timestamp DESC, id DESC
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.Message
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// GetMessage returns a single message by (chatID, msgID).
func (a *Archive) GetMessage(chatID model.ChatID, msgID string) (model.Message, bool, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()

	row := a.db.QueryRow(`
		SELECT id, chat_id, sender_id, sender_name, from_me, timestamp, content_json, quote_json, delivery, edited, starred, (raw_proto IS NOT NULL)
		FROM messages WHERE chat_id = ? AND id = ?
	`, chatID, msgID)
	m, err := scanMessage(row)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Message{}, false, nil
	}
	if err != nil {
		return model.Message{}, false, err
	}
	msgs := []model.Message{m}
	if err := a.attachReactionsLocked(chatID, msgs); err != nil {
		return model.Message{}, false, err
	}
	return msgs[0], true, nil
}

// GetRawProto retrieves the preserved raw protobuf bytes for a message.
func (a *Archive) GetRawProto(chatID model.ChatID, msgID string) ([]byte, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()

	var raw []byte
	err := a.db.QueryRow(`SELECT raw_proto FROM messages WHERE chat_id = ? AND id = ?`, chatID, msgID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return raw, err
}

// EditMessage updates text/caption of an existing message while keeping any downloaded media path.
func (a *Archive) EditMessage(chatID model.ChatID, msgID string, newText string) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	var contentJSON string
	err := a.db.QueryRow(`SELECT content_json FROM messages WHERE chat_id = ? AND id = ?`, chatID, msgID).Scan(&contentJSON)
	if err != nil {
		return err
	}
	var c model.Content
	if err := json.Unmarshal([]byte(contentJSON), &c); err != nil {
		return err
	}
	if c.Kind == model.ContentText || c.Kind == "" {
		c.Kind = model.ContentText
		c.Text = newText
	} else {
		c.Caption = newText
	}
	updated, err := json.Marshal(c)
	if err != nil {
		return err
	}
	if _, err := a.db.Exec(`
		UPDATE messages SET content_json = ?, edited = 1, search_text = ?
		WHERE chat_id = ? AND id = ?
	`, string(updated), strings.ToLower(newText), chatID, msgID); err != nil {
		return err
	}
	return a.refreshChatSummaryLocked(a.db, chatID)
}

// SetMediaLocalPath records a downloaded media file path on an archived message.
func (a *Archive) SetMediaLocalPath(chatID model.ChatID, msgID string, localPath string, downloadErr string) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	var contentJSON string
	err := a.db.QueryRow(`SELECT content_json FROM messages WHERE chat_id = ? AND id = ?`, chatID, msgID).Scan(&contentJSON)
	if err != nil {
		return err
	}
	var c model.Content
	if err := json.Unmarshal([]byte(contentJSON), &c); err != nil {
		return err
	}
	if c.Media == nil {
		c.Media = &model.Media{}
	}
	c.Media.LocalPath = localPath
	c.Media.DownloadErr = downloadErr
	updated, err := json.Marshal(c)
	if err != nil {
		return err
	}
	_, err = a.db.Exec(`UPDATE messages SET content_json = ? WHERE chat_id = ? AND id = ?`, string(updated), chatID, msgID)
	return err
}

// MarkMessageRevoked replaces a message's body with a "deleted" tombstone (Delete for everyone).
func (a *Archive) MarkMessageRevoked(chatID model.ChatID, msgID string) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	c := model.Content{Kind: model.ContentDeleted, Text: "Mensaje eliminado"}
	b, _ := json.Marshal(c)
	if _, err := a.db.Exec(`
		UPDATE messages SET content_json = ?, quote_json = '', search_text = '', raw_proto = NULL
		WHERE chat_id = ? AND id = ?
	`, string(b), chatID, msgID); err != nil {
		return err
	}
	_, _ = a.db.Exec(`DELETE FROM reactions WHERE chat_id = ? AND message_id = ?`, chatID, msgID)
	return a.refreshChatSummaryLocked(a.db, chatID)
}

// DeleteMessageLocal permanently removes a message locally and writes a deletion barrier.
func (a *Archive) DeleteMessageLocal(chatID model.ChatID, msgID string, nowUnix int64) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(`DELETE FROM messages WHERE chat_id = ? AND id = ?`, chatID, msgID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM reactions WHERE chat_id = ? AND message_id = ?`, chatID, msgID); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT OR REPLACE INTO deleted_barriers (chat_id, message_id, deleted_at) VALUES (?, ?, ?)`, chatID, msgID, nowUnix); err != nil {
		return err
	}
	if err := a.refreshChatSummaryLocked(tx, chatID); err != nil {
		return err
	}
	return tx.Commit()
}

// SetReaction sets or removes (when emoji == "") a user's reaction on a message.
func (a *Archive) SetReaction(chatID model.ChatID, msgID string, r model.Reaction) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if strings.TrimSpace(r.Emoji) == "" {
		_, err := a.db.Exec(`DELETE FROM reactions WHERE chat_id = ? AND message_id = ? AND sender_id = ?`, chatID, msgID, r.SenderID)
		return err
	}
	_, err := a.db.Exec(`
		INSERT INTO reactions (chat_id, message_id, sender_id, sender_name, emoji, timestamp)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(chat_id, message_id, sender_id) DO UPDATE SET
			emoji = excluded.emoji,
			sender_name = CASE WHEN excluded.sender_name != '' THEN excluded.sender_name ELSE reactions.sender_name END,
			timestamp = excluded.timestamp
	`, chatID, msgID, r.SenderID, r.SenderName, r.Emoji, r.Timestamp)
	return err
}

// UpdateDelivery upgrades delivery status for a list of message IDs in chatID.
func (a *Archive) UpdateDelivery(chatID model.ChatID, msgIDs []string, delivery model.Delivery) error {
	if len(msgIDs) == 0 {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()

	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	for _, id := range msgIDs {
		if _, err := tx.Exec(`UPDATE messages SET delivery = MAX(delivery, ?) WHERE chat_id = ? AND id = ?`, int(delivery), chatID, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// IncrementUnread increments unread count on a chat.
func (a *Archive) IncrementUnread(chatID model.ChatID, delta int) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, err := a.db.Exec(`UPDATE chats SET unread_count = MAX(0, unread_count + ?) WHERE id = ?`, delta, chatID)
	return err
}

// MarkChatRead zeroes the unread counter for chatID.
func (a *Archive) MarkChatRead(chatID model.ChatID) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, err := a.db.Exec(`UPDATE chats SET unread_count = 0 WHERE id = ?`, chatID)
	return err
}

// SetChatFlags updates pinned, archived, or muted flags on a chat.
func (a *Archive) SetChatPinned(chatID model.ChatID, pinned bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, err := a.db.Exec(`UPDATE chats SET pinned = ? WHERE id = ?`, boolInt(pinned), chatID)
	return err
}

func (a *Archive) SetChatArchived(chatID model.ChatID, archived bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, err := a.db.Exec(`UPDATE chats SET archived = ? WHERE id = ?`, boolInt(archived), chatID)
	return err
}

func (a *Archive) SetChatMuted(chatID model.ChatID, muted bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, err := a.db.Exec(`UPDATE chats SET muted = ? WHERE id = ?`, boolInt(muted), chatID)
	return err
}

// ToggleMessageStarred toggles the starred flag on a message and returns the new state.
func (a *Archive) ToggleMessageStarred(chatID model.ChatID, msgID string) (bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	var cur int
	if err := a.db.QueryRow(`SELECT starred FROM messages WHERE chat_id = ? AND id = ?`, chatID, msgID).Scan(&cur); err != nil {
		return false, err
	}
	next := 1
	if cur != 0 {
		next = 0
	}
	_, err := a.db.Exec(`UPDATE messages SET starred = ? WHERE chat_id = ? AND id = ?`, next, chatID, msgID)
	return next != 0, err
}

// SearchMessages searches message text/captions within a specific chat (or all chats when chatID == "").
func (a *Archive) SearchMessages(accountID model.AccountID, query string, chatID model.ChatID, limit int) ([]model.SearchHit, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()

	q := strings.TrimSpace(strings.ToLower(query))
	if q == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 50
	}
	pat := "%" + q + "%"

	var (
		rows *sql.Rows
		err  error
	)
	if chatID != "" {
		rows, err = a.db.Query(`
			SELECT m.id, m.chat_id, m.sender_id, m.sender_name, m.from_me, m.timestamp, m.content_json, m.quote_json, m.delivery, m.edited, m.starred, (m.raw_proto IS NOT NULL), COALESCE(c.name, m.chat_id)
			FROM messages m
			LEFT JOIN chats c ON c.id = m.chat_id
			WHERE m.chat_id = ? AND m.search_text LIKE ?
			ORDER BY m.timestamp DESC
			LIMIT ?
		`, chatID, pat, limit)
	} else {
		rows, err = a.db.Query(`
			SELECT m.id, m.chat_id, m.sender_id, m.sender_name, m.from_me, m.timestamp, m.content_json, m.quote_json, m.delivery, m.edited, m.starred, (m.raw_proto IS NOT NULL), COALESCE(c.name, m.chat_id)
			FROM messages m
			LEFT JOIN chats c ON c.id = m.chat_id
			WHERE m.search_text LIKE ?
			ORDER BY m.timestamp DESC
			LIMIT ?
		`, pat, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var hits []model.SearchHit
	for rows.Next() {
		var m model.Message
		var contentJSON, quoteJSON, chatName string
		var fromMe, delivery, edited, starred, hasRaw int
		if err := rows.Scan(
			&m.ID, &m.ChatID, &m.SenderID, &m.SenderName, &fromMe,
			&m.Timestamp, &contentJSON, &quoteJSON, &delivery, &edited,
			&starred, &hasRaw, &chatName,
		); err != nil {
			return nil, err
		}
		m.FromMe = fromMe != 0
		m.Delivery = model.Delivery(delivery)
		m.Edited = edited != 0
		m.Starred = starred != 0
		m.HasRaw = hasRaw != 0
		_ = json.Unmarshal([]byte(contentJSON), &m.Content)
		if quoteJSON != "" {
			var q model.Quote
			if json.Unmarshal([]byte(quoteJSON), &q) == nil {
				m.Quote = &q
			}
		}
		hits = append(hits, model.SearchHit{
			AccountID: accountID,
			ChatID:    m.ChatID,
			ChatName:  chatName,
			Message:   m,
		})
	}
	return hits, rows.Err()
}

// UpsertContact saves a synced WhatsApp contact and refreshes its direct chat name if empty.
func (a *Archive) UpsertContact(c model.Contact) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, err := a.db.Exec(`
		INSERT INTO contacts (jid, name, push_name, phone, avatar_path)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(jid) DO UPDATE SET
			name = CASE WHEN excluded.name != '' THEN excluded.name ELSE contacts.name END,
			push_name = CASE WHEN excluded.push_name != '' THEN excluded.push_name ELSE contacts.push_name END,
			phone = CASE WHEN excluded.phone != '' THEN excluded.phone ELSE contacts.phone END,
			avatar_path = CASE WHEN excluded.avatar_path != '' THEN excluded.avatar_path ELSE contacts.avatar_path END
	`, c.JID, c.Name, c.PushName, c.Phone, c.AvatarPath)
	if err != nil {
		return err
	}
	bestName := c.Name
	if bestName == "" {
		bestName = c.PushName
	}
	if bestName != "" {
		_, _ = a.db.Exec(`UPDATE chats SET name = ? WHERE id = ? AND (name = '' OR name = id)`, bestName, c.JID)
	}
	return nil
}

// ContactName looks up the display name for a JID in the contacts table.
func (a *Archive) ContactName(jid model.ChatID) string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	var name, push string
	if err := a.db.QueryRow(`SELECT name, push_name FROM contacts WHERE jid = ?`, jid).Scan(&name, &push); err != nil {
		return ""
	}
	if name != "" {
		return name
	}
	return push
}

// MapLID stores a privacy-id (@lid) -> phone JID canonical mapping.
func (a *Archive) MapLID(lid, pn string) error {
	if lid == "" || pn == "" {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	_, err := a.db.Exec(`INSERT OR REPLACE INTO lid_map (lid, pn) VALUES (?, ?)`, lid, pn)
	return err
}

// ResolveCanonical maps a @lid JID to its known phone JID if recorded.
func (a *Archive) ResolveCanonical(jid string) string {
	if !strings.HasSuffix(jid, "@lid") {
		return jid
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	var pn string
	if err := a.db.QueryRow(`SELECT pn FROM lid_map WHERE lid = ?`, jid).Scan(&pn); err == nil && pn != "" {
		return pn
	}
	return jid
}

// UnreadChatCount returns the number of non-archived chats with unread messages.
func (a *Archive) UnreadChatCount() int {
	a.mu.RLock()
	defer a.mu.RUnlock()
	var n int
	_ = a.db.QueryRow(`SELECT COUNT(*) FROM chats WHERE archived = 0 AND unread_count > 0`).Scan(&n)
	return n
}

func (a *Archive) attachReactionsLocked(chatID model.ChatID, msgs []model.Message) error {
	if len(msgs) == 0 {
		return nil
	}
	byID := make(map[string]int, len(msgs))
	for i, m := range msgs {
		byID[m.ID] = i
	}
	rows, err := a.db.Query(`
		SELECT message_id, sender_id, sender_name, emoji, timestamp
		FROM reactions
		WHERE chat_id = ?
		ORDER BY timestamp ASC
	`, chatID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var msgID string
		var r model.Reaction
		if err := rows.Scan(&msgID, &r.SenderID, &r.SenderName, &r.Emoji, &r.Timestamp); err != nil {
			return err
		}
		if idx, ok := byID[msgID]; ok {
			msgs[idx].Reactions = append(msgs[idx].Reactions, r)
		}
	}
	return rows.Err()
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanMessage(row rowScanner) (model.Message, error) {
	var m model.Message
	var contentJSON, quoteJSON string
	var fromMe, delivery, edited, starred, hasRaw int
	if err := row.Scan(
		&m.ID, &m.ChatID, &m.SenderID, &m.SenderName, &fromMe,
		&m.Timestamp, &contentJSON, &quoteJSON, &delivery, &edited,
		&starred, &hasRaw,
	); err != nil {
		return model.Message{}, err
	}
	m.FromMe = fromMe != 0
	m.Delivery = model.Delivery(delivery)
	m.Edited = edited != 0
	m.Starred = starred != 0
	m.HasRaw = hasRaw != 0
	_ = json.Unmarshal([]byte(contentJSON), &m.Content)
	if quoteJSON != "" {
		var q model.Quote
		if json.Unmarshal([]byte(quoteJSON), &q) == nil {
			m.Quote = &q
		}
	}
	return m, nil
}

func buildSearchText(m model.Message) string {
	var parts []string
	if m.Content.Text != "" {
		parts = append(parts, m.Content.Text)
	}
	if m.Content.Caption != "" {
		parts = append(parts, m.Content.Caption)
	}
	if m.Content.Media != nil && m.Content.Media.FileName != "" {
		parts = append(parts, m.Content.Media.FileName)
	}
	if m.SenderName != "" {
		parts = append(parts, m.SenderName)
	}
	return strings.ToLower(strings.Join(parts, " "))
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
