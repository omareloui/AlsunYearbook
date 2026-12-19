package social

import "testing"

// Expected outputs come from running the old TypeScript helpers.
func TestExtract(t *testing.T) {
	cases := []struct {
		fn   func(string) string
		name string
		in   string
		want string
	}{
		{FB, "fb", "omar.eloui", "omar.eloui"},
		{FB, "fb", "https://www.facebook.com/omar.eloui", "omar.eloui"},
		{FB, "fb", "https://m.facebook.com/omar.eloui/?ref=bookmarks", "omar.eloui"},
		{FB, "fb", "https://www.facebook.com/profile.php?id=100004383930011", "100004383930011"},
		{FB, "fb", "facebook.com/omar.eloui/about", "omar.eloui"},
		{FB, "fb", "https://fb.com/someone", "someone"},
		{FB, "fb", "https://www.facebook.com/", ""},
		{FB, "fb", "http://facebook.com/a?b=c/d", "a"},
		{FB, "fb", "https://web.facebook.com/x.y", "x.y"}, // the TS version returned "https:"

		{IG, "ig", "_yaraadel_", "_yaraadel_"},
		{IG, "ig", "https://www.instagram.com/_yaraadel_/", "_yaraadel_"},
		{IG, "ig", "https://instagram.com/abd_alla_19?igshid=xyz", "abd_alla_19"},
		{IG, "ig", "instagram.com/a/b/", "a/b"},
		{IG, "ig", "", ""},

		{TWT, "twt", "handle", "handle"},
		{TWT, "twt", "https://twitter.com/handle", "handle"},
		{TWT, "twt", "https://mobile.twitter.com/handle?s=20", "handle"},
		{TWT, "twt", "twitter.com/x/", "x"},

		{YT, "yt", "UCabc", "UCabc"},
		{YT, "yt", "https://www.youtube.com/channel/UCabc123", "UCabc123"},
		{YT, "yt", "https://youtube.com/channel/UCx/featured", "UCx/featured"},
		{YT, "yt", "https://www.youtube.com/c/name", "https://www.youtube.com/c/name"},
	}
	for _, c := range cases {
		if got := c.fn(c.in); got != c.want {
			t.Errorf("%s(%q) = %q, want %q", c.name, c.in, got, c.want)
		}
	}
}
