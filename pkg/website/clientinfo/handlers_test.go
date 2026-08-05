package clientinfo //nolint:testpackage // appStatsForVersionInstance is unexported.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/Notifiarr/notifiarr/pkg/apps"
	"github.com/Notifiarr/notifiarr/pkg/mnd"
	"github.com/stretchr/testify/require"
	"golift.io/starr"
	"golift.io/starr/sonarr"
)

func TestAppStatsForVersionInstanceMissingOrDisabled(t *testing.T) {
	t.Parallel()

	cfg := &Config{Apps: &apps.Apps{
		Lidarr:   []apps.Lidarr{{Name: "Tunes"}},
		Radarr:   []apps.Radarr{{Name: "Films"}},
		Readarr:  []apps.Readarr{{Name: "Books"}},
		Sonarr:   []apps.Sonarr{{Name: "Shows"}, {Name: "Anime"}},
		Sportarr: []apps.Sportarr{{Name: "Sports"}},
		Prowlarr: []apps.Prowlarr{},
	}}

	disabled := mnd.ErrDisabledInstance.Error()
	missing := errInstanceNotConfigured.Error()
	tests := []struct {
		app      string
		instance int
		name     string
		err      string
	}{
		{app: "lidarr", instance: 1, name: "Tunes", err: disabled},
		{app: "lidarr", instance: 0, err: missing},
		{app: "lidarr", instance: 2, err: missing},
		{app: "radarr", instance: 1, name: "Films", err: disabled},
		{app: "radarr", instance: 3, err: missing},
		{app: "readarr", instance: 1, name: "Books", err: disabled},
		{app: "readarr", instance: 2, err: missing},
		{app: "sonarr", instance: 2, name: "Anime", err: disabled},
		{app: "sonarr", instance: 0, err: missing},
		{app: "sonarr", instance: 3, err: missing},
		{app: "sportarr", instance: 1, name: "Sports", err: disabled},
		{app: "sportarr", instance: 0, err: missing},
		{app: "sportarr", instance: 2, err: missing},
		{app: "prowlarr", instance: 1, err: missing},
	}

	for _, test := range tests {
		t.Run(test.app+"/"+strconv.Itoa(test.instance), func(t *testing.T) {
			t.Parallel()

			got := versionConTest(t, cfg.appStatsForVersionInstance(context.Background(), test.app, test.instance), test.app)
			require.Equal(t, test.instance, got.Instance)
			require.Equal(t, test.name, got.Name)
			require.False(t, got.Up)
			require.Equal(t, test.err, got.Error)
		})
	}
}

func TestAppStatsForVersionInstanceUnknownApp(t *testing.T) {
	t.Parallel()

	cfg := &Config{Apps: &apps.Apps{}}
	require.Nil(t, cfg.appStatsForVersionInstance(context.Background(), "sabnzbd", 1))
}

func TestAppStatsForVersionInstanceEnabledSonarr(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/api/v3/system/status" {
			http.NotFound(response, request)
			return
		}

		response.Header().Set("Content-Type", "application/json")
		_, _ = response.Write([]byte(`{"version":"4.0.16"}`))
	}))
	t.Cleanup(srv.Close)

	client := sonarr.New(&starr.Config{URL: srv.URL, APIKey: "key"})
	cfg := &Config{Apps: &apps.Apps{
		Sonarr: []apps.Sonarr{{
			URL:    srv.URL,
			APIKey: "key",
			Name:   "Shows",
			Sonarr: client,
		}},
	}}

	got := cfg.appStatsForVersionInstance(context.Background(), "sonarr", 1)
	require.Len(t, got.Sonarr, 1)
	require.True(t, got.Sonarr[0].Up)
	require.Equal(t, "Shows", got.Sonarr[0].Name)
	require.Equal(t, 1, got.Sonarr[0].Instance)
	require.Empty(t, got.Sonarr[0].Error)
	require.Equal(t, "4.0.16", got.Sonarr[0].Status.Version)

	// The next instance is not configured, so this must not index off the end.
	missing := versionConTest(t, cfg.appStatsForVersionInstance(context.Background(), "sonarr", 2), "sonarr")
	require.Equal(t, 2, missing.Instance)
	require.Empty(t, missing.Name)
	require.False(t, missing.Up)
	require.Equal(t, errInstanceNotConfigured.Error(), missing.Error)
}

func versionConTest(t *testing.T, got *AppStatuses, app string) conTest {
	t.Helper()
	require.NotNil(t, got)

	switch app {
	case "lidarr":
		require.Len(t, got.Lidarr, 1)
		return got.Lidarr[0].conTest
	case "radarr":
		require.Len(t, got.Radarr, 1)
		return got.Radarr[0].conTest
	case "readarr":
		require.Len(t, got.Readarr, 1)
		return got.Readarr[0].conTest
	case "sonarr":
		require.Len(t, got.Sonarr, 1)
		return got.Sonarr[0].conTest
	case "sportarr":
		require.Len(t, got.Sportarr, 1)
		return got.Sportarr[0].conTest
	case "prowlarr":
		require.Len(t, got.Prowlarr, 1)
		return got.Prowlarr[0].conTest
	default:
		t.Fatalf("unknown app %s", app)
		return conTest{}
	}
}
