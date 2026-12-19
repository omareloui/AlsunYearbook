// Package duration parses human durations in the format accepted by the "ms" npm package
// (e.g. "5d", "12h", "30 minutes", "1.5y"), which TOKEN_EXPIRES_IN has always used.
package duration

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var pattern = regexp.MustCompile(`(?i)^(-?(?:\d+)?\.?\d+) *(milliseconds?|msecs?|ms|seconds?|secs?|s|minutes?|mins?|m|hours?|hrs?|h|days?|d|weeks?|w|years?|yrs?|y)?$`)

const (
	day  = 24 * time.Hour
	week = 7 * day
	year = time.Duration(365.25 * float64(day))
)

// Parse converts s into a time.Duration. A bare number is treated as milliseconds.
func Parse(s string) (time.Duration, error) {
	m := pattern.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return 0, fmt.Errorf("invalid duration %q", s)
	}
	n, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return 0, fmt.Errorf("invalid duration %q: %w", s, err)
	}
	var unit time.Duration
	switch u := strings.ToLower(m[2]); {
	case u == "" || strings.HasPrefix(u, "ms") || strings.HasPrefix(u, "msec") || strings.HasPrefix(u, "milli"):
		unit = time.Millisecond
	case u[0] == 's':
		unit = time.Second
	case u[0] == 'm':
		unit = time.Minute
	case u[0] == 'h':
		unit = time.Hour
	case u[0] == 'd':
		unit = day
	case u[0] == 'w':
		unit = week
	case u[0] == 'y':
		unit = year
	}
	return time.Duration(n * float64(unit)), nil
}
