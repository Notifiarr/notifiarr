package client //nolint:testpackage // route setup and the origin guard are unexported.

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Notifiarr/notifiarr/pkg/apps"
	"github.com/Notifiarr/notifiarr/pkg/configfile"
	"github.com/Notifiarr/notifiarr/pkg/logs"
	"github.com/Notifiarr/notifiarr/pkg/mnd"
	"github.com/Notifiarr/notifiarr/pkg/triggers"
	"github.com/gorilla/mux"
)

func TestMain(m *testing.M) {
	mnd.Log = logs.Log
	os.Exit(m.Run())
}

const testAPIKey = "abcdefghijklmnopqrstuvwxyz1234567890"

func testGUIHandler(t *testing.T) http.Handler {
	t.Helper()

	client := &Client{Config: configfile.NewConfig()}
	client.Config.URLBase = "/"
	client.Config.APIKey = testAPIKey
	client.Config.UIPassword = "noauth"
	client.webauth = true
	client.noauth = true
	client.allow = configfile.MakeIPs([]string{"192.0.2.1/32"})
	client.triggers = &triggers.Actions{}

	guiApps, err := apps.New(&client.Config.AppsConfig)
	if err != nil {
		t.Fatalf("apps.New: %v", err)
	}

	client.apps = guiApps
	client.apps.Router = mux.NewRouter()
	client.apps.Router.Handle("/logout", http.HandlerFunc(client.logoutHandler)).Methods("POST")
	client.httpGuiHandlers("/", func(handler http.Handler) http.Handler { return handler })

	return client.withCrossOriginGuard(client.apps.Router)
}

func serveGUI(
	t *testing.T,
	handler http.Handler,
	method, target string,
	setup func(*http.Request),
) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequestWithContext(t.Context(), method, target, nil)
	req.RemoteAddr = "192.0.2.1:9999"
	req.Host = "notifiarr.example:5454"

	if setup != nil {
		setup(req)
	}

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	return rec
}

func crossOriginRejected(rec *httptest.ResponseRecorder) bool {
	return rec.Code == http.StatusForbidden && strings.Contains(rec.Body.String(), "cross-origin")
}

func TestCrossOriginGuard(t *testing.T) {
	t.Parallel()

	handler := testGUIHandler(t)

	cross := serveGUI(t, handler, http.MethodPost, "/ui/reload", func(req *http.Request) {
		req.Header.Set("Origin", "http://evil.example")
		req.Header.Set("Sec-Fetch-Site", "cross-site")
	})
	if !crossOriginRejected(cross) {
		t.Fatalf("cross-site POST: %d %s", cross.Code, cross.Body.String())
	}

	sameSite := serveGUI(t, handler, http.MethodPost, "/ui/reload", func(req *http.Request) {
		req.Header.Set("Origin", "http://notifiarr.example:3000")
		req.Header.Set("Sec-Fetch-Site", "same-site")
	})
	if !crossOriginRejected(sameSite) {
		t.Fatalf("same-site other port: %d %s", sameSite.Code, sameSite.Body.String())
	}

	sameOrigin := serveGUI(t, handler, http.MethodGet, "/ui/ping", func(req *http.Request) {
		req.Header.Set("Origin", "http://notifiarr.example:5454")
		req.Header.Set("Sec-Fetch-Site", "same-origin")
	})
	if sameOrigin.Code != http.StatusOK {
		t.Fatalf("same-origin GET /ui/ping: %d %s", sameOrigin.Code, sameOrigin.Body.String())
	}

	bare := serveGUI(t, handler, http.MethodGet, "/ui/ping", nil)
	if bare.Code != http.StatusOK {
		t.Fatalf("GET without Origin: %d %s", bare.Code, bare.Body.String())
	}

	sameOriginPost := (&Client{}).withCrossOriginGuard(http.HandlerFunc(
		func(response http.ResponseWriter, _ *http.Request) {
			response.WriteHeader(http.StatusNoContent)
		}))
	rec := serveGUI(t, sameOriginPost, http.MethodPost, "/ui/reload", func(req *http.Request) {
		req.Header.Set("Origin", "http://notifiarr.example:5454")
		req.Header.Set("Sec-Fetch-Site", "same-origin")
	})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("same-origin POST rejected: %d %s", rec.Code, rec.Body.String())
	}
}

func TestCrossOriginGuardAllowsHeaderlessPOST(t *testing.T) {
	t.Parallel()

	reached := false
	handler := (&Client{}).withCrossOriginGuard(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		reached = true
		response.WriteHeader(http.StatusNoContent)
	}))

	rec := serveGUI(t, handler, http.MethodPost, "/ui/reload", nil)
	if rec.Code != http.StatusNoContent || !reached {
		t.Fatalf("headerless POST: %d reached=%v", rec.Code, reached)
	}
}

func TestMutatingUIRoutesRejectGET(t *testing.T) {
	t.Parallel()

	handler := testGUIHandler(t)

	createPath := filepath.Join(t.TempDir(), "should-not-exist.txt")
	folderPath := filepath.Join(t.TempDir(), "should-not-exist-dir")

	for _, target := range []string{
		"/ui/reload",
		"/ui/shutdown",
		"/ui/browse?new=true&file=" + createPath,
		"/ui/services/stop",
		"/logout",
	} {
		rec := serveGUI(t, handler, http.MethodGet, target, nil)
		if rec.Code != http.StatusNotFound && rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("GET %s: %d %s", target, rec.Code, rec.Body.String())
		}
	}

	// GET browse with dir= is the read-only listing route, even when new=true.
	serveGUI(t, handler, http.MethodGet, "/ui/browse?new=true&dir="+folderPath, nil)

	if _, err := os.Stat(createPath); !os.IsNotExist(err) {
		t.Fatalf("GET browse created file %s: %v", createPath, err)
	}

	if _, err := os.Stat(folderPath); !os.IsNotExist(err) {
		t.Fatalf("GET browse created folder %s: %v", folderPath, err)
	}
}

func TestReadUIRouteStillGET(t *testing.T) {
	t.Parallel()

	handler := testGUIHandler(t)
	rec := serveGUI(t, handler, http.MethodGet, "/ui/ping", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /ui/ping: %d %s", rec.Code, rec.Body.String())
	}
}
