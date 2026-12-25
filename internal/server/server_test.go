package server

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/omareloui/AlsunYearbook/internal/auth"
	"github.com/omareloui/AlsunYearbook/internal/config"
	"github.com/omareloui/AlsunYearbook/internal/images"
	"github.com/omareloui/AlsunYearbook/internal/store"
)

type env struct {
	t   *testing.T
	st  *store.Store
	srv *httptest.Server
}

func newEnv(t *testing.T) *env {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	img, err := images.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{Env: "development", JWTSecret: []byte("test-secret-0123456789"), JWTExpiresIn: 3600e9}
	s := New(cfg, st, auth.New(cfg, st), img, slog.New(slog.NewTextHandler(io.Discard, nil)))
	h, err := s.Handler()
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &env{t: t, st: st, srv: srv}
}

// user creates a registered user with password "password123".
func (e *env) user(fb, username, role, authority string) store.User {
	e.t.Helper()
	hash, err := auth.HashPassword("password123")
	if err != nil {
		e.t.Fatal(err)
	}
	u, err := e.st.CreateUser(context.Background(), store.User{
		FirstName: fb, SecondName: "test", Gender: "MALE", Role: role, AuthorityRole: authority,
		FB: fb, IsShown: true, Quote: "q", Thumbnail: "x_thumb.jpg", Image: "x.jpg",
	}, store.Action{Action: "Add"})
	if err != nil {
		e.t.Fatal(err)
	}
	if username != "" {
		if err := e.st.SetCredentials(context.Background(), u.ID, username, hash); err != nil {
			e.t.Fatal(err)
		}
		u.Username, u.PasswordHash = username, hash
	}
	return u
}

func (e *env) client() *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func (e *env) signIn(username string) *http.Client {
	e.t.Helper()
	c := e.client()
	res := e.post(c, "/signin", url.Values{"username": {username}, "password": {"password123"}})
	if res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "/yearbook" {
		e.t.Fatalf("sign in %s: %d %s", username, res.StatusCode, res.Header.Get("Location"))
	}
	return c
}

