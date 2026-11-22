package config

import (
	"net"
	"net/url"
	"os"
	"strings"
)

const DuoYuCallback = "/api/auth/duoyu/callback"

type DuoYu struct {
	Issuer, ClientID, ClientSecret, RedirectURL string
	RefreshEnabled                              bool
}

func DuoYuFromEnv() DuoYu {
	return DuoYu{
		Issuer:         strings.TrimSpace(os.Getenv("DUOYU_ISSUER")),
		ClientID:       strings.TrimSpace(os.Getenv("DUOYU_CLIENT_ID")),
		ClientSecret:   os.Getenv("DUOYU_CLIENT_SECRET"),
		RedirectURL:    strings.TrimSpace(os.Getenv("DUOYU_REDIRECT_URI")),
		RefreshEnabled: strings.EqualFold(os.Getenv("DUOYU_REFRESH_ENABLED"), "true") || os.Getenv("DUOYU_REFRESH_ENABLED") == "1",
	}
}

func webURL(raw string) (*url.URL, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, false
	}
	local := u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback()
	return u, u.Scheme == "https" || (u.Scheme == "http" && local)
}

func (d DuoYu) Ready() bool {
	issuer, ok := webURL(d.Issuer)
	callback, valid := webURL(d.RedirectURL)
	return ok && valid && issuer.Path == "" && callback.EscapedPath() == DuoYuCallback &&
		d.ClientID != "" && d.ClientSecret != ""
}
