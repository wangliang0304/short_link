package tool

import (
	"net/url"
	"os"
	"regexp"
	"strings"
)

var customCodePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{3,32}$`)

func ValidCustomCode(code string) bool {
	if !customCodePattern.MatchString(code) {
		return false
	}
	switch strings.ToLower(code) {
	case "cachedetail", "admin", "api", "static", "health", "favicon", "robots":
		return false
	}
	return true
}

func FullShortURL(code string) string {
	return strings.TrimRight(os.Getenv("SHORT_BASE_URL"), "/") + "/" + code
}

func ValidTargetURL(target string) bool {
	u, err := url.Parse(target)
	return err == nil && len(target) <= 2048 && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && u.User == nil
}
