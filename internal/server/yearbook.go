package server

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/omareloui/AlsunYearbook/internal/markdown"
	"github.com/omareloui/AlsunYearbook/internal/perm"
	"github.com/omareloui/AlsunYearbook/internal/store"
	"github.com/omareloui/AlsunYearbook/web/templates"
)

const maxMessage = 10_000

func (s *Server) yearbook(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	m := me(r)
	section := perm.SectionOf(r.URL.Query().Get("section"))
	query := strings.TrimSpace(r.URL.Query().Get("q"))

	users, err := s.store.ListShown(ctx, section.Role)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	friends, err := s.store.CloseFriendIDs(ctx, m.ID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	d := templates.YearbookData{Section: section, Query: query, CloseFriends: friends, No: map[string]int{}}
	for i, u := range users {
		d.No[u.ID] = i + 1
	}
	if perm.InYearbook(m.Role) {
		if d.UnreadFrom, d.UnreadTotal, err = s.store.UnreadFrom(ctx, m.ID); err != nil {
			s.serverError(w, r, err)
			return
		}
	}

	if query != "" {
		d.Users = perm.Search(users, query)
	} else if section.Role == perm.Student {
		// Close friends first, both groups by name.
		var first, rest []store.User
		for _, u := range users {
			if friends[u.ID] {
				first = append(first, u)
			} else {
				rest = append(rest, u)
			}
		}
		d.Users = append(first, rest...)
	} else {
		d.Users = users
	}
	s.render(w, r, http.StatusOK, templates.YearbookPage(s.page(r, "Alsun Yearbook"), d))
}

// shownUser loads the {fb} user if they are shown in the yearbook.
func (s *Server) shownUser(w http.ResponseWriter, r *http.Request) (store.User, bool) {
	u, ok := s.userByFB(w, r)
	if !ok {
		return u, false
	}
	if !u.IsShown || !perm.InYearbook(u.Role) {
		s.notFound(w, r, "Can't find the user.")
		return u, false
	}
	return u, true
}

func (s *Server) userPage(w http.ResponseWriter, r *http.Request) {
	u, ok := s.shownUser(w, r)
	if !ok {
		return
	}
	d, err := s.userPageData(r, u)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, templates.UserPage(s.page(r, perm.FullName(u, false)+" Yearbook's Page"), d))
}

func (s *Server) userPageData(r *http.Request, u store.User) (templates.UserPageData, error) {
	d := templates.UserPageData{User: u}
	section, err := s.store.ListShown(r.Context(), u.Role)
	if err != nil {
		return d, err
	}
	d.Prev, d.Next = neighbors(section, u.ID)
	d.No = position(section, u.ID)
	friends, err := s.store.CloseFriendIDs(r.Context(), me(r).ID)
	if err != nil {
		return d, err
	}
	d.CloseFriend = friends[u.ID]
	return d, nil
}

// position is id's 1-based place in users (its Nº on the yearbook page), 0 when missing.
func position(users []store.User, id string) int {
	for i, u := range users {
		if u.ID == id {
			return i + 1
		}
	}
	return 0
}

// neighbors returns the users before and after id, wrapping around.
func neighbors(users []store.User, id string) (prev, next store.User) {
	for i, u := range users {
		if u.ID == id {
			return users[(i-1+len(users))%len(users)], users[(i+1)%len(users)]
		}
	}
	if len(users) == 0 {
		return
	}
	return users[len(users)-1], users[0]
}

func (s *Server) closeFriend(w http.ResponseWriter, r *http.Request) {
	u, ok := s.shownUser(w, r)
	if !ok {
		return
	}
	m := me(r)
	if u.Role != perm.Student || u.ID == m.ID {
		s.toastOnly(w, http.StatusBadRequest, "error", "You can't make this user a close friend.")
		return
	}
	var err error
	msg := "Made " + perm.Capitalize(u.FirstName) + " a close friend."
	if r.PostFormValue("remove") == "true" {
		err = s.store.RemoveCloseFriend(r.Context(), m.ID, u.ID)
		msg = "Removed from close friends."
	} else {
		err = s.store.AddCloseFriend(r.Context(), m.ID, u.ID)
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if !isHTMX(r) {
		s.redirectWithToast(w, r, "/yearbook/"+u.FB, "success", msg)
		return
	}
	d, err := s.userPageData(r, u)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	trigger(w, "success", msg, nil)
	s.render(w, r, http.StatusOK, templates.UserPage(s.page(r, ""), d))
}

func (s *Server) sendMessage(w http.ResponseWriter, r *http.Request) {
	u, ok := s.shownUser(w, r)
	if !ok {
		return
	}
	m := me(r)
	body := strings.TrimSpace(r.PostFormValue("message"))
	switch {
	case u.ID == m.ID:
		s.toastOnly(w, http.StatusBadRequest, "error", "You can't leave yourself a message.")
		return
	case body == "":
		s.toastOnly(w, http.StatusBadRequest, "error", "You have to provide a message.")
		return
	case utf8.RuneCountInString(body) > maxMessage:
		s.toastOnly(w, http.StatusBadRequest, "error", "The message is too long.")
		return
	}
	if _, err := s.store.CreateMessage(r.Context(), store.Message{
		AuthorID: m.ID, ReceiverID: u.ID, Body: body, IsAnonymous: r.PostFormValue("anonymous") == "true",
	}); err != nil {
		s.serverError(w, r, err)
		return
	}
	trigger(w, "success", "Sent message.", map[string]any{"message-sent": true})
	w.Header().Set("HX-Reswap", "none")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) inbox(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	m := me(r)
	msgs, err := s.store.Inbox(ctx, m.ID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	views, err := s.messageViews(r, msgs, func(m store.Message) string {
		if m.IsAnonymous {
			return "" // never sent to the page, not even hidden
		}
		return m.AuthorID
	})
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	var unread []string
	for _, msg := range msgs {
		if !msg.IsRead {
			unread = append(unread, msg.ID)
		}
	}
	if err := s.store.MarkRead(ctx, m.ID, unread); err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, templates.InboxPage(s.page(r, "Inbox"), views))
}

func (s *Server) sent(w http.ResponseWriter, r *http.Request) {
	msgs, err := s.store.Sent(r.Context(), me(r).ID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	views, err := s.messageViews(r, msgs, func(m store.Message) string { return m.ReceiverID })
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, templates.SentPage(s.page(r, "Sent Messages"), views))
}

// messageViews renders the messages' markdown and attaches the user other(m) points to.
// Messages whose other party is gone are left out.
func (s *Server) messageViews(r *http.Request, msgs []store.Message, other func(store.Message) string) ([]templates.MessageView, error) {
	ids := make([]string, 0, len(msgs))
	for _, m := range msgs {
		ids = append(ids, other(m))
	}
	users, err := s.store.UsersByIDs(r.Context(), ids)
	if err != nil {
		return nil, err
	}
	views := make([]templates.MessageView, 0, len(msgs))
	for _, m := range msgs {
		v := templates.MessageView{Message: m, HTML: markdown.Render(m.Body)}
		if id := other(m); id != "" {
			u, ok := users[id]
			if !ok {
				continue
			}
			v.Other = &u
		}
		views = append(views, v)
	}
	return views, nil
}
