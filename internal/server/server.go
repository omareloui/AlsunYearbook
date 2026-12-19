// Package server wires the HTTP routes: server-rendered pages (templ) driven by htmx.
package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/a-h/templ"

	"github.com/omareloui/AlsunYearbook/internal/auth"
	"github.com/omareloui/AlsunYearbook/internal/config"
	"github.com/omareloui/AlsunYearbook/internal/images"
	"github.com/omareloui/AlsunYearbook/internal/perm"
	"github.com/omareloui/AlsunYearbook/internal/store"
	"github.com/omareloui/AlsunYearbook/web"
	"github.com/omareloui/AlsunYearbook/web/templates"
)

type Server struct {
	cfg    config.Config
	store  *store.Store
	auth   *auth.Auth
	images *images.Dir
	log    *slog.Logger
	limit  *limiter

	// Commit is the git commit the binary was built from, served by /health.
	Commit string
}

func New(cfg config.Config, st *store.Store, a *auth.Auth, img *images.Dir, log *slog.Logger) *Server {
	return &Server{cfg: cfg, store: st, auth: a, images: img, log: log, limit: newLimiter(10, 10*time.Minute)}
}

// Handler returns the root handler with middleware applied. It fails only on an invalid
// trusted origin in the config.
func (s *Server) Handler() (http.Handler, error) {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", s.health)

	// Public.
	mux.HandleFunc("GET /{$}", s.landing)
	mux.HandleFunc("GET /signin", s.guest(s.signinPage))
	mux.HandleFunc("POST /signin", s.guest(s.signin))
	mux.HandleFunc("GET /signup", s.guest(s.signupPage))
	mux.HandleFunc("POST /signup/check-fb", s.guest(s.checkFB))
	mux.HandleFunc("POST /signup", s.guest(s.signup))
	mux.HandleFunc("POST /signout", s.signout)

	// Signed in.
	mux.HandleFunc("GET /yearbook", s.signedIn(s.yearbook))
	mux.HandleFunc("GET /yearbook/{fb}", s.signedIn(s.userPage))
	mux.HandleFunc("POST /yearbook/{fb}/close-friend", s.signedIn(s.closeFriend))
	mux.HandleFunc("POST /yearbook/{fb}/message", s.signedIn(s.sendMessage))
	mux.HandleFunc("GET /profile/edit", s.signedIn(s.profilePage))
	mux.HandleFunc("POST /profile/edit", s.signedIn(s.updateProfile))
	mux.HandleFunc("GET /images/{name}", s.signedIn(s.image))

	// Students and professors.
	mux.HandleFunc("GET /inbox", s.inYearbook(s.inbox))
	mux.HandleFunc("GET /sent-messages", s.inYearbook(s.sent))

	// Dashboard.
	mod := func(h http.HandlerFunc) http.HandlerFunc { return s.authority(perm.Moderator, h) }
	mux.HandleFunc("GET /dashboard", mod(s.dashboard))
	mux.HandleFunc("GET /dashboard/users", mod(s.users))
	mux.HandleFunc("GET /dashboard/users/add", mod(s.addUserPage))
	mux.HandleFunc("POST /dashboard/users/add", mod(s.addUser))
	mux.HandleFunc("GET /dashboard/users/{fb}", mod(s.dashUser))
	mux.HandleFunc("GET /dashboard/users/{fb}/edit", mod(s.editUserPage))
	mux.HandleFunc("POST /dashboard/users/{fb}/edit", mod(s.editUser))
	mux.HandleFunc("POST /dashboard/users/{fb}/toggle-show", mod(s.toggleShow))
	mux.HandleFunc("POST /dashboard/users/{fb}/reset", mod(s.resetUser))
	mux.HandleFunc("GET /dashboard/statistics", mod(s.statistics))
	mux.HandleFunc("GET /dashboard/actions", s.authority(perm.AssistantToAdmin, s.actions))

	// Static.
	mux.Handle("GET /static/", http.StripPrefix("/static/", cacheForever(http.FileServerFS(web.Static))))
	mux.HandleFunc("GET /favicon.ico", s.staticFile("favicon.ico", "image/x-icon"))
	mux.HandleFunc("GET /site.webmanifest", s.staticFile("site.webmanifest", "application/manifest+json"))
	mux.HandleFunc("GET /sw.js", s.serviceWorker)

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { s.notFound(w, r, "Page not found.") })

	csrf, err := s.crossOriginProtection()
	if err != nil {
		return nil, err
	}
	return s.recoverer(s.logRequests(noStore(csrf.Handler(s.auth.Middleware(mux))))), nil
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	status, code := "ok", http.StatusOK
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.store.Ping(ctx); err != nil {
		status, code = "db unavailable", http.StatusServiceUnavailable
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"status": status, "commit": s.Commit})
}

