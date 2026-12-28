package client //nolint:testpackage // cookie helpers and handlers are unexported.

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Notifiarr/notifiarr/pkg/configfile"
	"github.com/gorilla/securecookie"
)

func testCookieClient(t *testing.T) *Client {
	t.Helper()

	return &Client{
		Config: configfile.NewConfig(),
		cookies: securecookie.New(
			[]byte("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"),
			[]byte("0123456789abcdef0123456789abcdef"),
		),
		allow: configfile.MakeIPs([]string{"192.0.2.1/32"}),
	}
}

func TestSessionCookieFlags(t *testing.T) {
	t.Parallel()

	client := testCookieClient(t)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil)
	req.RemoteAddr = "192.0.2.9:1234"

	rec := httptest.NewRecorder()
	client.setSession("admin", rec, req)

	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("got %d cookies, want 1", len(cookies))
	}

	cookie := cookies[0]
	if cookie.Name != sessionCookieName {
		t.Fatalf("cookie name %q", cookie.Name)
	}

	if !cookie.HttpOnly {
		t.Fatal("session cookie is not HttpOnly")
	}

	if cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("SameSite %v, want Lax", cookie.SameSite)
	}

	if cookie.Secure {
		t.Fatal("Secure set on plain HTTP")
	}

	if cookie.Path != "/" {
		t.Fatalf("Path %q, want /", cookie.Path)
	}
}

func TestSessionCookieSecureOnTLS(t *testing.T) {
	t.Parallel()

	client := testCookieClient(t)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil)
	req.RemoteAddr = "192.0.2.9:1234"
	req.TLS = &tls.ConnectionState{}

	rec := httptest.NewRecorder()
	client.setSession("admin", rec, req)

	cookie := rec.Result().Cookies()[0]
	if !cookie.Secure {
		t.Fatal("Secure not set for TLS request")
	}
}

func TestSessionCookieSecureOnCertFiles(t *testing.T) {
	t.Parallel()

	client := testCookieClient(t)
	client.Config.SSLCrtFile = "cert.pem"
	client.Config.SSLKeyFile = "key.pem"

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil)
	req.RemoteAddr = "192.0.2.9:1234"

	rec := httptest.NewRecorder()
	client.setSession("admin", rec, req)

	cookie := rec.Result().Cookies()[0]
	if !cookie.Secure {
		t.Fatal("Secure not set when cert files are configured")
	}
}

func TestSessionCookieSecureOnTrustedForwardedHTTPS(t *testing.T) {
	t.Parallel()

	client := testCookieClient(t)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil)
	req.RemoteAddr = "192.0.2.1:443"
	req.Header.Set(headerForwardedProto, "https")

	rec := httptest.NewRecorder()
	client.setSession("admin", rec, req)

	cookie := rec.Result().Cookies()[0]
	if !cookie.Secure {
		t.Fatal("Secure not set for trusted X-Forwarded-Proto=https")
	}
}

func TestSessionCookieIgnoresUntrustedForwardedHTTPS(t *testing.T) {
	t.Parallel()

	client := testCookieClient(t)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil)
	req.RemoteAddr = "192.0.2.9:1234"
	req.Header.Set(headerForwardedProto, "https")

	rec := httptest.NewRecorder()
	client.setSession("admin", rec, req)

	cookie := rec.Result().Cookies()[0]
	if cookie.Secure {
		t.Fatal("Secure set from untrusted X-Forwarded-Proto")
	}
}

func TestLogoutCookieFlags(t *testing.T) {
	t.Parallel()

	client := testCookieClient(t)
	client.Config.URLBase = "/"

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/logout", nil)
	req.RemoteAddr = "192.0.2.9:1234"

	rec := httptest.NewRecorder()
	client.logoutHandler(rec, req)

	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("got %d cookies, want 1", len(cookies))
	}

	cookie := cookies[0]
	if cookie.Name != sessionCookieName {
		t.Fatalf("cookie name %q", cookie.Name)
	}

	if cookie.MaxAge >= 0 {
		t.Fatalf("MaxAge %d, want expired", cookie.MaxAge)
	}

	if !cookie.HttpOnly {
		t.Fatal("logout cookie is not HttpOnly")
	}

	if cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("SameSite %v, want Lax", cookie.SameSite)
	}

	if cookie.Path != "/" {
		t.Fatalf("Path %q, want /", cookie.Path)
	}
}
