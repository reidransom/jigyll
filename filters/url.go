package filters

import (
	"net/url"
	"strings"

	"github.com/reidransom/jigyll/config"
	"github.com/reidransom/jigyll/utils"
	"github.com/reidransom/liquid"
)

type urlFilters struct {
	cfg    *config.Config
	assets map[string]string
}

func registerURLFilters(e *liquid.Engine, c *config.Config, assets map[string]string) {
	urls := urlFilters{cfg: c, assets: assets}
	e.RegisterFilter("absolute_url", urls.absoluteURL)
	e.RegisterFilter("relative_url", urls.relativeURL)
}

// External and hosted references bypass both the site origin and baseurl.
func (f urlFilters) resolve(input string) (string, bool, error) {
	u, err := url.Parse(input)
	if err != nil {
		return "", false, err
	}
	if u.IsAbs() || u.Host != "" {
		return input, true, nil
	}
	if len(f.assets) == 0 {
		return "", false, nil
	}

	// Compare the original path exactly. Keep even empty delimiters and the
	// original escaping in the query and fragment.
	end := strings.IndexAny(input, "?#")
	if end < 0 {
		end = len(input)
	}
	if hosted, ok := f.assets[ensureLeadingSlash(input[:end])]; ok {
		return hosted + input[end:], true, nil
	}
	return "", false, nil
}

func (f urlFilters) absoluteURL(input string) string {
	if resolved, ok, _ := f.resolve(input); ok {
		return resolved
	}
	return utils.URLJoin(f.cfg.AbsoluteURL, f.cfg.BaseURL, input)
}

func (f urlFilters) relativeURL(input string) (string, error) {
	if resolved, ok, err := f.resolve(input); ok || err != nil {
		return resolved, err
	}
	baseURL := ensureLeadingSlash(strings.TrimSuffix(f.cfg.BaseURL, "/"))
	input = ensureLeadingSlash(input)
	var combined strings.Builder
	combined.Grow(len(baseURL) + len(input))
	combined.WriteString(baseURL)
	combined.WriteString(input)
	combinedURL, err := url.Parse(combined.String())
	if err != nil {
		return "", err
	}
	return combinedURL.String(), nil
}

func ensureLeadingSlash(s string) string {
	if s == "" || strings.HasPrefix(s, "/") {
		return s
	}
	return "/" + s
}
