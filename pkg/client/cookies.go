package client

import (
	"net/http"
	"strings"
)

const (
	sessionCookieName    = "session"
	headerForwardedProto = "X-Forwarded-Proto"
)

func (c *Client) sessionCookie(request *http.Request, value string, maxAge int) *http.Cookie {
	return &http.Cookie{ //nolint:gosec // Secure follows TLS or a trusted X-Forwarded-Proto
		Name:     sessionCookieName,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   c.cookieSecure(request),
	}
}

func (c *Client) cookieSecure(request *http.Request) bool {
	if c.Config != nil && c.Config.SSLCrtFile != "" && c.Config.SSLKeyFile != "" {
		return true
	}

	if request == nil {
		return false
	}

	if tunneledRequest(request) {
		return true
	}

	if request.TLS != nil {
		return true
	}

	return c.trustedForwardedHTTPS(request)
}

func (c *Client) trustedForwardedHTTPS(request *http.Request) bool {
	if strings.LastIndex(request.RemoteAddr, ":") < 0 {
		return false
	}

	if !c.allow.Contains(request.RemoteAddr) {
		return false
	}

	return forwardedProto(request) == "https"
}

func forwardedProto(request *http.Request) string {
	proto := strings.TrimSpace(request.Header.Get(headerForwardedProto))
	if proto == "" {
		return ""
	}

	if idx := strings.LastIndexByte(proto, ','); idx >= 0 {
		proto = proto[idx+1:]
	}

	return strings.ToLower(strings.TrimSpace(proto))
}
