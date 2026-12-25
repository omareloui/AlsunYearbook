package perm

import (
	"net/url"
	"slices"
	"sort"
	"strings"

	"github.com/omareloui/AlsunYearbook/internal/store"
)

// Values the dashboard's user list filters and sorts accept, besides the roles,
// authorities and genders.
const (
	Staff = "staff" // authority filter: MODERATOR and above

	Registered   = "registered"
	Unregistered = "unregistered"

	Shown  = "shown"
	Hidden = "hidden"

	SortName     = "name"
	SortNameDesc = "name-desc"
	SortSeen     = "seen"
	SortLogin    = "login"
	SortNewest   = "newest"
	SortOldest   = "oldest"
)

var Sorts = []string{SortName, SortNameDesc, SortSeen, SortLogin, SortNewest, SortOldest}

// UserFilter is the dashboard user list's search, filters and sort (its query string).
// Empty fields match everyone; Sort "" is by name.
type UserFilter struct {
	Q, Role, Authority, Status, Shown, Gender, Sort string
}

// ParseUserFilter reads a UserFilter from a query string, dropping unknown values.
func ParseUserFilter(v url.Values) UserFilter {
	pick := func(key string, allowed ...string) string {
		if val := v.Get(key); slices.Contains(allowed, val) {
			return val
		}
		return ""
	}
	f := UserFilter{
		Q:         strings.TrimSpace(v.Get("q")),
		Role:      pick("role", Roles...),
		Authority: pick("authority", append([]string{Staff}, Authorities...)...),
		Status:    pick("status", Registered, Unregistered),
		Shown:     pick("shown", Shown, Hidden),
		Gender:    pick("gender", Genders...),
		Sort:      pick("sort", Sorts...),
	}
	if f.Sort == SortName {
		f.Sort = ""
	}
	return f
}

// Active reports whether anything narrows or reorders the list.
func (f UserFilter) Active() bool { return f != UserFilter{} }

func (f UserFilter) match(u store.User) bool {
	switch {
	case f.Role != "" && u.Role != f.Role,
		f.Authority == Staff && !HasAuthority(u.AuthorityRole),
		f.Authority != "" && f.Authority != Staff && u.AuthorityRole != f.Authority,
		f.Status == Registered && !u.IsRegistered(),
		f.Status == Unregistered && u.IsRegistered(),
		f.Shown == Shown && !u.IsShown,
		// Hidden matches what the dashboard marks hidden: users the yearbook would show.
		f.Shown == Hidden && (u.IsShown || !InYearbook(u.Role)),
		f.Gender != "" && u.Gender != f.Gender:
		return false
	}
	return true
}

// Apply filters users (sorted by name, as ListUsers returns them), searches them and
// sorts them. Without a sort, a search keeps its relevance order.
func (f UserFilter) Apply(users []store.User) []store.User {
	out := make([]store.User, 0, len(users))
	for _, u := range users {
		if f.match(u) {
			out = append(out, u)
		}
	}
	out = Search(out, f.Q)
	switch f.Sort {
	case SortNameDesc:
		slices.Reverse(out)
		store.SortUsers(out)
		slices.Reverse(out)
	case SortSeen:
		sort.SliceStable(out, func(i, j int) bool { return out[i].LastSeenAt.After(out[j].LastSeenAt) })
	case SortLogin:
		sort.SliceStable(out, func(i, j int) bool { return out[i].LastLoginAt.After(out[j].LastLoginAt) })
	case SortNewest:
		sort.SliceStable(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	case SortOldest:
		sort.SliceStable(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	}
	return out
}
