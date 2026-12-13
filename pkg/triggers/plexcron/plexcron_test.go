package plexcron //nolint:testpackage // plexWebhookLogMsg is unexported.

import "testing"

func TestPlexWebhookLogMsg(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		count int
		want  string
	}{
		{name: "none", count: 0, want: "Plex Webhook (0 sessions)"},
		{name: "one", count: 1, want: "Plex Webhook (1 session)"},
		{name: "many", count: 3, want: "Plex Webhook (3 sessions)"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if got := plexWebhookLogMsg(test.count); got != test.want {
				t.Fatalf("plexWebhookLogMsg(%d) = %q, want %q", test.count, got, test.want)
			}
		})
	}
}
