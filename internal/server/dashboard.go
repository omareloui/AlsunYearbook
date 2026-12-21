package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/omareloui/AlsunYearbook/internal/images"
	"github.com/omareloui/AlsunYearbook/internal/perm"
	"github.com/omareloui/AlsunYearbook/internal/social"
	"github.com/omareloui/AlsunYearbook/internal/store"
	"github.com/omareloui/AlsunYearbook/web/templates"
)

func (s *Server) dashboard(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, templates.DashboardPage(s.page(r, "Dashboard")))
}

func (s *Server) users(w http.ResponseWriter, r *http.Request) {
	users, err := s.store.ListUsers(r.Context())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	s.render(w, r, http.StatusOK, templates.UsersPage(s.page(r, "Users | Dashboard"), perm.Search(users, q), q))
}

func (s *Server) dashUser(w http.ResponseWriter, r *http.Request) {
	u, ok := s.userByFB(w, r)
	if !ok {
		return
	}
	d, err := s.dashUserData(r.Context(), u)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, templates.DashUserPage(s.page(r, perm.FullName(u, true)+" | Dashboard"), d))
}

func (s *Server) dashUserData(ctx context.Context, u store.User) (templates.DashUserData, error) {
	d := templates.DashUserData{User: u, Now: time.Now()}
	all, err := s.store.ListUsers(ctx)
	if err != nil {
		return d, err
	}
	d.Prev, d.Next = neighbors(all, u.ID)
	d.Activity, err = s.store.UserActivity(ctx, u.ID)
	return d, err
}

// afterUserAction re-renders what a dashboard button (toggle show, reset) swaps: the user's
// card in the list, or the user's page.
func (s *Server) afterUserAction(w http.ResponseWriter, r *http.Request, fb, msg string) {
	u, err := s.store.UserByFB(r.Context(), fb)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if !isHTMX(r) {
		s.redirectWithToast(w, r, "/dashboard/users/"+u.FB, "success", msg)
		return
	}
	trigger(w, "success", msg, nil)
	if r.PostFormValue("view") == "card" {
		s.render(w, r, http.StatusOK, templates.UserCard(u))
		return
	}
	d, err := s.dashUserData(r.Context(), u)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, templates.DashUserPage(s.page(r, ""), d))
}

func (s *Server) toggleShow(w http.ResponseWriter, r *http.Request) {
	u, ok := s.userByFB(w, r)
	if !ok {
		return
	}
	if !perm.InYearbook(u.Role) {
		s.toastOnly(w, http.StatusBadRequest, "error", "Can't toggle show a user who isn't in the yearbook.")
		return
	}
	verb := map[bool]string{true: "Show", false: "Hide"}[!u.IsShown]
	if err := s.store.SetShown(r.Context(), u.ID, !u.IsShown, s.action(r, verb+" "+fullName3(u)+".")); err != nil {
		s.serverError(w, r, err)
		return
	}
	state := map[bool]string{true: "shown", false: "hidden"}[!u.IsShown]
	s.afterUserAction(w, r, u.FB, fmt.Sprintf("Updated %s show state to %s.", perm.Capitalize(u.FirstName), state))
}

func (s *Server) resetUser(w http.ResponseWriter, r *http.Request) {
	u, ok := s.userByFB(w, r)
	if !ok {
		return
	}
	if u.ID == me(r).ID {
		s.toastOnly(w, http.StatusBadRequest, "error", "You can't reset yourself.")
		return
	}
	if perm.Power(u.AuthorityRole) > perm.Power(me(r).AuthorityRole) {
		s.toastOnly(w, http.StatusForbidden, "error", "You can't reset an admin above your rank.")
		return
	}
	if err := s.store.ResetCredentials(r.Context(), u.ID, s.action(r, "Reset "+fullName3(u)+".")); err != nil {
		s.serverError(w, r, err)
		return
	}
	s.afterUserAction(w, r, u.FB, "Reset "+perm.Capitalize(u.FirstName)+".")
}

func (s *Server) action(r *http.Request, text string) store.Action {
	return store.Action{Action: text, SignatureID: me(r).ID}
}

// fullName3 is how the old action log named users: "first second third" as typed.
func fullName3(u store.User) string {
	return strings.TrimSpace(u.FirstName + " " + u.SecondName + " " + u.ThirdName)
}

func (s *Server) actions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	acts, err := s.store.ListActions(ctx)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	var ids []string
	for _, a := range acts {
		ids = append(ids, a.SignatureID, a.AffectedUserID)
	}
	users, err := s.store.UsersByIDs(ctx, ids)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	views := make([]templates.ActionView, len(acts))
	for i, a := range acts {
		views[i].Action = a
		if u, ok := users[a.SignatureID]; ok {
			views[i].Signature = &u
		}
		if u, ok := users[a.AffectedUserID]; ok {
			views[i].Affected = &u
		}
	}
	s.render(w, r, http.StatusOK, templates.ActionsPage(s.page(r, "Actions | Dashboard"), views))
}

