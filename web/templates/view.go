package templates

import (
	"fmt"
	"strings"
	"time"

	"github.com/a-h/templ"

	"github.com/omareloui/AlsunYearbook/internal/perm"
	"github.com/omareloui/AlsunYearbook/internal/store"
)

// AssetVersion is appended to static asset URLs (a hash of the embedded files).
var AssetVersion = "dev"

// Location is the timezone times are shown in (the class is in Cairo).
var Location = func() *time.Location {
	if l, err := time.LoadLocation("Africa/Cairo"); err == nil {
		return l
	}
	return time.FixedZone("EET", 2*60*60)
}()

// Page is what every page's layout needs.
type Page struct {
	Title string
	// Me is the signed-in user, or nil.
	Me *store.User
	// GAID is the Google Analytics id (production only).
	GAID string
	// Flash is a toast to show on load (set by the previous request).
	Flash *Toast
}

type Toast struct {
	Type     string `json:"type"` // success | error | warn | info
	Message  string `json:"message"`
	Duration int    `json:"duration,omitempty"` // ms
}

func (p Page) fullTitle() string {
	if p.Title == "" {
		return "Alsun Yearbook | Class of 2017/2021"
	}
	return p.Title
}

func (p Page) hasAuthority() bool { return p.Me != nil && perm.HasAuthority(p.Me.AuthorityRole) }

func (p Page) inYearbook() bool { return p.Me != nil && perm.InYearbook(p.Me.Role) }

func static(path string) string { return "/static/" + path + "?v=" + AssetVersion }

// img is the URL of a stored image ("" when there's none).
func img(name string) string {
	if name == "" {
		return ""
	}
	return "/images/" + name
}

func thumb(u store.User) string { return img(u.Thumbnail) }

func original(u store.User) string {
	if u.Image != "" {
		return img(u.Image)
	}
	return img(u.Thumbnail)
}

func fullName(u store.User) string { return perm.FullName(u, false) }

func fullNameThird(u store.User) string { return perm.FullName(u, true) }

func capitalize(s string) string { return perm.Capitalize(s) }

func username(u store.User) string {
	if u.Username == "" {
		return "Not Registered"
	}
	return u.Username
}

func clock(t time.Time) string { return t.In(Location).Format("3:04 pm") }

// fullTime is e.g. "5 Jun. 2022, 3:04 pm", or "" for the zero time.
func fullTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return dayKey(t) + ", " + clock(t)
}

// ago is how long before now t was, e.g. "3 hours ago" ("never" for the zero time). Past a
// week it's the date.
func ago(t, now time.Time) string {
	if t.IsZero() {
		return "never"
	}
	d := now.Sub(t)
	plural := func(n int, unit string) string {
		if n == 1 {
			return "1 " + unit + " ago"
		}
		return fmt.Sprintf("%d %ss ago", n, unit)
	}
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return plural(int(d/time.Minute), "minute")
	case d < 24*time.Hour:
		return plural(int(d/time.Hour), "hour")
	case d < 7*24*time.Hour:
		return plural(int(d/(24*time.Hour)), "day")
	}
	return dayKey(t)
}

// dayKey is the old useGroupByDay key, e.g. "5 Jun. 2022".
func dayKey(t time.Time) string {
	t = t.In(Location)
	return fmt.Sprintf("%d %s. %d", t.Day(), t.Format("Jan"), t.Year())
}

// Day is a group of items from one day, newest group first (the input order is kept).
type Day[T any] struct {
	Key   string
	Items []T
}

func groupByDay[T any](items []T, at func(T) time.Time) []Day[T] {
	var days []Day[T]
	index := map[string]int{}
	for _, it := range items {
		k := dayKey(at(it))
		i, ok := index[k]
		if !ok {
			i = len(days)
			index[k] = i
			days = append(days, Day[T]{Key: k})
		}
		days[i].Items = append(days[i].Items, it)
	}
	return days
}

func userURL(u store.User) string               { return "/yearbook/" + u.FB }
func dashUserURL(u store.User) string           { return "/dashboard/users/" + u.FB }
func classes(cs ...string) string               { return strings.Join(nonEmpty(cs), " ") }
func pad2(n int) string                         { return fmt.Sprintf("%2d", n) }
func itoa(n int) string                         { return fmt.Sprint(n) }
func optionLabel(v string) string               { return capitalize(v) }
func roleSection(role string) string            { return perm.SectionForRole(role).Name }
func isStudent(u store.User) bool               { return u.Role == perm.Student }
func hasAuthority(u store.User) bool            { return perm.HasAuthority(u.AuthorityRole) }
func inYearbook(u store.User) bool              { return perm.InYearbook(u.Role) }
func sameUser(a *store.User, b store.User) bool { return a != nil && a.ID == b.ID }

func nonEmpty(cs []string) []string {
	out := cs[:0:0]
	for _, c := range cs {
		if c != "" {
			out = append(out, c)
		}
	}
	return out
}

func when(cond bool, c string) string {
	if cond {
		return c
	}
	return ""
}

// cardsByDay groups items by day and renders each with card.
func cardsByDay[T any](items []T, at func(T) time.Time, card func(T) templ.Component) []Day[templ.Component] {
	days := groupByDay(items, at)
	out := make([]Day[templ.Component], len(days))
	for i, d := range days {
		out[i].Key = d.Key
		for _, it := range d.Items {
			out[i].Items = append(out[i].Items, card(it))
		}
	}
	return out
}

// longDate is a day like "5 Jun 2022".
func longDate(t time.Time) string { return t.In(Location).Format("2 Jan 2006") }

// actionKind is a dashboard log entry's kind from its first word ("Add …", "Reset …").
func actionKind(text string) string {
	verb, _, _ := strings.Cut(text, " ")
	switch v := strings.ToLower(verb); v {
	case "add", "edit", "show", "hide", "reset":
		return v
	}
	return "other"
}

// filterOptions are select options for constants such as roles: value, capitalized label.
func filterOptions(values []string) [][2]string {
	out := make([][2]string, len(values))
	for i, v := range values {
		out[i] = [2]string{v, perm.Capitalize(v)}
	}
	return out
}

// countText is the users list's "12 of 244 users".
func countText(shown, total int) string {
	if shown == total {
		return fmt.Sprintf("%d users", total)
	}
	return fmt.Sprintf("%d of %d users", shown, total)
}
