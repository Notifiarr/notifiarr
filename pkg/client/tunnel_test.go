package client //nolint:testpackage // tunnel request helpers are unexported.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Notifiarr/notifiarr/pkg/configfile"
)

func TestTunnelCookieSecure(t *testing.T) {
	t.Parallel()

	client := testCookieClient(t)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil)
	req.RemoteAddr = "192.0.2.9:1234"
	req = req.WithContext(context.WithValue(req.Context(), tunnelRequestStr, true))

	rec := httptest.NewRecorder()
	client.setSession("admin", rec, req)

	cookie := rec.Result().Cookies()[0]
	if !cookie.Secure {
		t.Fatal("Secure not set for tunneled login")
	}
}

func TestTunnelRejectsProxyAuthHeader(t *testing.T) {
	t.Parallel()

	client := &Client{
		Config:     configfile.NewConfig(),
		webauth:    true,
		authHeader: "X-Api-Key",
		allow:      configfile.MakeIPs([]string{"192.0.2.1/32"}),
	}

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/ui/ping", nil)
	req.RemoteAddr = "192.0.2.1:9999"
	req.Header.Set("X-Api-Key", "admin")

	handler := client.withTunnelRequest(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		if userName, _ := client.getUserName(request); userName != "" {
			t.Errorf("tunneled auth header accepted as %q", userName)
		}

		if request.Header.Get("X-Api-Key") != "admin" {
			t.Error("tunneled API key header was removed")
		}

		if !tunneledRequest(request) {
			t.Error("tunnel request was not marked")
		}
	}))

	handler.ServeHTTP(httptest.NewRecorder(), req)
}

func TestTunnelRejectsNoauth(t *testing.T) {
	t.Parallel()

	client := &Client{
		Config:  configfile.NewConfig(),
		webauth: true,
		noauth:  true,
		allow:   configfile.MakeIPs([]string{"192.0.2.1/32"}),
	}

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/ui/ping", nil)
	req.RemoteAddr = "192.0.2.1:9999"

	handler := client.withTunnelRequest(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		if userName, _ := client.getUserName(request); userName != "" {
			t.Errorf("tunneled noauth accepted as %q", userName)
		}
	}))

	handler.ServeHTTP(httptest.NewRecorder(), req)

	local := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/ui/ping", nil)
	local.RemoteAddr = "192.0.2.1:9999"
	if userName, _ := client.getUserName(local); userName != configfile.DefaultUsername {
		t.Fatalf("local noauth username %q", userName)
	}
}

func TestTunnelOriginGuard(t *testing.T) {
	t.Parallel()

	reached := false
	handler := (&Client{}).withCrossOriginGuard((&Client{}).withTunnelRequest(
		http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
			reached = true
			response.WriteHeader(http.StatusNoContent)
		})))

	cross := serveGUI(t, handler, http.MethodPost, "/ui/reload", func(req *http.Request) {
		req.Header.Set("Origin", "http://evil.example")
		req.Header.Set("Sec-Fetch-Site", "cross-site")
	})
	if !crossOriginRejected(cross) {
		t.Fatalf("cross-site tunnel POST: %d %s", cross.Code, cross.Body.String())
	}

	if reached {
		t.Fatal("cross-site tunnel POST reached the handler")
	}

	same := serveGUI(t, handler, http.MethodPost, "/ui/reload", func(req *http.Request) {
		req.Header.Set("Origin", "http://notifiarr.example:5454")
		req.Header.Set("Sec-Fetch-Site", "same-origin")
	})
	if same.Code != http.StatusNoContent {
		t.Fatalf("same-origin tunnel POST: %d %s", same.Code, same.Body.String())
	}
}