// ---- Access ---------------------------------------------------------------

func me(r *http.Request) *store.User { return auth.UserFrom(r.Context()) }

// guest pages (sign in/up) send signed-in users to the yearbook.
func (s *Server) guest(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if me(r) != nil {
			s.redirect(w, r, "/yearbook")
			return
		}
		h(w, r)
	}
}

func (s *Server) signedIn(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if me(r) == nil {
			s.redirect(w, r, "/")
			return
		}
		h(w, r)
	}
}

func (s *Server) inYearbook(h http.HandlerFunc) http.HandlerFunc {
	return s.signedIn(func(w http.ResponseWriter, r *http.Request) {
		if !perm.InYearbook(me(r).Role) {
			s.redirect(w, r, "/")
			return
		}
		h(w, r)
	})
}

func (s *Server) authority(min string, h http.HandlerFunc) http.HandlerFunc {
	return s.signedIn(func(w http.ResponseWriter, r *http.Request) {
		if !perm.HasAccess(min, me(r).AuthorityRole) {
			if r.Method == http.MethodGet {
				s.redirect(w, r, "/")
			} else {
				s.toastOnly(w, http.StatusForbidden, "error", "You're not allowed.")
			}
			return
		}
		h(w, r)
	})
}

// ---- Responses ------------------------------------------------------------

func isHTMX(r *http.Request) bool { return r.Header.Get("HX-Request") == "true" }

// page builds the layout data for r.
func (s *Server) page(r *http.Request, title string) templates.Page {
	p := templates.Page{Title: title, Me: me(r), Flash: flashFrom(r)}
	if s.cfg.IsProd() {
		p.GAID = s.cfg.GAID
	}
	return p
}

func (s *Server) render(w http.ResponseWriter, r *http.Request, status int, c templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := c.Render(r.Context(), w); err != nil {
		s.log.Error("render", "path", r.URL.Path, "err", err)
	}
}

// redirect sends the browser to url: HX-Redirect for htmx requests, 303 otherwise.
func (s *Server) redirect(w http.ResponseWriter, r *http.Request, url string) {
	if isHTMX(r) {
		w.Header().Set("HX-Redirect", url)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	http.Redirect(w, r, url, http.StatusSeeOther)
}

// redirectWithToast redirects and shows a toast on the next page.
func (s *Server) redirectWithToast(w http.ResponseWriter, r *http.Request, url, typ, msg string) {
	setFlash(w, templates.Toast{Type: typ, Message: msg})
	s.redirect(w, r, url)
}

// trigger adds a toast to an htmx response (it's shown by app.js).
func trigger(w http.ResponseWriter, typ, msg string, extra map[string]any) {
	events := map[string]any{"toast": templates.Toast{Type: typ, Message: msg, Duration: duration(typ)}}
	for k, v := range extra {
		events[k] = v
	}
	b, _ := json.Marshal(events)
	w.Header().Set("HX-Trigger", string(b))
}

// toastOnly answers an htmx request with a toast and no swap.
func (s *Server) toastOnly(w http.ResponseWriter, status int, typ, msg string) {
	trigger(w, typ, msg, nil)
	w.Header().Set("HX-Reswap", "none")
	if status == http.StatusOK || status == http.StatusNoContent {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	// htmx doesn't process the triggers of error statuses unless told; app.js shows
	// the toast from the HX-Trigger header on htmx:responseError.
	http.Error(w, msg, status)
}

func duration(typ string) int {
	if typ == "error" {
		return 5000
	}
	return 0
}

func (s *Server) notFound(w http.ResponseWriter, r *http.Request, msg string) {
	if isHTMX(r) {
		s.toastOnly(w, http.StatusNotFound, "error", msg)
		return
	}
	s.render(w, r, http.StatusNotFound, templates.NotFoundPage(s.page(r, "Not found"), msg))
}

func (s *Server) serverError(w http.ResponseWriter, r *http.Request, err error) {
	s.log.Error("handler error", "method", r.Method, "path", r.URL.Path, "err", err)
	if isHTMX(r) {
		s.toastOnly(w, http.StatusInternalServerError, "error", "Something went wrong. Try again.")
		return
	}
	http.Error(w, "Internal Server Error", http.StatusInternalServerError)
}

// ---- Flash (a toast carried over a redirect) -----------------------------

const flashCookie = "flash"

type flashKey struct{}

func setFlash(w http.ResponseWriter, t templates.Toast) {
	b, _ := json.Marshal(t)
	http.SetCookie(w, &http.Cookie{Name: flashCookie, Value: base64.RawURLEncoding.EncodeToString(b),
		Path: "/", MaxAge: 60, HttpOnly: true, SameSite: http.SameSiteLaxMode})
}

// flash moves the flash cookie into the request context (and clears it) for GET pages.
func flash(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(flashCookie); err == nil && r.Method == http.MethodGet && !isHTMX(r) {
			http.SetCookie(w, &http.Cookie{Name: flashCookie, Path: "/", MaxAge: -1})
			var t templates.Toast
			if b, err := base64.RawURLEncoding.DecodeString(c.Value); err == nil && json.Unmarshal(b, &t) == nil && t.Message != "" {
				r = r.WithContext(context.WithValue(r.Context(), flashKey{}, &t))
			}
		}
		next.ServeHTTP(w, r)
	})
}

