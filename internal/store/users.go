package store

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"strings"
	"time"
)

type User struct {
	ID            string
	Username      string
	PasswordHash  string
	FirstName     string
	SecondName    string
	ThirdName     string
	Nickname      string
	Gender        string // MALE | FEMALE
	Role          string // STUDENT | PROFESSOR | SPECIAL_MENTION | VISITOR
	AuthorityRole string // ADMIN | ASSISTANT_ADMIN | ASSISTANT_TO_ADMIN | MODERATOR | USER
	FB            string
	IG            string
	TWT           string
	YT            string
	CurrentJob    string
	Quote         string
	Image         string // file name in IMAGES_DIR
	Thumbnail     string // file name in IMAGES_DIR
	IsShown       bool
	CreatedAt     time.Time
	// LastLoginAt and LastSeenAt are zero when unknown (never signed in since tracking began).
	// Dashboard only.
	LastLoginAt time.Time
	LastSeenAt  time.Time
}

// IsRegistered reports whether the user has signed up (has credentials).
func (u User) IsRegistered() bool { return u.Username != "" && u.PasswordHash != "" }

const userColumns = `id, username, password_hash, first_name, second_name, third_name, nickname,
	gender, role, authority_role, fb, ig, twt, yt, current_job, quote, image, thumbnail,
	is_shown, created_at`

// selectUserColumns are userColumns plus the ones only the store itself writes.
const selectUserColumns = userColumns + `, last_login_at, last_seen_at`

type scanner interface{ Scan(dest ...any) error }

func scanUser(sc scanner) (User, error) {
	var (
		u                                                  User
		username, hash, third, nick, ig, twt, yt, job, quo sql.NullString
		image, thumb, lastLogin, lastSeen                  sql.NullString
		created                                            string
	)
	err := sc.Scan(&u.ID, &username, &hash, &u.FirstName, &u.SecondName, &third, &nick,
		&u.Gender, &u.Role, &u.AuthorityRole, &u.FB, &ig, &twt, &yt, &job, &quo, &image, &thumb,
		&u.IsShown, &created, &lastLogin, &lastSeen)
	if err != nil {
		return u, err
	}
	u.Username, u.PasswordHash, u.ThirdName, u.Nickname = username.String, hash.String, third.String, nick.String
	u.IG, u.TWT, u.YT, u.CurrentJob, u.Quote = ig.String, twt.String, yt.String, job.String, quo.String
	u.Image, u.Thumbnail = image.String, thumb.String
	u.CreatedAt = parseTime(created)
	if lastLogin.Valid {
		u.LastLoginAt = parseTime(lastLogin.String)
	}
	if lastSeen.Valid {
		u.LastSeenAt = parseTime(lastSeen.String)
	}
	return u, nil
}

