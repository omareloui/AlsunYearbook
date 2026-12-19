package perm

import (
	"regexp"
	"sort"
	"strings"

	"github.com/omareloui/AlsunYearbook/internal/store"
)

var (
	dashUnderscore = regexp.MustCompile(`[-_]`)
	wordStart      = regexp.MustCompile(`\b.`)
)

// Capitalize lowercases text, turns - and _ into spaces and uppercases each word's first
// letter (the old useCapitalize).
func Capitalize(text string) string {
	text = dashUnderscore.ReplaceAllString(strings.ToLower(text), " ")
	return wordStart.ReplaceAllStringFunc(text, strings.ToUpper)
}

// FullName is "First Second", with the third name when withThird is set, capitalized.
func FullName(u store.User, withThird bool) string {
	name := u.FirstName + " " + u.SecondName
	if withThird && u.ThirdName != "" {
		name += " " + u.ThirdName
	}
	return Capitalize(name)
}

// Search keeps the users whose full name (with the third name) or nickname contains query,
// case-insensitively, ordered by where the query starts in the full name (nickname-only
// matches first), like the old useSearchUsers. An empty query returns users unchanged.
func Search(users []store.User, query string) []store.User {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return users
	}
	type hit struct {
		u   store.User
		pos int
	}
	var hits []hit
	for _, u := range users {
		pos := strings.Index(strings.ToLower(FullName(u, true)), query)
		if pos >= 0 || strings.Contains(strings.ToLower(u.Nickname), query) {
			hits = append(hits, hit{u, pos})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].pos < hits[j].pos })
	out := make([]store.User, len(hits))
	for i, h := range hits {
		out[i] = h.u
	}
	return out
}
