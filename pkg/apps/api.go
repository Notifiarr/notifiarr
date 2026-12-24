package apps

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path"
	"strconv"
	"time"

	"github.com/Notifiarr/notifiarr/pkg/mnd"
	"github.com/gorilla/mux"
	"golift.io/datacounter"
	"golift.io/starr"
)

// APIHandler is our custom handler function for APIs.
// The powers the middleware procedure that stores the app interface in a request context.
// And the procedures to save and fetch an app interface into/from a request content.
type APIHandler func(r *http.Request) (int, any)

// HandleAPIpath makes adding APIKey authenticated API paths a little cleaner.
// An empty App may be passed in, but URI, API and at least one method are required.
// Automatically adds an id route to routes with an app name. In case you have > 1 of that app.
func (a *Apps) HandleAPIpath(app starr.App, uri string, api APIHandler, method ...string) *mux.Route {
	if len(method) == 0 {
		method = []string{"GET"}
	}

	id := "{id:[0-9]+}"
	if app == "" {
		id = ""
	}

	uri = path.Join(a.URLBase, "api", app.Lower(), id, uri)

	return a.Router.Handle(uri, a.CheckAPIKey(
		a.compress(a.handleAPI(app, trace("handleAPI-sub "+uri, api))))).Methods(method...)
}

func trace(name string, fn func(*http.Request) (int, any)) func(*http.Request) (int, any) {
	return func(r *http.Request) (int, any) {
		reqID := mnd.Log.Trace(mnd.GetID(r.Context()), "start:", name)
		defer mnd.Log.Trace(reqID, "end:", name)

		return fn(r)
	}
}

// This grabs the app struct and saves it in a context before calling the handler.
// The purpose of this complicated monster is to keep API handler methods simple.
func (a *Apps) handleAPI(app starr.App, api APIHandler) http.HandlerFunc { //nolint:cyclop,funlen
	return func(resp http.ResponseWriter, r *http.Request) { //nolint:varnamelen
		reqID := mnd.Log.Trace(mnd.GetID(r.Context()), "start: handleAPI", r.Method, r.URL.String())
		defer mnd.Log.Trace(reqID, "end: handleAPI", r.Method, r.URL.String())

		var (
			msg     any
			ctx     = r.Context()
			code    = http.StatusUnprocessableEntity
			aID, _  = strconv.Atoi(mux.Vars(r)["id"])
			start   = time.Now()
			buf     bytes.Buffer
			tee     = io.TeeReader(r.Body, &buf) // must read tee first.
			post, _ = io.ReadAll(tee)
			appName = app.String()
		)

		r.Body.Close()              // we just read this into a buffer.
		r.Body = io.NopCloser(&buf) // someone else gets to read it now.

		// notifiarr.com uses 1-indexes; subtract 1 from the ID (turn 1 into 0 generally).
		switch aID--; {
		// Make sure the id is within range of the available service.
		case app == starr.Lidarr && (aID >= len(a.Lidarr) || aID < 0):
			msg = fmt.Errorf("%v: %w", aID, ErrNoLidarr)
		case app == starr.Prowlarr && (aID >= len(a.Prowlarr) || aID < 0):
			msg = fmt.Errorf("%v: %w", aID, ErrNoProwlarr)
		case app == starr.Radarr && (aID >= len(a.Radarr) || aID < 0):
			msg = fmt.Errorf("%v: %w", aID, ErrNoRadarr)
		case app == starr.Readarr && (aID >= len(a.Readarr) || aID < 0):
			msg = fmt.Errorf("%v: %w", aID, ErrNoReadarr)
		case app == starr.Sonarr && (aID >= len(a.Sonarr) || aID < 0):
			msg = fmt.Errorf("%v: %w", aID, ErrNoSonarr)
		case app == SportarrApp && (aID >= len(a.Sportarr) || aID < 0):
			msg = fmt.Errorf("%v: %w", aID, ErrNoSportarr)
			// Store the application configuration (starr) in a context then pass that into the api() method.
			// Retrieve the return code and output, and send a response via a.Respond().
		case app == starr.Lidarr:
			code, msg = api(r.WithContext(context.WithValue(ctx, app, a.Lidarr[aID])))
		case app == starr.Prowlarr:
			code, msg = api(r.WithContext(context.WithValue(ctx, app, a.Prowlarr[aID])))
		case app == starr.Radarr:
			code, msg = api(r.WithContext(context.WithValue(ctx, app, a.Radarr[aID])))
		case app == starr.Readarr:
			code, msg = api(r.WithContext(context.WithValue(ctx, app, a.Readarr[aID])))
		case app == starr.Sonarr:
			code, msg = api(r.WithContext(context.WithValue(ctx, app, a.Sonarr[aID])))
		case app == SportarrApp:
			code, msg = api(r.WithContext(context.WithValue(ctx, app, a.Sportarr[aID])))
		case app == "":
			// no app, just run the handler.
			code, msg = api(r) // unknown app, just run the handler.
		default:
			// unknown app, add the ID to the context and run the handler.
			code, msg = api(r.WithContext(context.WithValue(ctx, app, aID)))
		}

		wrote := a.Respond(mnd.GetID(r.Context()), resp, code, msg)

		str, err := json.MarshalIndent(msg, "", " ")
		if err != nil {
			mnd.Log.Errorf(reqID, "Marshalling API debug response: %v", err)
		}

		if len(post) > 0 {
			mnd.Log.Debugf(mnd.GetID(r.Context()), "Incoming API: %s %s (%s): %s\nStatus: %d, Reply (%s): %s",
				r.Method, r.URL, mnd.FormatBytes(len(post)), string(post), code, mnd.FormatBytes(wrote), str)
		} else {
			mnd.Log.Debugf(mnd.GetID(r.Context()), "Incoming API: %s %s, Status: %d, Reply (%s): %s",
				r.Method, r.URL, code, mnd.FormatBytes(wrote), str)
		}

		if appName == "" {
			appName = "Non-App"
		}

		mnd.APIHits.Add(appName+mnd.BytesSent, wrote)
		mnd.APIHits.Add(appName+mnd.BytesReceived, int64(len(post)))
		mnd.APIHits.Add(appName+mnd.Requests, 1)
		mnd.APIHits.Add("Total", 1)
		r.Header.Set("X-Request-Time", fmt.Sprintf("%dms", time.Since(start).Milliseconds()))
	}
}

