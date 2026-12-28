package client

import (
	"net/http"

	"github.com/Notifiarr/notifiarr/pkg/mnd"
)

// withCrossOriginGuard rejects unsafe browser requests from another origin.
// GET, HEAD, and OPTIONS still pass. Requests with neither Origin nor
// Sec-Fetch-Site also pass, so curl, Plex webhooks, and API clients keep working.
func (c *Client) withCrossOriginGuard(next http.Handler) http.Handler {
	guard := http.NewCrossOriginProtection()

	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if err := guard.Check(request); err != nil {
			mnd.Log.ErrorfNoShare(mnd.GetID(request.Context()),
				"Rejected cross-origin %s %s from %s: %v",
				request.Method, request.URL.Path, request.Header.Get("Origin"), err)
			http.Error(response, "cross-origin request rejected", http.StatusForbidden)

			return
		}

		next.ServeHTTP(response, request)
	})
}
