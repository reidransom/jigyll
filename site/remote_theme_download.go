package site

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/reidransom/jigyll/internal/themearchive"
)

const codeloadGitHubHost = "codeload.github.com"

type remoteThemeResolver struct {
	client     *http.Client
	cacheRoot  string
	archiveURL func(remoteThemeSpec) string
	limits     themearchive.Limits
}

func newRemoteThemeResolver() *remoteThemeResolver {
	return &remoteThemeResolver{
		client: &http.Client{
			Timeout:       30 * time.Second,
			CheckRedirect: checkCodeloadRedirect,
		},
		archiveURL: remoteThemeArchiveURL,
		limits:     themearchive.DefaultLimits(),
	}
}

func remoteThemeArchiveURL(spec remoteThemeSpec) string {
	if spec.ReleaseURL != "" {
		return spec.ReleaseURL + "theme.tar.gz"
	}
	return "https://" + codeloadGitHubHost + "/" + spec.Owner + "/" + spec.Repo + "/tar.gz/" + spec.Ref
}

func checkCodeloadRedirect(req *http.Request, _ []*http.Request) error {
	if req.URL.Scheme != "https" || req.URL.Host != codeloadGitHubHost {
		return fmt.Errorf("remote theme redirect must remain on https://%s", codeloadGitHubHost)
	}
	return nil
}

func (r *remoteThemeResolver) downloadClient(spec remoteThemeSpec) *http.Client {
	if spec.ReleaseURL == "" {
		return r.client
	}
	client := *r.client
	client.CheckRedirect = checkReleaseRedirect
	return &client
}

func checkReleaseRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return fmt.Errorf("too many remote theme redirects")
	}
	origin, target := via[0].URL, req.URL
	if target.Scheme != "https" || target.User != nil ||
		!strings.EqualFold(target.Hostname(), origin.Hostname()) ||
		httpsPort(target) != httpsPort(origin) {
		return fmt.Errorf("remote theme redirect must remain on https://%s", origin.Host)
	}
	return nil
}

func httpsPort(u *url.URL) string {
	if port := u.Port(); port != "" {
		return port
	}
	return "443"
}