func (s *Store) queryUsers(ctx context.Context, q querier, where string, args ...any) ([]User, error) {
	rows, err := q.QueryContext(ctx, "SELECT "+selectUserColumns+" FROM users "+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	users := []User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

func (s *Store) queryUser(ctx context.Context, where string, args ...any) (User, error) {
	u, err := scanUser(s.db.QueryRowContext(ctx, "SELECT "+selectUserColumns+" FROM users "+where, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return u, ErrNotFound
	}
	return u, err
}

// SortUsers sorts by lowercase full name (first second third), like the old useSortUsers.
func SortUsers(users []User) {
	sort.SliceStable(users, func(i, j int) bool {
		return sortKey(users[i]) < sortKey(users[j])
	})
}

func sortKey(u User) string {
	return strings.ToLower(strings.Join([]string{u.FirstName, u.SecondName, u.ThirdName}, " "))
}

// ListUsers returns every user sorted by name.
func (s *Store) ListUsers(ctx context.Context) ([]User, error) {
	users, err := s.queryUsers(ctx, s.db, "")
	SortUsers(users)
	return users, err
}

// ListShown returns the users of a role shown in the yearbook, sorted by name.
func (s *Store) ListShown(ctx context.Context, role string) ([]User, error) {
	users, err := s.queryUsers(ctx, s.db, "WHERE is_shown = 1 AND role = ?", role)
	SortUsers(users)
	return users, err
}

// UsersByIDs returns the users with the given ids, keyed by id.
func (s *Store) UsersByIDs(ctx context.Context, ids []string) (map[string]User, error) {
	out := map[string]User{}
	seen := map[string]bool{}
	var args []any
	for _, id := range ids {
		if id != "" && !seen[id] {
			seen[id] = true
			args = append(args, id)
		}
	}
	for len(args) > 0 {
		n := min(len(args), 500)
		users, err := s.queryUsers(ctx, s.db, "WHERE id IN ("+placeholders(n)+")", args[:n]...)
		if err != nil {
			return nil, err
		}
		for _, u := range users {
			out[u.ID] = u
		}
		args = args[n:]
	}
	return out, nil
}

func (s *Store) UserByID(ctx context.Context, id string) (User, error) {
	return s.queryUser(ctx, "WHERE id = ?", id)
}

// UserByFB finds a user by Facebook id, case-insensitively.
func (s *Store) UserByFB(ctx context.Context, fb string) (User, error) {
	return s.queryUser(ctx, "WHERE fb = ? COLLATE NOCASE", fb)
}

// UserByUsername finds a user by username, case-insensitively.
func (s *Store) UserByUsername(ctx context.Context, username string) (User, error) {
	return s.queryUser(ctx, "WHERE username = ? COLLATE NOCASE", username)
}

// SocialTaken reports whether another user (not excludeID) has value in column
// (fb, ig, twt or yt), case-insensitively.
func (s *Store) SocialTaken(ctx context.Context, column, value, excludeID string) (bool, error) {
	switch column {
	case "fb", "ig", "twt", "yt":
	default:
		return false, errors.New("store: bad social column " + column)
	}
	if value == "" {
		return false, nil
	}
	var n int
	err := s.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM users WHERE "+column+" = ? COLLATE NOCASE AND id <> ?", value, excludeID).Scan(&n)
	return n > 0, err
}

func insertUser(ctx context.Context, q querier, u User) error {
	_, err := q.ExecContext(ctx, `INSERT INTO users (`+userColumns+`)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		u.ID, null(u.Username), null(u.PasswordHash), u.FirstName, u.SecondName, null(u.ThirdName),
		null(u.Nickname), u.Gender, u.Role, u.AuthorityRole, u.FB, null(u.IG), null(u.TWT), null(u.YT),
		null(u.CurrentJob), null(u.Quote), null(u.Image), null(u.Thumbnail), u.IsShown, formatTime(u.CreatedAt))
	if isUnique(err) {
		return ErrConflict
	}
	return err
}

func updateUser(ctx context.Context, q querier, u User) error {
	res, err := q.ExecContext(ctx, `UPDATE users SET first_name = ?, second_name = ?, third_name = ?,
		nickname = ?, gender = ?, role = ?, authority_role = ?, fb = ?, ig = ?, twt = ?, yt = ?,
		current_job = ?, quote = ?, image = ?, thumbnail = ?, is_shown = ? WHERE id = ?`,
		u.FirstName, u.SecondName, null(u.ThirdName), null(u.Nickname), u.Gender, u.Role, u.AuthorityRole,
		u.FB, null(u.IG), null(u.TWT), null(u.YT), null(u.CurrentJob), null(u.Quote), null(u.Image),
		null(u.Thumbnail), u.IsShown, u.ID)
	if isUnique(err) {
		return ErrConflict
	}
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// CreateUser inserts u (its ID and CreatedAt are filled in when empty) and logs the action.
func (s *Store) CreateUser(ctx context.Context, u User, a Action) (User, error) {
	if u.ID == "" {
		u.ID = NewID()
	}
	if u.CreatedAt.IsZero() {
		u.CreatedAt = time.Now()
	}
	a.AffectedUserID = u.ID
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if err := insertUser(ctx, tx, u); err != nil {
			return err
		}
		return insertAction(ctx, tx, a)
	})
	return u, err
}

// UpdateUser saves the profile fields of u (not its credentials) and logs the action.
func (s *Store) UpdateUser(ctx context.Context, u User, a Action) error {
	a.AffectedUserID = u.ID
	return s.tx(ctx, func(tx *sql.Tx) error {
		if err := updateUser(ctx, tx, u); err != nil {
			return err
		}
		return insertAction(ctx, tx, a)
	})
}

// SetShown sets whether the user is shown in the yearbook and logs the action.
func (s *Store) SetShown(ctx context.Context, id string, shown bool, a Action) error {
	a.AffectedUserID = id
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "UPDATE users SET is_shown = ? WHERE id = ?", shown, id); err != nil {
			return err
		}
		return insertAction(ctx, tx, a)
	})
}

// ResetCredentials removes the user's username and password (they can sign up again) and
// logs the action.
func (s *Store) ResetCredentials(ctx context.Context, id string, a Action) error {
	a.AffectedUserID = id
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			"UPDATE users SET username = NULL, password_hash = NULL WHERE id = ?", id); err != nil {
			return err
		}
		return insertAction(ctx, tx, a)
	})
}

// SetCredentials sets the username and password hash. It returns ErrConflict when the
// username is taken.
func (s *Store) SetCredentials(ctx context.Context, id, username, hash string) error {
	_, err := s.db.ExecContext(ctx,
		"UPDATE users SET username = ?, password_hash = ? WHERE id = ?", null(username), null(hash), id)
	if isUnique(err) {
		return ErrConflict
	}
	return err
}

// RecordLogin sets the user's last login (and last seen) time.
func (s *Store) RecordLogin(ctx context.Context, id string, at time.Time) error {
	_, err := s.db.ExecContext(ctx,
		"UPDATE users SET last_login_at = ?, last_seen_at = ? WHERE id = ?", formatTime(at), formatTime(at), id)
	return err
}

// RecordSeen sets the user's last seen time.
func (s *Store) RecordSeen(ctx context.Context, id string, at time.Time) error {
	_, err := s.db.ExecContext(ctx, "UPDATE users SET last_seen_at = ? WHERE id = ?", formatTime(at), id)
	return err
}