// CheckAPIKey drops a 403 if the API key doesn't match, otherwise run next handler.
func (a *Apps) CheckAPIKey(next http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { //nolint:varnamelen
		key := r.Header.Get("X-Api-Key")
		if _, ok := a.keys[key]; !ok || key == mnd.FakeAPIKey || key == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}

		next.ServeHTTP(w, r)
	}
}

// APIResponse is a standard response to our caller. JSON encoded blobs.
type APIResponse[T any] struct {
	// The status always matches the HTTP response.
	Status string `json:"status"`
	// This message contains the request-specific response payload.
	Msg T `json:"message"`
}

// Respond sends a standard response to our caller. JSON encoded blobs. Returns size of data sent.
func (a *Apps) Respond(reqID string, w http.ResponseWriter, stat int, msg any) int64 { //nolint:varnamelen
	statusTxt := strconv.Itoa(stat) + ": " + http.StatusText(stat)

	if stat == http.StatusFound || stat == http.StatusMovedPermanently ||
		stat == http.StatusPermanentRedirect || stat == http.StatusTemporaryRedirect {
		m, _ := msg.(string)
		w.Header().Set("Location", m)
		w.WriteHeader(stat)
		mnd.APIHits.Add(statusTxt, 1)

		return 0
	}

	if m, ok := msg.(error); ok {
		mnd.Log.Errorf(reqID, "Request failed. Status: %s, Message: %v", statusTxt, m)
		msg = m.Error()
	}

	mnd.APIHits.Add(statusTxt, 1)
	w.Header().Set("Content-Type", mnd.ContentTypeJSON)
	w.WriteHeader(stat)
	counter := datacounter.NewResponseWriterCounter(w)
	json := json.NewEncoder(counter)
	json.SetEscapeHTML(false)

	err := json.Encode(&APIResponse[any]{Status: statusTxt, Msg: msg})
	if err != nil {
		mnd.Log.Errorf(reqID, "Sending JSON response failed. Status: %s, Error: %v, Message: %v", statusTxt, err, msg)
	}

	return int64(counter.Count())
}
