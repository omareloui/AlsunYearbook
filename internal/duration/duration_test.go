package duration

import (
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	cases := map[string]time.Duration{
		"5d":         5 * 24 * time.Hour,
		"12h":        12 * time.Hour,
		"30m":        30 * time.Minute,
		"30 minutes": 30 * time.Minute,
		"10s":        10 * time.Second,
		"100":        100 * time.Millisecond,
		"250ms":      250 * time.Millisecond,
		"2w":         14 * 24 * time.Hour,
		"1.5h":       90 * time.Minute,
		"1 day":      24 * time.Hour,
	}
	for in, want := range cases {
		got, err := Parse(in)
		if err != nil || got != want {
			t.Errorf("Parse(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "abc", "5 parsecs"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("Parse(%q) expected error", bad)
		}
	}
}