func flashFrom(r *http.Request) *templates.Toast {
	t, _ := r.Context().Value(flashKey{}).(*templates.Toast)
	return t
}

// ---- Static ---------------------------------------------------------------

func (s *Server) staticFile(name, contentType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		b, err := web.ReadStatic(name)
		if err != nil {
			s.notFound(w, r, "Page not found.")
			return
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "public, max-age=86400")
		w.Write(b)
	}
}

// serviceWorker replaces the old Nuxt PWA worker (which cached every page) with one that
// clears its caches and unregisters itself.
func (s *Server) serviceWorker(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	fmt.Fprint(w, `self.addEventListener("install", () => self.skipWaiting());
self.addEventListener("activate", event => {
  event.waitUntil((async () => {
    for (const key of await caches.keys()) await caches.delete(key);
    await self.registration.unregister();
    for (const client of await self.clients.matchAll({ type: "window" })) client.navigate(client.url);
  })());
});
`)
}

// image serves a user's picture from IMAGES_DIR (signed-in only, like the yearbook).
func (s *Server) image(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !images.Valid(name) {
		s.notFound(w, r, "Image not found.")
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeFile(w, r, s.images.Path()+"/"+name)
}

// ---- Middleware -----------------------------------------------------------

// crossOriginProtection rejects state-changing requests a browser sends from another site.
// Requests without Sec-Fetch-Site or Origin (curl, scripts) pass.
func (s *Server) crossOriginProtection() (*http.CrossOriginProtection, error) {
	c := http.NewCrossOriginProtection()
	for _, o := range s.cfg.TrustedOrigins {
		if err := c.AddTrustedOrigin(o); err != nil {
			return nil, fmt.Errorf("TRUSTED_ORIGINS: %w", err)
		}
	}
	c.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.log.Warn("cross-origin request blocked", "method", r.Method, "path", r.URL.Path,
			"origin", r.Header.Get("Origin"), "sec-fetch-site", r.Header.Get("Sec-Fetch-Site"))
		http.Error(w, "Cross-site request blocked.", http.StatusForbidden)
	}))
	return c, nil
}

// noStore keeps every dynamic response out of caches: pages depend on the session cookie.
// Static assets and images set their own policy.
func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/static/") && !strings.HasPrefix(r.URL.Path, "/images/") {
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Add("Vary", "Cookie")
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("X-Frame-Options", "DENY")
		flash(next).ServeHTTP(w, r)
	})
}

func cacheForever(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("v") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "public, max-age=3600")
		}
		h.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		// Static files, images and the health checks (every 15s) would drown the rest.
		if strings.HasPrefix(r.URL.Path, "/static/") || strings.HasPrefix(r.URL.Path, "/images/") ||
			(r.URL.Path == "/health" && rec.status == http.StatusOK) {
			return
		}
		s.log.Info("request", "method", r.Method, "path", r.URL.Path, "status", rec.status, "dur", time.Since(start))
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				s.log.Error("panic", "err", v, "path", r.URL.Path)
				http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// clientIP returns the first X-Forwarded-For entry (set by Caddy), falling back to the
// connection address.
func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		ip, _, _ := strings.Cut(xff, ",")
		return strings.TrimSpace(ip)
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// userByFB loads the user of the {fb} path value; it writes the 404 itself.
func (s *Server) userByFB(w http.ResponseWriter, r *http.Request) (store.User, bool) {
	u, err := s.store.UserByFB(r.Context(), r.PathValue("fb"))
	if errors.Is(err, store.ErrNotFound) {
		s.notFound(w, r, "Can't find the user.")
		return u, false
	}
	if err != nil {
		s.serverError(w, r, err)
		return u, false
	}
	return u, true
}

