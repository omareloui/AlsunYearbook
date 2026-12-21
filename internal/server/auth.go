package server

import (
	"errors"
	"net/http"
	"strings"

	"github.com/omareloui/AlsunYearbook/internal/auth"
	"github.com/omareloui/AlsunYearbook/internal/social"
	"github.com/omareloui/AlsunYearbook/internal/store"
	"github.com/omareloui/AlsunYearbook/web/templates"
)

const minPassword = 8

func (s *Server) landing(w http.ResponseWriter, r *http.Request) {
	if me(r) != nil && !isHTMX(r) {
		// The old app sent signed-in visitors of "/" straight to the yearbook.
		http.Redirect(w, r, "/yearbook", http.StatusSeeOther)
		return
	}
	s.render(w, r, http.StatusOK, templates.LandingPage(s.page(r, "")))
}

func (s *Server) signinPage(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, templates.SignPage(s.page(r, "Signin"), templates.SignForm{}))
}

func (s *Server) signupPage(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, templates.SignPage(s.page(r, "Signup"), templates.SignForm{Up: true}))
}

// signFormError re-renders the sign form with a field error and a toast.
func (s *Server) signFormError(w http.ResponseWriter, r *http.Request, f templates.SignForm, field, msg string) {
	f.Errors = map[string]string{field: msg}
	t := templates.Toast{Type: "error", Message: msg, Duration: 5000}
	if isHTMX(r) {
		trigger(w, t.Type, t.Message, nil)
	}
	p := s.page(r, map[bool]string{true: "Signup", false: "Signin"}[f.Up])
	p.Flash = &t
	s.render(w, r, http.StatusOK, templates.SignPage(p, f))
}