func (s *Server) statistics(w http.ResponseWriter, r *http.Request) {
	st, err := s.store.Stats(r.Context())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	charts := templates.ChartData{
		Registrations: []int{st.TotalUsers - st.NotRegistered, st.NotRegistered},
		Roles:         []int{st.Roles[perm.Student], st.Roles[perm.Professor], st.Roles[perm.SpecialMention], st.Roles[perm.Visitor]},
		Authorities: []int{st.Authorities[perm.Admin], st.Authorities[perm.AssistantAdmin],
			st.Authorities[perm.AssistantToAdmin], st.Authorities[perm.Moderator], st.Authorities[perm.User]},
	}
	s.render(w, r, http.StatusOK, templates.StatisticsPage(s.page(r, "Statistics | Dashboard"), st, charts))
}

// ---- Add / edit -----------------------------------------------------------

func (s *Server) addUserPage(w http.ResponseWriter, r *http.Request) {
	f := templates.UserForm{Gender: perm.Female, Role: perm.Student, AuthorityRole: perm.User}
	s.render(w, r, http.StatusOK, templates.AddUserPage(s.page(r, "Add User | Dashboard"), f))
}

func (s *Server) editUserPage(w http.ResponseWriter, r *http.Request) {
	u, ok := s.userByFB(w, r)
	if !ok {
		return
	}
	f := formFromUser(u)
	s.render(w, r, http.StatusOK, templates.EditUserPage(s.page(r, "Edit "+perm.FullName(u, false)+" | Dashboard"), f))
}

func formFromUser(u store.User) templates.UserForm {
	return templates.UserForm{
		Editing:   &u,
		FirstName: u.FirstName, SecondName: u.SecondName, ThirdName: u.ThirdName, Nickname: u.Nickname,
		Gender: u.Gender, Role: u.Role, AuthorityRole: u.AuthorityRole,
		FB: u.FB, IG: u.IG, TWT: u.TWT, YT: u.YT,
		Quote: u.Quote, CurrentJob: u.CurrentJob,
	}
}

func (s *Server) addUser(w http.ResponseWriter, r *http.Request) {
	s.saveUser(w, r, nil)
}

func (s *Server) editUser(w http.ResponseWriter, r *http.Request) {
	u, ok := s.userByFB(w, r)
	if !ok {
		return
	}
	s.saveUser(w, r, &u)
}

// formError is a validation error on one field of the user form.
type formError struct{ field, msg string }

func (e formError) Error() string { return e.msg }

func (s *Server) saveUser(w http.ResponseWriter, r *http.Request, old *store.User) {
	r.Body = http.MaxBytesReader(w, r.Body, images.MaxUpload+1<<20)
	if err := r.ParseMultipartForm(8 << 20); err != nil && !errors.Is(err, http.ErrNotMultipart) {
		s.toastOnly(w, http.StatusBadRequest, "error", "The image is too large.")
		return
	}
	v := func(k string) string { return strings.TrimSpace(r.FormValue(k)) }
	f := templates.UserForm{
		Editing:   old,
		FirstName: v("firstName"), SecondName: v("secondName"), ThirdName: v("thirdName"), Nickname: v("nickname"),
		Gender: v("gender"), Role: v("role"), AuthorityRole: v("authorityRole"),
		FB: v("facebook"), IG: v("instagram"), TWT: v("twitter"), YT: v("youtube"),
		Quote: v("quote"), CurrentJob: v("job"),
	}

	fail := func(e formError) {
		f.Errors = map[string]string{e.field: e.msg}
		if isHTMX(r) {
			trigger(w, "error", e.msg, nil)
		}
		p := s.page(r, "Dashboard")
		p.Flash = &templates.Toast{Type: "error", Message: e.msg, Duration: 5000}
		if old != nil {
			s.render(w, r, http.StatusOK, templates.EditUserPage(p, f))
		} else {
			s.render(w, r, http.StatusOK, templates.AddUserPage(p, f))
		}
	}

	u, err := s.userFromForm(r.Context(), me(r), old, f)
	var fe formError
	if errors.As(err, &fe) {
		fail(fe)
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}

	// The image, last: only once everything else is valid.
	var newImage, newThumb string
	file, _, ferr := r.FormFile("image")
	if ferr == nil {
		defer file.Close()
	}
	if perm.InYearbook(u.Role) && ferr == nil {
		if newImage, newThumb, err = s.images.Save(file); err != nil {
			fail(formError{"image", err.Error()})
			return
		}
		u.Image, u.Thumbnail = newImage, newThumb
	} else if perm.InYearbook(u.Role) && u.Thumbnail == "" {
		fail(formError{"image", "The image must be provided for the user."})
		return
	}

	ctx := r.Context()
	if old == nil {
		u, err = s.store.CreateUser(ctx, u, s.action(r, "Add "+fullName3(u)+"."))
	} else {
		fields := changedFields(*old, u)
		if len(fields) == 0 {
			s.redirectWithToast(w, r, "/dashboard/users/"+u.FB, "success", "Edited "+u.FirstName+" successfully.")
			return
		}
		a := s.action(r, "Edit "+fullName3(u)+".")
		a.Fields = fields
		err = s.store.UpdateUser(ctx, u, a)
	}
	if errors.Is(err, store.ErrConflict) {
		s.images.Remove(newImage, newThumb)
		fail(formError{"facebook", "This Facebook, Instagram, Twitter or YouTube link is already in use."})
		return
	}
	if err != nil {
		s.images.Remove(newImage, newThumb)
		s.serverError(w, r, err)
		return
	}
	// Old pictures that were replaced (or dropped for a non-yearbook role).
	if old != nil {
		if old.Image != u.Image {
			s.images.Remove(old.Image)
		}
		if old.Thumbnail != u.Thumbnail {
			s.images.Remove(old.Thumbnail)
		}
	}
	verb := map[bool]string{true: "Added", false: "Edited"}[old == nil]
	s.redirectWithToast(w, r, "/dashboard/users/"+u.FB, "success", verb+" "+u.FirstName+" successfully.")
}

