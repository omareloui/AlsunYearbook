package perm

import (
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/omareloui/AlsunYearbook/internal/store"
)

func TestParseUserFilter(t *testing.T) {
	got := ParseUserFilter(url.Values{
		"q": {"  ana "}, "role": {"PROFESSOR"}, "authority": {"staff"}, "status": {"nope"},
		"shown": {"hidden"}, "gender": {"male"}, "sort": {"seen"},
	})
	want := UserFilter{Q: "ana", Role: Professor, Authority: Staff, Shown: Hidden, Sort: SortSeen}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if f := ParseUserFilter(url.Values{"sort": {"name"}}); f.Active() {
		t.Errorf("sort=name is the default, got %+v", f)
	}
}

func TestUserFilterApply(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 1, d, 0, 0, 0, 0, time.UTC) }
	users := []store.User{
		{FB: "ana", FirstName: "ana", Role: Student, AuthorityRole: User, Gender: Female, IsShown: true,
			Username: "ana", PasswordHash: "h", LastSeenAt: day(2), LastLoginAt: day(1), CreatedAt: day(3)},
		{FB: "bob", FirstName: "bob", Role: Professor, AuthorityRole: Moderator, Gender: Male,
			Username: "bob", PasswordHash: "h", LastSeenAt: day(5), LastLoginAt: day(5), CreatedAt: day(1)},
		{FB: "cid", FirstName: "cid", Role: Visitor, AuthorityRole: Admin, Gender: Male, CreatedAt: day(2)},
		{FB: "dan", FirstName: "dan", Role: Student, AuthorityRole: User, Gender: Male, IsShown: true, CreatedAt: day(4)},
	}
	fbs := func(us []store.User) []string {
		out := []string{}
		for _, u := range us {
			out = append(out, u.FB)
		}
		return out
	}
	tests := []struct {
		f    UserFilter
		want []string
	}{
		{UserFilter{}, []string{"ana", "bob", "cid", "dan"}},
		{UserFilter{Role: Student}, []string{"ana", "dan"}},
		{UserFilter{Authority: Staff}, []string{"bob", "cid"}},
		{UserFilter{Authority: Admin}, []string{"cid"}},
		{UserFilter{Status: Registered}, []string{"ana", "bob"}},
		{UserFilter{Status: Unregistered}, []string{"cid", "dan"}},
		{UserFilter{Shown: Shown}, []string{"ana", "dan"}},
		{UserFilter{Shown: Hidden}, []string{"bob"}}, // cid is hidden but never in the yearbook
		{UserFilter{Gender: Male, Role: Student}, []string{"dan"}},
		{UserFilter{Sort: SortNameDesc}, []string{"dan", "cid", "bob", "ana"}},
		{UserFilter{Sort: SortSeen}, []string{"bob", "ana", "cid", "dan"}}, // never seen last, by name
		{UserFilter{Sort: SortLogin}, []string{"bob", "ana", "cid", "dan"}},
		{UserFilter{Sort: SortNewest}, []string{"dan", "ana", "cid", "bob"}},
		{UserFilter{Sort: SortOldest}, []string{"bob", "cid", "ana", "dan"}},
		{UserFilter{Q: "a", Sort: SortNewest}, []string{"dan", "ana"}},
	}
	for _, tt := range tests {
		if got := fbs(tt.f.Apply(users)); !slices.Equal(got, tt.want) {
			t.Errorf("%+v: got %v, want %v", tt.f, got, tt.want)
		}
	}
}
