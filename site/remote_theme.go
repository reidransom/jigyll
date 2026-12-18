package site

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// remoteThemeSpec identifies either an HTTPS release directory or a pinned GitHub commit.
type remoteThemeSpec struct {
	ReleaseURL string
	Owner      string
	Repo       string
	Ref        string
}

var githubPathSegment = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
var commitSHA = regexp.MustCompile(`^[0-9a-fA-F]{40}$`)

func parseRemoteTheme(raw string) (remoteThemeSpec, error) {
	if strings.Contains(raw, ":") || strings.HasPrefix(raw, "//") {
		return parseReleaseURL(raw)
	}
	return parseGitHubTheme(raw)
}

func parseReleaseURL(raw string) (remoteThemeSpec, error) {
	// Never include the raw URL in a validation error. It may contain secrets.
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || strings.HasSuffix(u.Host, ":") {
		return remoteThemeSpec{}, fmt.Errorf("remote theme must be an absolute HTTPS directory URL with a host")
	}
	if u.User != nil || strings.ContainsAny(raw, "?#") {
		return remoteThemeSpec{}, fmt.Errorf("remote theme URL must not include credentials, a query or a fragment")
	}
	if port := u.Port(); port != "" {
		if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
			return remoteThemeSpec{}, fmt.Errorf("invalid remote theme port")
		}
	}
	if !safeThemePath(u.EscapedPath()) {
		return remoteThemeSpec{}, fmt.Errorf("unsafe remote theme directory path")
	}
	directory := u.String()
	if !strings.HasSuffix(directory, "/") {
		directory += "/"
	}
	return remoteThemeSpec{ReleaseURL: directory}, nil
}

// Check each URL segment before resolving paths. Cleaning a path first would
// hide traversal, including encoded dot segments and path separators.
func safeThemePath(escaped string) bool {
	for part := range strings.SplitSeq(escaped, "/") {
		decoded, err := url.PathUnescape(part)
		if err != nil || decoded == "." || decoded == ".." || strings.ContainsAny(decoded, "/\\%\x00\r\n") {
			return false
		}
	}
	return true
}

func parseGitHubTheme(raw string) (remoteThemeSpec, error) {
	if strings.Count(raw, "@") != 1 {
		return remoteThemeSpec{}, invalidRemoteTheme(raw, "must contain exactly one @ separator")
	}

	repository, ref, _ := strings.Cut(raw, "@")
	if ref == "" {
		return remoteThemeSpec{}, invalidRemoteTheme(raw, "revision is required")
	}
	if strings.Count(repository, "/") != 1 {
		return remoteThemeSpec{}, invalidRemoteTheme(raw, "repository must be owner/repository")
	}

	owner, repo, _ := strings.Cut(repository, "/")
	if !validGitHubPathSegment(owner) {
		return remoteThemeSpec{}, invalidRemoteTheme(raw, "owner must be a GitHub path segment")
	}
	if !validGitHubPathSegment(repo) {
		return remoteThemeSpec{}, invalidRemoteTheme(raw, "repository must be a GitHub path segment")
	}
	if !commitSHA.MatchString(ref) {
		return remoteThemeSpec{}, invalidRemoteTheme(raw, "revision must be a 40-character hexadecimal commit SHA")
	}

	return remoteThemeSpec{
		Owner: strings.ToLower(owner),
		Repo:  strings.ToLower(repo),
		Ref:   strings.ToLower(ref),
	}, nil
}

func validGitHubPathSegment(segment string) bool {
	return segment != "." && segment != ".." && githubPathSegment.MatchString(segment)
}

func invalidRemoteTheme(raw, reason string) error {
	return fmt.Errorf("invalid remote theme %q: %s", raw, reason)
}
