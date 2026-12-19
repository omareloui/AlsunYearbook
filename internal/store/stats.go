package store

import (
	"context"
	"sort"
)

type Stats struct {
	TotalUsers      int
	NotRegistered   int
	Roles           map[string]int
	Authorities     map[string]int
	TotalCloseFrnds int
	TopIsCloseFrnd  []UserCount // users most often made a close friend
	TopHasCloseFrnd []UserCount // users with the most close friends
	TotalMessages   int
	Anonymous       int
	Unread          int
	TopReceivers    []UserCount
	TopSenders      []UserCount
}

type UserCount struct {
	User  User
	Count int
}

const topN = 10

// Stats computes the dashboard statistics.
func (s *Store) Stats(ctx context.Context) (Stats, error) {
	st := Stats{
		Roles:       map[string]int{"STUDENT": 0, "PROFESSOR": 0, "SPECIAL_MENTION": 0, "VISITOR": 0},
		Authorities: map[string]int{"ADMIN": 0, "ASSISTANT_ADMIN": 0, "ASSISTANT_TO_ADMIN": 0, "MODERATOR": 0, "USER": 0},
	}
	users, err := s.ListUsers(ctx)
	if err != nil {
		return st, err
	}
	byID := map[string]User{}
	for _, u := range users {
		byID[u.ID] = u
		st.TotalUsers++
		if u.Username == "" {
			st.NotRegistered++
		}
		st.Roles[u.Role]++
		st.Authorities[u.AuthorityRole]++
	}

	err = s.db.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM close_friends),
		(SELECT COUNT(*) FROM messages),
		(SELECT COUNT(*) FROM messages WHERE is_anonymous = 1),
		(SELECT COUNT(*) FROM messages WHERE is_read = 0)`).
		Scan(&st.TotalCloseFrnds, &st.TotalMessages, &st.Anonymous, &st.Unread)
	if err != nil {
		return st, err
	}

	top := func(query string) ([]UserCount, error) {
		rows, err := s.db.QueryContext(ctx, query)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []UserCount
		for rows.Next() {
			var id string
			var n int
			if err := rows.Scan(&id, &n); err != nil {
				return nil, err
			}
			if u, ok := byID[id]; ok {
				out = append(out, UserCount{User: u, Count: n})
			}
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		// Ties keep name order, so the list is stable between loads.
		sort.SliceStable(out, func(i, j int) bool {
			if out[i].Count != out[j].Count {
				return out[i].Count > out[j].Count
			}
			return sortKey(out[i].User) < sortKey(out[j].User)
		})
		if len(out) > topN {
			out = out[:topN]
		}
		return out, nil
	}

	if st.TopIsCloseFrnd, err = top("SELECT friend_id, COUNT(*) FROM close_friends GROUP BY friend_id"); err != nil {
		return st, err
	}
	if st.TopHasCloseFrnd, err = top("SELECT user_id, COUNT(*) FROM close_friends GROUP BY user_id"); err != nil {
		return st, err
	}
	if st.TopReceivers, err = top("SELECT receiver_id, COUNT(*) FROM messages GROUP BY receiver_id"); err != nil {
		return st, err
	}
	if st.TopSenders, err = top("SELECT author_id, COUNT(*) FROM messages GROUP BY author_id"); err != nil {
		return st, err
	}
	return st, nil
}
