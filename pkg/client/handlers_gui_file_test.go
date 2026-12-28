package client //nolint:testpackage // handleNewFile is unexported.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gorilla/mux"
)

func TestHandleNewFileCreatesMissingFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "created.txt")

	rec := serveNewFile(t, path)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("created file missing: %v", err)
	}

	if info.Size() != 0 {
		t.Fatalf("created file size %d, want 0", info.Size())
	}

	var output BrowseDir
	if err := json.Unmarshal(rec.Body.Bytes(), &output); err != nil {
		t.Fatalf("decode browse output: %v", err)
	}
}

func TestHandleNewFileRefusesExistingFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "keep.txt")
	original := []byte("do not truncate\n")

	if err := os.WriteFile(path, original, 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	rec := serveNewFile(t, path)
	if rec.Code != http.StatusConflict {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read existing file: %v", err)
	}

	if string(got) != string(original) {
		t.Fatalf("existing file changed: %q", got)
	}
}

func serveNewFile(t *testing.T, path string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/ui/browse", nil)
	req = mux.SetURLVars(req, map[string]string{"file": path})

	rec := httptest.NewRecorder()
	(&Client{}).handleNewFile(rec, req)

	return rec
}
