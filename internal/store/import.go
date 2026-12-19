package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// Dump is a full data set, written by Import (used by cmd/import-mongo).
type Dump struct {
	Users        []User
	Messages     []Message
	CloseFriends [][2]string // user id, friend id
	Actions      []Action
}

// Counts returns how many rows each table holds.
func (s *Store) Counts(ctx context.Context) (map[string]int, error) {
	out := map[string]int{}
	for _, t := range []string{"users", "messages", "close_friends", "actions", "action_fields"} {
		var n int
		if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+t).Scan(&n); err != nil {
			return nil, err
		}
		out[t] = n
	}
	return out, nil
}

// Import writes d in one transaction. With replace it first empties every table; without it
// the database has to be empty.
func (s *Store) Import(ctx context.Context, d Dump, replace bool) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if replace {
			for _, t := range []string{"action_fields", "actions", "close_friends", "messages", "users"} {
				if _, err := tx.ExecContext(ctx, "DELETE FROM "+t); err != nil {
					return err
				}
			}
		} else {
			var n int
			if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM users").Scan(&n); err != nil {
				return err
			}
			if n > 0 {
				return errors.New("the database is not empty (use -force to replace its data)")
			}
		}
		for _, u := range d.Users {
			if err := insertUser(ctx, tx, u); err != nil {
				return fmt.Errorf("user %s (fb %q, username %q): %w", u.ID, u.FB, u.Username, err)
			}
		}
		for _, m := range d.Messages {
			if err := insertMessage(ctx, tx, m); err != nil {
				return fmt.Errorf("message %s: %w", m.ID, err)
			}
		}
		for _, cf := range d.CloseFriends {
			if _, err := tx.ExecContext(ctx,
				"INSERT OR IGNORE INTO close_friends (user_id, friend_id) VALUES (?, ?)", cf[0], cf[1]); err != nil {
				return fmt.Errorf("close friend %v: %w", cf, err)
			}
		}
		for _, a := range d.Actions {
			if err := insertAction(ctx, tx, a); err != nil {
				return fmt.Errorf("action %s: %w", a.ID, err)
			}
		}
		return nil
	})
}