// userFromForm validates the form (ported from the old populateUser / validateCreatingUser
// / couldUpdateAuthority) and returns the user to save, without its new image.
func (s *Server) userFromForm(ctx context.Context, actor *store.User, old *store.User, f templates.UserForm) (store.User, error) {
	var u store.User
	if old != nil {
		u = *old
	} else {
		u.AuthorityRole = perm.User
	}
	u.FirstName, u.SecondName, u.ThirdName, u.Nickname = f.FirstName, f.SecondName, f.ThirdName, f.Nickname
	u.Gender, u.Role = f.Gender, f.Role
	u.FB, u.IG, u.TWT, u.YT = social.FB(f.FB), social.IG(f.IG), social.TWT(f.TWT), social.YT(f.YT)
	u.Quote, u.CurrentJob = f.Quote, f.CurrentJob

	if u.FirstName == "" {
		return u, formError{"firstName", "First name must be provided."}
	}
	if u.SecondName == "" {
		return u, formError{"secondName", "Second name must be provided."}
	}
	if !perm.ValidGender(u.Gender) {
		return u, formError{"gender", "Invalid gender value."}
	}
	if !perm.ValidRole(u.Role) {
		return u, formError{"role", "Invalid role value."}
	}
	if u.FB == "" {
		return u, formError{"facebook", "Please, enter a valid Facebook profile link."}
	}

	if old != nil {
		newAuth := f.AuthorityRole
		if newAuth == "" {
			newAuth = old.AuthorityRole
		}
		if !perm.ValidAuthority(newAuth) {
			return u, formError{"authorityRole", "Invalid authority role value."}
		}
		if msg := perm.CanSetAuthority(actor.ID, actor.AuthorityRole, old.ID, old.AuthorityRole, newAuth); msg != "" {
			return u, formError{"authorityRole", msg}
		}
		if perm.Power(old.AuthorityRole) > perm.Power(actor.AuthorityRole) {
			return u, formError{"authorityRole", "You can't edit an admin above your rank."}
		}
		u.AuthorityRole = newAuth
	}

	if perm.InYearbook(u.Role) {
		if u.Quote == "" {
			return u, formError{"quote", "You must provide a quote."}
		}
		if old == nil || !perm.InYearbook(old.Role) {
			// A new yearbook page starts shown (the old populateIsShown).
			u.IsShown = true
		}
	} else {
		u.IG, u.TWT, u.YT, u.Quote, u.CurrentJob, u.Image, u.Thumbnail = "", "", "", "", "", "", ""
		u.IsShown = false
	}

	excludeID := ""
	if old != nil {
		excludeID = old.ID
	}
	for _, c := range []struct{ col, field, name, value string }{
		{"fb", "facebook", "Facebook", u.FB},
		{"ig", "instagram", "Instagram", u.IG},
		{"twt", "twitter", "Twitter", u.TWT},
		{"yt", "youtube", "YouTube", u.YT},
	} {
		taken, err := s.store.SocialTaken(ctx, c.col, c.value, excludeID)
		if err != nil {
			return u, err
		}
		if taken {
			return u, formError{c.field, "This " + c.name + " link is already in use."}
		}
	}
	return u, nil
}

// changedFields lists what an edit changed, like the old compareDocuments.
func changedFields(a, b store.User) []store.ActionField {
	var out []store.ActionField
	add := func(field, from, to string) {
		if from != to {
			out = append(out, store.ActionField{Field: field, From: from, To: to})
		}
	}
	add("name.first", a.FirstName, b.FirstName)
	add("name.second", a.SecondName, b.SecondName)
	add("name.third", a.ThirdName, b.ThirdName)
	add("name.nickname", a.Nickname, b.Nickname)
	add("image.original", a.Image, b.Image)
	add("image.thumbnail", a.Thumbnail, b.Thumbnail)
	add("socialMedia.fb", a.FB, b.FB)
	add("socialMedia.ig", a.IG, b.IG)
	add("socialMedia.twt", a.TWT, b.TWT)
	add("socialMedia.yt", a.YT, b.YT)
	add("authorityRole", a.AuthorityRole, b.AuthorityRole)
	add("role", a.Role, b.Role)
	add("gender", a.Gender, b.Gender)
	add("currentJob", a.CurrentJob, b.CurrentJob)
	add("quote", a.Quote, b.Quote)
	return out
}