func (e *env) get(c *http.Client, path string) (*http.Response, string) {
	e.t.Helper()
	res, err := c.Get(e.srv.URL + path)
	if err != nil {
		e.t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	return res, string(b)
}

func (e *env) post(c *http.Client, path string, form url.Values) *http.Response {
	e.t.Helper()
	req, _ := http.NewRequest(http.MethodPost, e.srv.URL+path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := c.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	io.Copy(io.Discard, res.Body)
	res.Body.Close()
	return res
}

func TestAccess(t *testing.T) {
	e := newEnv(t)
	e.user("student", "student", "STUDENT", "USER")
	e.user("visitor", "visitor", "VISITOR", "USER")
	e.user("mod", "mod", "STUDENT", "MODERATOR")

	anon := e.client()
	for _, p := range []string{"/yearbook", "/yearbook/student", "/inbox", "/dashboard", "/images/x.jpg", "/profile/edit"} {
		if res, _ := e.get(anon, p); res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "/" {
			t.Errorf("signed out %s: %d %s", p, res.StatusCode, res.Header.Get("Location"))
		}
	}

	student := e.signIn("student")
	if res, _ := e.get(student, "/dashboard"); res.StatusCode != http.StatusSeeOther {
		t.Errorf("student /dashboard: %d", res.StatusCode)
	}
	if res, _ := e.get(student, "/inbox"); res.StatusCode != http.StatusOK {
		t.Errorf("student /inbox: %d", res.StatusCode)
	}
	if res, _ := e.get(student, "/signin"); res.StatusCode != http.StatusSeeOther {
		t.Errorf("signed-in /signin should redirect: %d", res.StatusCode)
	}

	visitor := e.signIn("visitor")
	if res, _ := e.get(visitor, "/inbox"); res.StatusCode != http.StatusSeeOther {
		t.Errorf("visitor /inbox: %d", res.StatusCode)
	}

	mod := e.signIn("mod")
	if res, _ := e.get(mod, "/dashboard/users"); res.StatusCode != http.StatusOK {
		t.Errorf("mod /dashboard/users: %d", res.StatusCode)
	}
	if res, _ := e.get(mod, "/dashboard/actions"); res.StatusCode != http.StatusSeeOther {
		t.Errorf("mod /dashboard/actions needs assistant to admin: %d", res.StatusCode)
	}
}

// Hashes made by node's bcrypt start with $2b$.
func TestNodeBcryptHash(t *testing.T) {
	e := newEnv(t)
	u := e.user("old", "old", "STUDENT", "USER")
	hash := "$2b$" + strings.TrimPrefix(u.PasswordHash, "$2a$")
	if err := e.st.SetCredentials(context.Background(), u.ID, "old", hash); err != nil {
		t.Fatal(err)
	}
	e.signIn("old")
}

func TestAnonymousMessages(t *testing.T) {
	e := newEnv(t)
	e.user("sender", "sender", "STUDENT", "USER")
	e.user("receiver", "receiver", "STUDENT", "USER")
	sender := e.signIn("sender")
	res := e.post(sender, "/yearbook/receiver/message", url.Values{"message": {"secret hi"}, "anonymous": {"true"}})
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("send: %d", res.StatusCode)
	}

	receiver := e.signIn("receiver")
	_, body := e.get(receiver, "/inbox")
	if !strings.Contains(body, "secret hi") || !strings.Contains(body, "Anonymous") {
		t.Fatal("message missing from the inbox")
	}
	if strings.Contains(body, "Sender") || strings.Contains(body, "/images/x_thumb.jpg") {
		t.Error("the inbox leaks an anonymous author")
	}
	// The inbox marks it read.
	if _, total, _ := e.st.UnreadFrom(context.Background(), mustUser(t, e, "receiver").ID); total != 0 {
		t.Error("still unread")
	}
}

func mustUser(t *testing.T, e *env, fb string) store.User {
	u, err := e.st.UserByFB(context.Background(), fb)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestAuthorityEscalation(t *testing.T) {
	e := newEnv(t)
	e.user("mod", "mod", "STUDENT", "MODERATOR")
	e.user("admin", "admin", "STUDENT", "ADMIN")
	e.user("plain", "plain", "STUDENT", "USER")
	mod := e.signIn("mod")

	form := func(fb, authority string) url.Values {
		return url.Values{"firstName": {fb}, "secondName": {"test"}, "gender": {"MALE"}, "role": {"STUDENT"},
			"authorityRole": {authority}, "facebook": {fb}, "quote": {"q"}}
	}
	e.post(mod, "/dashboard/users/plain/edit", form("plain", "ADMIN"))
	if mustUser(t, e, "plain").AuthorityRole != "USER" {
		t.Error("a moderator made someone admin")
	}
	e.post(mod, "/dashboard/users/mod/edit", form("mod", "ADMIN"))
	if mustUser(t, e, "mod").AuthorityRole != "MODERATOR" {
		t.Error("a moderator promoted themselves")
	}
	e.post(mod, "/dashboard/users/admin/reset", nil)
	if !mustUser(t, e, "admin").IsRegistered() {
		t.Error("a moderator reset an admin")
	}
	e.post(mod, "/dashboard/users/plain/edit", form("plain", "MODERATOR"))
	if mustUser(t, e, "plain").AuthorityRole != "MODERATOR" {
		t.Error("a moderator can give their own rank")
	}
}

func TestResetSignsOut(t *testing.T) {
	e := newEnv(t)
	e.user("admin", "admin", "STUDENT", "ADMIN")
	e.user("target", "target", "STUDENT", "USER")
	target := e.signIn("target")
	admin := e.signIn("admin")
	if res := e.post(admin, "/dashboard/users/target/reset", nil); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("reset: %d", res.StatusCode)
	}
	if res, _ := e.get(target, "/yearbook"); res.StatusCode != http.StatusSeeOther {
		t.Errorf("the reset user's session still works: %d", res.StatusCode)
	}
	// They can sign up again.
	c := e.client()
	res := e.post(c, "/signup", url.Values{"fbId": {"target"}, "username": {"again"}, "password": {"newpassword1"}})
	if res.StatusCode != http.StatusSeeOther {
		t.Errorf("sign up again: %d", res.StatusCode)
	}
	// But nobody can take over a registered account through signup.
	res = e.post(e.client(), "/signup", url.Values{"fbId": {"admin"}, "username": {"thief"}, "password": {"newpassword1"}})
	if res.StatusCode == http.StatusSeeOther || mustUser(t, e, "admin").Username != "admin" {
		t.Error("signup took over a registered account")
	}
}

func TestCrossSiteBlocked(t *testing.T) {
	e := newEnv(t)
	e.user("a", "a", "STUDENT", "USER")
	e.user("b", "b", "STUDENT", "USER")
	c := e.signIn("a")
	req, _ := http.NewRequest(http.MethodPost, e.srv.URL+"/yearbook/b/message", strings.NewReader("message=x"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Errorf("cross-site POST: %d", res.StatusCode)
	}
}

func TestHealthAndServiceWorker(t *testing.T) {
	e := newEnv(t)
	res, body := e.get(e.client(), "/health")
	if res.StatusCode != http.StatusOK || !strings.Contains(body, `"status":"ok"`) {
		t.Errorf("/health: %d %s", res.StatusCode, body)
	}
	if _, body := e.get(e.client(), "/sw.js"); !strings.Contains(body, "unregister") {
		t.Error("/sw.js should unregister the old worker")
	}
	if res, _ := e.get(e.client(), "/"); res.Header.Get("Cache-Control") != "no-store" {
		t.Error("pages must be no-store")
	}
}

func TestLastLoginAndSeen(t *testing.T) {
	e := newEnv(t)
	e.user("mod", "mod", "STUDENT", "MODERATOR")
	e.user("student", "student", "STUDENT", "USER")
	ctx := context.Background()

	if u := mustUser(t, e, "student"); !u.LastLoginAt.IsZero() || !u.LastSeenAt.IsZero() {
		t.Fatalf("times set before signing in: %v %v", u.LastLoginAt, u.LastSeenAt)
	}
	before := time.Now().Add(-time.Second)
	student := e.signIn("student")
	u := mustUser(t, e, "student")
	if u.LastLoginAt.Before(before) || u.LastSeenAt.Before(before) {
		t.Fatalf("sign in not recorded: %v %v", u.LastLoginAt, u.LastSeenAt)
	}

	// Seen is throttled: a fresh one isn't rewritten, a stale one is.
	stale := time.Now().Add(-time.Hour).UTC().Truncate(time.Second)
	if err := e.st.RecordSeen(ctx, u.ID, stale); err != nil {
		t.Fatal(err)
	}
	e.get(student, "/yearbook")
	if got := mustUser(t, e, "student"); got.LastSeenAt.Before(before) || !got.LastLoginAt.Equal(u.LastLoginAt) {
		t.Errorf("stale last seen not refreshed (or login changed): %v %v", got.LastSeenAt, got.LastLoginAt)
	}
	recent := time.Now().Add(-time.Minute).UTC().Truncate(time.Second)
	if err := e.st.RecordSeen(ctx, u.ID, recent); err != nil {
		t.Fatal(err)
	}
	e.get(student, "/yearbook")
	if got := mustUser(t, e, "student"); !got.LastSeenAt.Equal(recent) {
		t.Errorf("last seen rewritten within %v: %v", auth.SeenEvery, got.LastSeenAt)
	}

	// Only the dashboard shows them.
	for _, p := range []string{"/yearbook/student", "/yearbook", "/profile/edit", "/inbox"} {
		if _, body := e.get(student, p); strings.Contains(body, "Last seen") || strings.Contains(body, "Last login") {
			t.Errorf("%s shows the last login/seen", p)
		}
	}
	mod := e.signIn("mod")
	if _, body := e.get(mod, "/dashboard/users/student"); !strings.Contains(body, "Last login: ") ||
		!strings.Contains(body, "Last seen: ") {
		t.Error("the dashboard user page doesn't show the last login/seen")
	}
	if _, body := e.get(mod, "/dashboard/users"); !strings.Contains(body, "Last login just now") ||
		!strings.Contains(body, "</span> · <span") || !strings.Contains(body, "seen just now") {
		t.Error("the dashboard users list doesn't show the last login/seen")
	}
}

func TestUsersFilter(t *testing.T) {
	e := newEnv(t)
	e.user("mod", "mod", "STUDENT", "MODERATOR")
	e.user("prof", "", "PROFESSOR", "USER")
	e.user("stud", "", "STUDENT", "USER")
	mod := e.signIn("mod")

	res, body := e.get(mod, "/dashboard/users?role=PROFESSOR&sort=seen")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status %d", res.StatusCode)
	}
	if !strings.Contains(body, "/dashboard/users/prof") || strings.Contains(body, "/dashboard/users/stud") {
		t.Error("role filter doesn't filter")
	}
	if !strings.Contains(body, "1 of 3 users") || !strings.Contains(body, "Clear filters") {
		t.Error("missing the count or the clear link")
	}
	if !strings.Contains(body, `<option value="seen" selected`) {
		t.Error("the sort select doesn't keep its value")
	}
	if _, body := e.get(mod, "/dashboard/users?role=bogus"); !strings.Contains(body, "3 users") ||
		strings.Contains(body, "Clear filters") {
		t.Error("unknown values should be ignored")
	}
}
