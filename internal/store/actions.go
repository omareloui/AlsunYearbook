package store

import (
	"context"
	"database/sql"
	"time"
)

// Action is an entry of the dashboard's log: who did what to which user.
type Action struct {
	ID             string
	Action         string
	SignatureID    string
	AffectedUserID string
	Fields         []ActionField
	CreatedAt      time.Time
}

type ActionField struct {
	Field string
	From  string
	To    string
}

func insertAction(ctx context.Context, q querier, a Action) error {
	if a.ID == "" {
		a.ID = NewID()
	}
	if a.CreatedAt.IsZero() {
		a.CreatedAt = time.Now()
	}
	if _, err := q.ExecContext(ctx,
		"INSERT INTO actions (id, action, signature_id, affected_user_id, created_at) VALUES (?,?,?,?,?)",
		a.ID, a.Action, null(a.SignatureID), null(a.AffectedUserID), formatTime(a.CreatedAt)); err != nil {
		return err
	}
	for i, f := range a.Fields {
		if _, err := q.ExecContext(ctx,
			"INSERT INTO action_fields (action_id, pos, field, from_val, to_val) VALUES (?,?,?,?,?)",
			a.ID, i, f.Field, null(f.From), null(f.To)); err != nil {
			return err
		}
	}
	return nil
}

// ListActions returns the action log, newest first.
func (s *Store) ListActions(ctx context.Context) ([]Action, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT id, action, signature_id, affected_user_id, created_at FROM actions ORDER BY created_at DESC, id DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	actions := []Action{}
	index := map[string]int{}
	for rows.Next() {
		var a Action
		var sig, affected sql.NullString
		var created string
		if err := rows.Scan(&a.ID, &a.Action, &sig, &affected, &created); err != nil {
			return nil, err
		}
		a.SignatureID, a.AffectedUserID, a.CreatedAt = sig.String, affected.String, parseTime(created)
		index[a.ID] = len(actions)
		actions = append(actions, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	frows, err := s.db.QueryContext(ctx, "SELECT action_id, field, from_val, to_val FROM action_fields ORDER BY action_id, pos")
	if err != nil {
		return nil, err
	}
	defer frows.Close()
	for frows.Next() {
		var id string
		var f ActionField
		var from, to sql.NullString
		if err := frows.Scan(&id, &f.Field, &from, &to); err != nil {
			return nil, err
		}
		f.From, f.To = from.String, to.String
		if i, ok := index[id]; ok {
			actions[i].Fields = append(actions[i].Fields, f)
		}
	}
	return actions, frows.Err()
}
