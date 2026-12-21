// Package auth handles passwords (bcrypt), the session JWT cookie and the signed-in user in
// the request context.
package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"github.com/omareloui/AlsunYearbook/internal/config"
	"github.com/omareloui/AlsunYearbook/internal/store"
)

// cost for new hashes. The imported ones (cost 14, from node's bcrypt) keep working.
const cost = 12

// MaxPasswordBytes is bcrypt's limit.
const MaxPasswordBytes = 72

var ErrPasswordTooLong = errors.New("password too long")

// HashPassword returns the bcrypt hash of password.
func HashPassword(password string) (string, error) {
	if len(password) > MaxPasswordBytes {
		return "", ErrPasswordTooLong
	}
	h, err := bcrypt.GenerateFromPassword([]byte(password), cost)
	return string(h), err
}

// CheckPassword reports whether password matches hash. Like node's bcrypt, only the first 72
// bytes count.
func CheckPassword(hash, password string) bool {
	if hash == "" {
		return false
	}
	if len(password) > MaxPasswordBytes {
		password = password[:MaxPasswordBytes]
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

type claims struct {
	// PV ties the token to the current password: changing or resetting it signs out every
	// session.
	PV string `json:"pv"`
	jwt.RegisteredClaims
}

type Auth struct {
	store     *store.Store
	secret    []byte
	expiresIn time.Duration
	secure    bool
}

func New(cfg config.Config, st *store.Store) *Auth {
	return &Auth{store: st, secret: cfg.JWTSecret, expiresIn: cfg.JWTExpiresIn, secure: cfg.IsProd()}
}

func passwordVersion(hash string) string {
	sum := sha256.Sum256([]byte(hash))
	return hex.EncodeToString(sum[:8])
}

// NewToken issues a session token for u.
func (a *Auth) NewToken(u store.User) (string, error) {
	now := time.Now()
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims{
		PV: passwordVersion(u.PasswordHash),
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   u.ID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(a.expiresIn)),
		},
	}).SignedString(a.secret)
}

// SignIn sets the session cookie for u.
func (a *Auth) SignIn(w http.ResponseWriter, u store.User) error {
	token, err := a.NewToken(u)
	if err != nil {
		return err
	}
	a.setCookie(w, token, int(a.expiresIn/time.Second))
	return nil
}

// SignOut clears the session cookie.
func (a *Auth) SignOut(w http.ResponseWriter) { a.setCookie(w, "", -1) }

func (a *Auth) setCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     config.SessionCookie,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   a.secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// userFromToken returns the registered user a valid token belongs to.
func (a *Auth) userFromToken(ctx context.Context, token string) (store.User, bool) {
	var c claims
	t, err := jwt.ParseWithClaims(token, &c, func(*jwt.Token) (any, error) { return a.secret, nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired())
	if err != nil || !t.Valid || c.Subject == "" {
		return store.User{}, false
	}
	u, err := a.store.UserByID(ctx, c.Subject)
	if err != nil || !u.IsRegistered() || c.PV != passwordVersion(u.PasswordHash) {
		return store.User{}, false
	}
	return u, true
}

type ctxKey struct{}

// SeenEvery throttles the last seen updates: a signed-in request writes last_seen_at only when
// the stored one is older than this.
const SeenEvery = 5 * time.Minute

// RecordLogin stores a successful sign in (or sign up) of u.
func (a *Auth) RecordLogin(ctx context.Context, u store.User) {
	if err := a.store.RecordLogin(ctx, u.ID, time.Now()); err != nil {
		slog.Error("record login", "user", u.ID, "err", err)
	}
}

func (a *Auth) recordSeen(ctx context.Context, u *store.User) {
	now := time.Now()
	if now.Sub(u.LastSeenAt) < SeenEvery {
		return
	}
	if err := a.store.RecordSeen(ctx, u.ID, now); err != nil {
		slog.Error("record seen", "user", u.ID, "err", err)
		return
	}
	u.LastSeenAt = now
}

// Middleware puts the signed-in user (loaded fresh from the database, so role changes apply
// at once) in the request context. An invalid session cookie is cleared.
func (a *Auth) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(config.SessionCookie); err == nil && c.Value != "" {
			if u, ok := a.userFromToken(r.Context(), c.Value); ok {
				a.recordSeen(r.Context(), &u)
				r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, &u))
			} else {
				a.SignOut(w)
			}
		}
		next.ServeHTTP(w, r)
	})
}

// UserFrom returns the signed-in user, or nil.
func UserFrom(ctx context.Context) *store.User {
	u, _ := ctx.Value(ctxKey{}).(*store.User)
	return u
}

// WithUser returns ctx carrying u (for tests and handlers that sign a user in).
func WithUser(ctx context.Context, u *store.User) context.Context {
	return context.WithValue(ctx, ctxKey{}, u)
}
