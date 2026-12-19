package store

import (
	"context"
	"database/sql"
	"time"
)

type Message struct {
	ID          string
	AuthorID    string
	ReceiverID  string
	Body        string
	IsAnonymous bool
	IsFavorite  bool
	IsRead      bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

const messageColumns = `id, author_id, receiver_id, body, is_anonymous, is_favorite, is_read, created_at, updated_at`

func (s *Store) queryMessages(ctx context.Context, where string, args ...any) ([]Message, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+messageColumns+" FROM messages "+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	msgs := []Message{}
	for rows.Next() {
		var m Message
		var created, updated string
		if err := rows.Scan(&m.ID, &m.AuthorID, &m.ReceiverID, &m.Body, &m.IsAnonymous, &m.IsFavorite,
			&m.IsRead, &created, &updated); err != nil {
			return nil, err
		}
		m.CreatedAt, m.UpdatedAt = parseTime(created), parseTime(updated)
		msgs = append(msgs, m)
	}
	return msgs, rows.Err()
}

// Inbox returns the messages received by userID, newest first.
func (s *Store) Inbox(ctx context.Context, userID string) ([]Message, error) {
	return s.queryMessages(ctx, "WHERE receiver_id = ? ORDER BY created_at DESC, id DESC", userID)
}

// Sent returns the messages written by userID, newest first.
func (s *Store) Sent(ctx context.Context, userID string) ([]Message, error) {
	return s.queryMessages(ctx, "WHERE author_id = ? ORDER BY created_at DESC, id DESC", userID)
}

// MarkRead marks the given messages of receiverID as read.
func (s *Store) MarkRead(ctx context.Context, receiverID string, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	args := []any{formatTime(time.Now()), receiverID}
	for _, id := range ids {
		args = append(args, id)
	}
	_, err := s.db.ExecContext(ctx, `UPDATE messages SET is_read = 1, updated_at = ?
		WHERE receiver_id = ? AND is_read = 0 AND id IN (`+placeholders(len(ids))+`)`, args...)
	return err
}

// UnreadFrom returns, for userID's unread messages, how many came from each non-anonymous
// author, and the total count of unread messages.
func (s *Store) UnreadFrom(ctx context.Context, userID string) (map[string]int, int, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT author_id, is_anonymous FROM messages WHERE receiver_id = ? AND is_read = 0", userID)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	from := map[string]int{}
	total := 0
	for rows.Next() {
		var author string
		var anon bool
		if err := rows.Scan(&author, &anon); err != nil {
			return nil, 0, err
		}
		total++
		if !anon {
			from[author]++
		}
	}
	return from, total, rows.Err()
}

// CreateMessage stores a new message.
func (s *Store) CreateMessage(ctx context.Context, m Message) (Message, error) {
	if m.ID == "" {
		m.ID = NewID()
	}
	if m.CreatedAt.IsZero() {
		m.CreatedAt = time.Now()
	}
	if m.UpdatedAt.IsZero() {
		m.UpdatedAt = m.CreatedAt
	}
	return m, insertMessage(ctx, s.db, m)
}

func insertMessage(ctx context.Context, q querier, m Message) error {
	_, err := q.ExecContext(ctx, "INSERT INTO messages ("+messageColumns+") VALUES (?,?,?,?,?,?,?,?,?)",
		m.ID, m.AuthorID, m.ReceiverID, m.Body, m.IsAnonymous, m.IsFavorite, m.IsRead,
		formatTime(m.CreatedAt), formatTime(m.UpdatedAt))
	return err
}

// CloseFriendIDs returns the ids userID made close friends.
func (s *Store) CloseFriendIDs(ctx context.Context, userID string) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT friend_id FROM close_friends WHERE user_id = ?", userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

func (s *Store) AddCloseFriend(ctx context.Context, userID, friendID string) error {
	_, err := s.db.ExecContext(ctx,
		"INSERT OR IGNORE INTO close_friends (user_id, friend_id) VALUES (?, ?)", userID, friendID)
	return err
}

func (s *Store) RemoveCloseFriend(ctx context.Context, userID, friendID string) error {
	_, err := s.db.ExecContext(ctx,
		"DELETE FROM close_friends WHERE user_id = ? AND friend_id = ?", userID, friendID)
	return err
}

type Activity struct {
	IncomingMessages, OutgoingMessages         int
	IncomingCloseFriends, OutgoingCloseFriends int
}

// UserActivity counts a user's messages and close friends, both ways.
func (s *Store) UserActivity(ctx context.Context, userID string) (Activity, error) {
	var a Activity
	err := s.db.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM messages WHERE receiver_id = ?1),
		(SELECT COUNT(*) FROM messages WHERE author_id = ?1),
		(SELECT COUNT(*) FROM close_friends WHERE friend_id = ?1),
		(SELECT COUNT(*) FROM close_friends WHERE user_id = ?1)`, userID).
		Scan(&a.IncomingMessages, &a.OutgoingMessages, &a.IncomingCloseFriends, &a.OutgoingCloseFriends)
	if err == sql.ErrNoRows {
		err = nil
	}
	return a, err
}
