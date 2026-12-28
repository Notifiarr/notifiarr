package triggers //nolint:testpackage // reconfig is unexported.

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/Notifiarr/notifiarr/pkg/logs"
	"github.com/Notifiarr/notifiarr/pkg/mnd"
	"github.com/Notifiarr/notifiarr/pkg/triggers/common"
	"github.com/Notifiarr/notifiarr/pkg/website"
)

func TestMain(m *testing.M) {
	mnd.Log = logs.Log
	os.Exit(m.Run())
}

func TestReconfigBodylessPOSTFetchesWebsiteSettings(t *testing.T) {
	t.Parallel()

	got := runReconfig(t, http.MethodPost, "")
	if got.Actions != nil {
		t.Fatal("bodyless POST reconfig decoded actions instead of fetching website settings")
	}
}

func TestReconfigGETFetchesWebsiteSettings(t *testing.T) {
	t.Parallel()

	got := runReconfig(t, http.MethodGet, "")
	if got.Actions != nil {
		t.Fatal("GET reconfig decoded actions instead of fetching website settings")
	}
}

func TestReconfigPOSTJSONUsesPayload(t *testing.T) {
	t.Parallel()

	got := runReconfig(t, http.MethodPost, `{"custom":[]}`)
	if got.Actions == nil {
		t.Fatal("JSON POST reconfig did not decode actions")
	}
}

func TestReconfigPOSTInvalidJSON(t *testing.T) {
	t.Parallel()

	actions := &Actions{inCh: make(chan inChData), outCh: make(chan string)}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/ui/trigger/reconfig",
		strings.NewReader("{"))
	code, msg := actions.reconfig(req, &common.ActionInput{Type: website.EventGUI})
	if code != http.StatusBadRequest {
		t.Fatalf("invalid JSON: %d %s", code, msg)
	}
}

func runReconfig(t *testing.T, method, body string) inChData {
	t.Helper()

	actions := &Actions{inCh: make(chan inChData), outCh: make(chan string)}
	got := make(chan inChData, 1)

	go func() {
		got <- <-actions.inCh
		actions.outCh <- "ok"
	}()

	var reader *strings.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}

	var req *http.Request
	if reader == nil {
		req = httptest.NewRequestWithContext(t.Context(), method, "/ui/trigger/reconfig", nil)
	} else {
		req = httptest.NewRequestWithContext(t.Context(), method, "/ui/trigger/reconfig", reader)
	}

	code, msg := actions.reconfig(req, &common.ActionInput{Type: website.EventGUI})
	if code != http.StatusOK {
		t.Fatalf("%s reconfig: %d %s", method, code, msg)
	}

	return <-got
}
