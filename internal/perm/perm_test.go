package perm

import (
	"testing"

	"github.com/omareloui/AlsunYearbook/internal/store"
)

func TestHasAccess(t *testing.T) {
	cases := []struct {
		min, cur string
		want     bool
	}{
		{Moderator, User, false},
		{Moderator, Moderator, true},
		{Moderator, Admin, true},
		{AssistantToAdmin, Moderator, false},
		{AssistantToAdmin, AssistantAdmin, true},
		{Moderator, "", false},
		{Moderator, "BOGUS", false},
	}
	for _, c := range cases {
		if got := HasAccess(c.min, c.cur); got != c.want {
			t.Errorf("HasAccess(%s, %s) = %v", c.min, c.cur, got)
		}
	}
}

func TestCanSetAuthority(t *testing.T) {
	cases := []struct {
		actor, actorAuth, target, from, to string
		ok                                 bool
	}{
		{"a", Admin, "b", User, Moderator, true},
		{"a", Admin, "a", Admin, User, false},              // self
		{"a", Moderator, "b", User, AssistantAdmin, false}, // above own rank
		{"a", Moderator, "b", Admin, User, false},          // demoting a higher rank
		{"a", Moderator, "b", User, Moderator, true},       // same rank
		{"a", Moderator, "a", Moderator, Moderator, true},  // unchanged
	}
	for _, c := range cases {
		if msg := CanSetAuthority(c.actor, c.actorAuth, c.target, c.from, c.to); (msg == "") != c.ok {
			t.Errorf("CanSetAuthority(%+v) = %q", c, msg)
		}
	}
}

// Outputs pinned from the old TypeScript useCapitalize.
func TestCapitalize(t *testing.T) {
	for in, want := range map[string]string{
		"omar eloui":         "Omar Eloui",
		"ASSISTANT_TO_ADMIN": "Assistant To Admin",
		"mohamed-ali":        "Mohamed Ali",
		"o'neil abd el":      "O'Neil Abd El",
		"":                   "",
	} {
		if got := Capitalize(in); got != want {
			t.Errorf("Capitalize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSearch(t *testing.T) {
	users := []store.User{
		{ID: "1", FirstName: "sara", SecondName: "ahmed", ThirdName: "ali"},
		{ID: "2", FirstName: "ahmed", SecondName: "hassan"},
		{ID: "3", FirstName: "mona", SecondName: "zaki", Nickname: "Ahmedo"},
		{ID: "4", FirstName: "omar", SecondName: "eloui"},
	}
	got := Search(users, "Ahmed")
	var ids string
	for _, u := range got {
		ids += u.ID
	}
	// Nickname-only match first (position -1), then by position in the full name.
	if ids != "321" {
		t.Fatalf("Search order = %s, want 321", ids)
	}
	if len(Search(users, "")) != 4 {
		t.Fatal("empty query should return everyone")
	}
	if len(Search(users, "a.i")) != 0 {
		t.Fatal("the query is a plain substring, not a regex")
	}
}
