package client //nolint:testpackage // config loading and route setup are unexported.

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Notifiarr/notifiarr/pkg/configfile"
	"github.com/Notifiarr/notifiarr/pkg/mnd"
)

// loadTestConfig follows the same path as startup and reload: a fresh config, then the web server routes.
func loadTestConfig(t *testing.T, client *Client) {
	t.Helper()

	client.Config = configfile.NewConfig()
	if _, err := client.getConfig(t.Context()); err != nil {
		t.Fatalf("getConfig: %v", err)
	}

	client.SetupWebServer()
}

func newConfigFileClient(t *testing.T, password string) *Client {
	t.Helper()

	confFile := filepath.Join(t.TempDir(), "notifiarr.conf")
	conf := fmt.Sprintf("api_key = %q\nbind_addr = \"127.0.0.1:0\"\nui_password = %q\n", testAPIKey, password)

	if err := os.WriteFile(confFile, []byte(conf), mnd.Mode0600); err != nil {
		t.Fatalf("writing config: %v", err)
	}

	client := newDefaults()
	client.Flags.ConfigFile = confFile

	return client
}

func postForm(t *testing.T, target string, form url.Values) *http.Request {
	t.Helper()

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, target, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	return req
}

func checkWebUIDisabled(t *testing.T, client *Client) {
	t.Helper()

	// Call the handler without its delay wrapper, which sleeps 3 seconds on every failed login.
	rec := httptest.NewRecorder()
	form := url.Values{"name": {configfile.DefaultUsername}, "password": {"disabled"}}

	if client.loginHandler(rec, postForm(t, "/?login=true", form)) || rec.Code != http.StatusForbidden {
		t.Errorf("login: got %d, want %d", rec.Code, http.StatusForbidden)
	}

	// Use POST because the index page answers every GET with a 200, even when these routes do not exist.
	for _, target := range []string{"/ui/reload", "/ui/shutdown", "/ui/profile", "/ui/reconfig"} {
		rec := httptest.NewRecorder()
		client.mux.ServeHTTP(rec, postForm(t, target, nil))

		if rec.Code != http.StatusNotFound {
			t.Errorf("POST %s: got %d, want %d", target, rec.Code, http.StatusNotFound)
		}
	}
}

// This is not parallel because it sets environment variables and the frontend's global URL base.
func TestDisabledPasswordTurnsOffWebUI(t *testing.T) {
	for _, test := range []struct{ name, file, env string }{
		{name: "config file", file: "disabled"},
		{name: "environment variable", file: "some-password", env: "disabled"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if test.env != "" {
				t.Setenv(mnd.DefaultEnvPrefix+"_UI_PASSWORD", test.env)
			}

			client := newConfigFileClient(t, test.file)

			loadTestConfig(t, client) // startup
			checkWebUIDisabled(t, client)
			loadTestConfig(t, client) // reload
			checkWebUIDisabled(t, client)
		})
	}
}

//nolint:paralleltest // sets the frontend's global URL base.
func TestDisabledAsUserPasswordKeepsWebUI(t *testing.T) {
	client := newConfigFileClient(t, "alice:disabled")
	loadTestConfig(t, client)

	if !client.Config.UIPassword.Valid("alice", "disabled") {
		t.Error("alice:disabled must remain a valid login")
	}

	// The route exists, so a request without a session is redirected to the login page.
	rec := httptest.NewRecorder()
	client.mux.ServeHTTP(rec, postForm(t, "/ui/reload", nil))

	if rec.Code != http.StatusFound {
		t.Errorf("POST /ui/reload: got %d, want %d", rec.Code, http.StatusFound)
	}
}
