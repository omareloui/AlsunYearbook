// Package social turns the social media links typed in the dashboard into the handles stored
// for each user (ports of the old extractFBId / extractIGId / extractTWTId / extractYTId).
// Values that aren't links are returned unchanged.
package social

import (
	"regexp"
	"strings"
)

var (
	queryString = regexp.MustCompile(`\?.+`)
	domain      = regexp.MustCompile(`(https?://)?((www|m(obile)?)\.)?.+\.com/`)
	trailing    = regexp.MustCompile(`/$`)

	// web. is accepted too (the old code turned web.facebook.com links into "https:").
	fbLink   = regexp.MustCompile(`(https?://)?((www|m|web)\.)?(fb|facebook)\.com`)
	fbPrefix = regexp.MustCompile(`^(https?://)?((www|m|web)\.)?(facebook|fb).com/(.+)?`)
	fbID     = regexp.MustCompile(`id=(\d{15})`)

	igLink  = regexp.MustCompile(`(https?://)?((www|m)\.)?instagram\.com`)
	twtLink = regexp.MustCompile(`(https?://)?((www|mobile)\.)?twitter\.com`)
	ytLink  = regexp.MustCompile(`(https?://)?((www|m)\.)?youtube\.com/channel/`)
)

// RemoveDomain strips the query string, the "….com/" prefix and a trailing slash.
func RemoveDomain(link string) string {
	link = replaceFirst(queryString, link, "")
	link = replaceFirst(domain, link, "")
	return trailing.ReplaceAllString(link, "")
}

// FB returns the Facebook username or numeric id of a profile link.
func FB(link string) string {
	link = strings.TrimSpace(link)
	if !fbLink.MatchString(link) {
		return link
	}
	if m := fbID.FindStringSubmatch(link); m != nil {
		return m[1]
	}
	uri := fbPrefix.ReplaceAllString(link, "${5}")
	first := strings.SplitN(uri, "/", 2)[0]
	return replaceFirst(queryString, first, "")
}

func IG(link string) string {
	link = strings.TrimSpace(link)
	if link == "" || !igLink.MatchString(link) {
		return link
	}
	return RemoveDomain(link)
}

func TWT(link string) string {
	link = strings.TrimSpace(link)
	if link == "" || !twtLink.MatchString(link) {
		return link
	}
	return RemoveDomain(link)
}

func YT(link string) string {
	link = strings.TrimSpace(link)
	if link == "" || !ytLink.MatchString(link) {
		return link
	}
	return strings.Replace(RemoveDomain(link), "channel/", "", 1)
}

func replaceFirst(re *regexp.Regexp, s, repl string) string {
	loc := re.FindStringIndex(s)
	if loc == nil {
		return s
	}
	return s[:loc[0]] + repl + s[loc[1]:]
}