func (s *Server) signin(w http.ResponseWriter, r *http.Request) {
	username := strings.TrimSpace(r.PostFormValue("username"))
	password := r.PostFormValue("password")
	f := templates.SignForm{Username: username}
	ip := clientIP(r)

	if s.limit.Blocked(ip) {
		s.signFormError(w, r, f, "password", "Too many attempts. Try again in a few minutes.")
		return
	}
	if username == "" {
		s.signFormError(w, r, f, "username", "You have to provide a username.")
		return
	}
	u, err := s.store.UserByUsername(r.Context(), username)
	if errors.Is(err, store.ErrNotFound) {
		s.limit.Fail(ip)
		s.signFormError(w, r, f, "username", "Can't find any account with this username.")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if !auth.CheckPassword(u.PasswordHash, password) {
		s.limit.Fail(ip)
		s.signFormError(w, r, f, "password", "Incorrect password.")
		return
	}
	if err := s.auth.SignIn(w, u); err != nil {
		s.serverError(w, r, err)
		return
	}
	s.auth.RecordLogin(r.Context(), u)
	s.redirect(w, r, "/yearbook")
}

// checkFB is the first signup step: the Facebook profile has to be in the yearbook and not
// registered yet.
func (s *Server) checkFB(w http.ResponseWriter, r *http.Request) {
	input := strings.TrimSpace(r.PostFormValue("facebookId"))
	f := templates.SignForm{Up: true, FBInput: input}
	if input == "" {
		s.signFormError(w, r, f, "facebookId", "No facebook link provided.")
		return
	}
	u, ok := s.signupUser(w, r, f, social.FB(input))
	if !ok {
		return
	}
	f.ConfirmedFB = u.FB
	s.render(w, r, http.StatusOK, templates.SignPage(s.page(r, "Signup"), f))
}

// signupUser finds the unregistered user with Facebook id fb, or renders the error.
func (s *Server) signupUser(w http.ResponseWriter, r *http.Request, f templates.SignForm, fb string) (store.User, bool) {
	ip := clientIP(r)
	if s.limit.Blocked(ip) {
		s.signFormError(w, r, f, "facebookId", "Too many attempts. Try again in a few minutes.")
		return store.User{}, false
	}
	u, err := s.store.UserByFB(r.Context(), fb)
	if errors.Is(err, store.ErrNotFound) || fb == "" {
		s.limit.Fail(ip)
		f.ConfirmedFB = ""
		s.signFormError(w, r, f, "facebookId", "This facebook account doesn't exist in the yearbook. You can't signup.")
		return u, false
	}
	if err != nil {
		s.serverError(w, r, err)
		return u, false
	}
	if u.Username != "" || u.PasswordHash != "" {
		f.ConfirmedFB = ""
		s.signFormError(w, r, f, "facebookId", "You are registered already. Try signing in instead.")
		return u, false
	}
	return u, true
}

func (s *Server) signup(w http.ResponseWriter, r *http.Request) {
	fb := r.PostFormValue("fbId")
	username := strings.TrimSpace(r.PostFormValue("username"))
	password := r.PostFormValue("password")
	f := templates.SignForm{Up: true, ConfirmedFB: fb, FBInput: fb, Username: username}

	// Checked again: the hidden field comes from the client.
	u, ok := s.signupUser(w, r, f, fb)
	if !ok {
		return
	}
	if field, msg := validateCredentials(username, password); msg != "" {
		s.signFormError(w, r, f, field, msg)
		return
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if err := s.store.SetCredentials(r.Context(), u.ID, username, hash); errors.Is(err, store.ErrConflict) {
		s.signFormError(w, r, f, "username", "The username already in use. Try another one.")
		return
	} else if err != nil {
		s.serverError(w, r, err)
		return
	}
	u.Username, u.PasswordHash = username, hash
	if err := s.auth.SignIn(w, u); err != nil {
		s.serverError(w, r, err)
		return
	}
	s.auth.RecordLogin(r.Context(), u)
	s.redirect(w, r, "/yearbook")
}

func validateCredentials(username, password string) (field, msg string) {
	switch {
	case username == "":
		return "username", "You have to provide a username."
	case len(username) > 64 || strings.ContainsAny(username, " \t\n"):
		return "username", "The username can't have spaces or be over 64 characters."
	case password == "":
		return "password", "You have to provide a password."
	case len(password) < minPassword:
		return "password", "The password has to be at least 8 characters long."
	case len(password) > auth.MaxPasswordBytes:
		return "password", "The password can't be over 72 characters."
	}
	return "", ""
}

func (s *Server) signout(w http.ResponseWriter, r *http.Request) {
	s.auth.SignOut(w)
	s.redirect(w, r, "/")
}

func (s *Server) profilePage(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, templates.ProfilePage(s.page(r, "Edit Profile"),
		templates.ProfileForm{Username: me(r).Username}))
}

func (s *Server) updateProfile(w http.ResponseWriter, r *http.Request) {
	u := *me(r)
	username := strings.TrimSpace(r.PostFormValue("username"))
	oldPassword, newPassword := r.PostFormValue("oldPassword"), r.PostFormValue("newPassword")
	f := templates.ProfileForm{Username: username}

	fail := func(field, msg string) {
		f.Errors = map[string]string{field: msg}
		if isHTMX(r) {
			trigger(w, "error", msg, nil)
		}
		p := s.page(r, "Edit Profile")
		p.Flash = &templates.Toast{Type: "error", Message: msg, Duration: 5000}
		s.render(w, r, http.StatusOK, templates.ProfilePage(p, f))
	}

	changeUsername := username != "" && username != u.Username
	changePassword := newPassword != "" || oldPassword != ""
	if !changeUsername && !changePassword {
		s.redirectWithToast(w, r, "/yearbook", "success", "Updated profile.")
		return
	}

	hash := u.PasswordHash
	if changePassword {
		if !auth.CheckPassword(u.PasswordHash, oldPassword) {
			fail("oldPassword", "The old password is not correct.")
			return
		}
		if _, msg := validateCredentials("x", newPassword); msg != "" {
			fail("newPassword", msg)
			return
		}
		var err error
		if hash, err = auth.HashPassword(newPassword); err != nil {
			s.serverError(w, r, err)
			return
		}
	}
	if changeUsername {
		if field, msg := validateCredentials(username, "placeholder"); msg != "" {
			fail(field, msg)
			return
		}
	} else {
		username = u.Username
	}

	if err := s.store.SetCredentials(r.Context(), u.ID, username, hash); errors.Is(err, store.ErrConflict) {
		fail("username", "The username already in use. Try another one.")
		return
	} else if err != nil {
		s.serverError(w, r, err)
		return
	}
	// A new password signs out the other sessions; this one gets a fresh token.
	u.Username, u.PasswordHash = username, hash
	if err := s.auth.SignIn(w, u); err != nil {
		s.serverError(w, r, err)
		return
	}
	s.redirectWithToast(w, r, "/yearbook", "success", "Updated profile.")
}
