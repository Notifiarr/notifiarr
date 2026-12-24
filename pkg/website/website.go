package website

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/Notifiarr/notifiarr/pkg/mnd"
	"github.com/Notifiarr/notifiarr/pkg/private"
	"github.com/dsnet/compress/bzip2"
	"golift.io/datacounter"
	"golift.io/version"
)

// site can be used to call the website APIs.
var site *server

// httpClient is our custom http client to wrap Do and provide retries.
type httpClient struct {
	Retries int
	Client  *http.Client
}

// retryBodyKey carries a payload rebuild used only by httpClient.Do retries.
// Request.GetBody must stay an exact replay so 307/308 redirects keep the
// original Content-Encoding snapshot.
type retryBodyKey struct{}

// Do performs an http Request with retries and logging!
func (h *httpClient) Do(req *http.Request) (*http.Response, error) { //nolint:cyclop
	reqID := mnd.Log.Trace(mnd.GetID(req.Context()), "start: httpClient.Do", req.URL.String())
	defer mnd.Log.Trace(reqID, "end: httpClient.Do", req.URL.String())

	req.Header.Set("User-Agent", fmt.Sprintf("%s v%s-%s %s", mnd.Title, version.Version, version.Revision, version.Branch))

	deadline, ok := req.Context().Deadline()
	if !ok {
		deadline = time.Now().Add(h.Client.Timeout)
	}

	timeout := time.Until(deadline).Round(time.Millisecond)

	for retry := 0; ; retry++ {
		mnd.Website.Add(req.Method+mnd.Requests, 1)

		if retry > 0 {
			if err := resetRetryBody(req); err != nil {
				return nil, err
			}
		}

		resp, err := h.Client.Do(req)
		if err == nil {
			for i, c := range resp.Cookies() {
				mnd.Log.ErrorfNoShare(reqID, "Unexpected cookie [%v/%v] returned from website: %s",
					reqID, i+1, len(resp.Cookies()), c.String())
			}

			if resp.StatusCode < http.StatusInternalServerError &&
				(resp.StatusCode != http.StatusBadRequest || resp.Header.Get("Content-Type") != "text/html") {
				mnd.Website.Add(req.Method+mnd.BytesSent, resp.Request.ContentLength)
				return resp, nil
			}

			// resp.StatusCode is 500 or higher, make that en error.
			// or resp.StatusCode is 400 and content-type is text/html (cloudflare error).
			size, _ := io.Copy(io.Discard, resp.Body) // must read the entire body when err == nil
			resp.Body.Close()                         // do not defer, because we're in a loop.
			mnd.Website.Add(req.Method+" Retries", 1)
			mnd.Website.Add(req.Method+mnd.BytesSent, resp.Request.ContentLength)
			mnd.Website.Add(req.Method+mnd.BytesReceived, size)
			// shoehorn a non-200 error into the empty http error.
			err = fmt.Errorf("%w: %s: %d bytes, %s", ErrNon200, req.URL, size, resp.Status)
		}

		switch {
		case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
			if retry == 0 {
				return resp, fmt.Errorf("website req timed out after %s: %s: %w", timeout, req.URL, err)
			}

			return resp, fmt.Errorf("[%d/%d] website req timed out after %s, giving up: %w",
				retry+1, h.Retries+1, timeout, err)
		case retry == h.Retries:
			return resp, fmt.Errorf("[%d/%d] website req failed: %w", retry+1, h.Retries+1, err)
		default:
			mnd.Log.ErrorfNoShare(reqID, "[%d/%d] website req failed, retrying in %s, error: %v",
				retry+1, h.Retries+1, RetryDelay, err)
			time.Sleep(RetryDelay)
		}
	}
}

// sendAndLogRequest sends a request to the website and logs the result.
func (s *server) sendAndLogRequest(ctx context.Context, data *Request) {
	mnd.Log.Trace(data.ReqID, "start: sendAndLogRequest", data.Route)
	defer mnd.Log.Trace(data.ReqID, "end: sendAndLogRequest", data.Route)

	switch resp, elapsed, err := s.sendRequest(ctx, data); {
	case data.LogMsg == "", errors.Is(err, ErrInvalidAPIKey):
		return
	case err != nil:
		mnd.Log.ErrorfNoShare(data.ReqID, "[%s requested] Sending (%v, buf=%d/%d): %s: %v%s",
			data.Event, elapsed, len(s.sendData), cap(s.sendData), data.LogMsg, err, resp)
	case !data.ErrorsOnly:
		mnd.Log.Printf(data.ReqID, "[%s requested] Sent %s (%v, buf=%d/%d): %s%s",
			data.Event, mnd.FormatBytes(resp.sent), elapsed, len(s.sendData), cap(s.sendData), data.LogMsg, resp)
	}
}

// sendRequest sends a request to the website and returns the result.
func (s *server) sendRequest(ctx context.Context, data *Request) (*Response, time.Duration, error) {
	if err := s.checkAPIKey(); err != nil {
		if data.respChan != nil {
			data.respChan <- &chResponse{
				Response: nil,
				Elapsed:  0,
				Error:    err,
			}
		}

		return nil, 0, err
	}

	var uri string

	if len(data.Params) > 0 {
		uri = data.Route.Path(data.Event, data.Params...)
	} else {
		uri = data.Route.Path(data.Event)
	}

	var (
		resp  *Response
		err   error
		start = time.Now()
	)

	if data.UploadFile != nil {
		resp, err = s.sendFile(ctx, uri, data.UploadFile)
	} else {
		resp, err = s.sendPayload(ctx, uri, data.Payload, data.LogPayload)
	}

	elapsed := time.Since(start).Round(time.Millisecond)

	if errors.Is(err, ErrInvalidAPIKey) {
		s.setInvalidKey(err)
	}

	if data.respChan != nil {
		data.respChan <- &chResponse{
			Response: resp,
			Elapsed:  elapsed,
			Error:    err,
		}
	}

	return resp, elapsed, err
}

// sendPayload sends a JSON payload to the website and returns the result.
func (s *server) sendPayload(ctx context.Context, uri string, payload any, log bool) (*Response, error) {
	reqID := mnd.Log.Trace(mnd.GetID(ctx), "start: sendPayload", uri)
	defer mnd.Log.Trace(reqID, "end: sendPayload", uri)

	bodyBytes, err := s.encodePayload(ctx, payload, log)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(ctx, s.getTimeout())
	defer cancel()

	code, size, body, err := s.sendJSONBody(ctx, BaseURL+uri, bodyBytes, log, func() ([]byte, error) {
		return s.encodePayload(ctx, payload, log)
	})
	if err != nil {
		return nil, err
	}

	resp, err := unmarshalResponse(BaseURL+uri, code, body)
	if resp != nil {
		resp.sent = size
	}

	return resp, err
}

func (s *server) encodePayload(ctx context.Context, payload any, log bool) ([]byte, error) {
	data, err := json.Marshal(payload)
	if err == nil {
		var torn map[string]any
		if err := json.Unmarshal(data, &torn); err == nil {
			host := s.payloadHost(ctx)
			private.Bind(host)
			torn["host"] = host
			torn["private"] = private.Info()
			torn["requestId"] = mnd.GetID(ctx)
			payload = torn
		}
	}

	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)

	if log {
		encoder.SetIndent("", " ")
	}

	if err := encoder.Encode(payload); err != nil {
		return nil, fmt.Errorf("encoding data to JSON (report this bug please): %w", err)
	}

	return buf.Bytes(), nil
}

// compressBzip2 compresses a payload using bzip2 if it's larger than 768 bytes.
// We send the compressed payload to the website, and the website decompresses it.
// A panic from the bzip2 library is returned as an error. The uncompressed body is
// written next to the debug log so the failing input can be replayed. sendJSON
// posts that body without compression when this returns an error.
//
//nolint:nonamedreturns // recover has to assign the named error after the library re-panics.
func (s *server) compressBzip2(data []byte) (buf *bytes.Buffer, compressed bool, err error) {
	const compressThreshold = 768

	if len(data) < compressThreshold || s.config.NoCompress {
		return bytes.NewBuffer(data), false, nil
	}

	defer func() {
		recovered := recover()
		if recovered == nil {
			return
		}

		buf = nil
		compressed = false
		err = fmt.Errorf("%w: %v; payload: %s", errBzipPanic, recovered, saveBzipPanicPayload(data))
	}()

	write := s.bzipWrite
	if write == nil {
		write = writeBzip2
	}

	var out bytes.Buffer
	if err = write(&out, data); err != nil {
		return nil, false, err
	}

	return &out, true, nil
}

const bzipLevel = 8

func writeBzip2(dst io.Writer, data []byte) error {
	zwriter, err := bzip2.NewWriter(dst, &bzip2.WriterConfig{Level: bzipLevel})
	if err != nil {
		return fmt.Errorf("creating bzip2 writer: %w", err)
	}

	if _, err = zwriter.Write(data); err != nil {
		_ = zwriter.Close()

		return fmt.Errorf("writing bzip2 data: %w", err)
	}

	if err = zwriter.Close(); err != nil {
		return fmt.Errorf("closing bzip2 writer: %w", err)
	}

	return nil
}

// bzipPanicFile is the single dump kept beside the debug log. Each panic overwrites it.
const bzipPanicFile = "bzip2-panic.json"

// saveBzipPanicPayload writes the exact bytes passed to the bzip2 writer.
// The file sits beside the debug log and replaces the previous dump.
// The returned string is a path or a reason it was not saved.
func saveBzipPanicPayload(data []byte) string {
	dir := os.TempDir()

	if mnd.Log != nil {
		if path := mnd.Log.DebugLogPath(); path != "" {
			dir = filepath.Dir(path)
		}
	}

	if err := os.MkdirAll(dir, mnd.Mode0750); err != nil {
		return fmt.Sprintf("not saved: %v", err)
	}

	path := filepath.Join(dir, bzipPanicFile)

	// Write a temp file and rename it so a failed write does not truncate the previous dump.
	tmp, err := os.CreateTemp(dir, bzipPanicFile+".*")
	if err != nil {
		return fmt.Sprintf("not saved: %v", err)
	}

	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op after a successful rename

	if err = tmp.Chmod(mnd.Mode0600); err != nil {
		_ = tmp.Close()

		return fmt.Sprintf("not saved: %v", err)
	}

	if _, err = tmp.Write(data); err != nil {
		_ = tmp.Close()

		return fmt.Sprintf("not saved: %v", err)
	}

	if err = tmp.Close(); err != nil {
		return fmt.Sprintf("not saved: %v", err)
	}

	if err = os.Rename(tmpName, path); err != nil {
		// Windows cannot replace an existing file with Rename.
		_ = os.Remove(path)

		if err = os.Rename(tmpName, path); err != nil {
			return fmt.Sprintf("not saved: %v", err)
		}
	}

	return path
}

// sendJSON posts a JSON payload to a URL. Returns the response body or an error.
// body is the data to send (possibly compressed). logData is the uncompressed data for logging; if nil, body is used.
func (s *server) sendJSON(
	ctx context.Context, url string, body *bytes.Buffer, log bool,
) (int, int, io.ReadCloser, error) {
	return s.sendJSONBody(ctx, url, body.Bytes(), log, nil)
}

func (s *server) sendJSONBody(
	ctx context.Context, url string, bodyBytes []byte, log bool, rebuild func() ([]byte, error),
) (int, int, io.ReadCloser, error) {
	reqID := mnd.Log.Trace(mnd.GetID(ctx), "start: sendJSON", url)
	defer mnd.Log.Trace(reqID, "end: sendJSON", url)

	compressed, addHeader := s.compressPayload(reqID, bodyBytes)
	sentSize := len(compressed)

	var req *http.Request
	if rebuild != nil {
		ctx = context.WithValue(ctx, retryBodyKey{}, func() error {
			fresh, rebuildErr := rebuild()
			if rebuildErr != nil {
				return rebuildErr
			}

			next, compressedOK := s.compressPayload(reqID, fresh)
			setReplayBody(req, next, compressedOK)
			sentSize = len(next)
			bodyBytes = fresh

			return nil
		})
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(compressed))
	if err != nil {
		return 0, 0, nil, fmt.Errorf("creating http request: %w", err)
	}

	req.Header.Set("Content-Type", mnd.ContentTypeJSON)
	req.Header.Set("X-Api-Key", s.config.Apps.APIKey)

	if addHeader {
		req.Header.Set("Content-Encoding", "bzip2")
	}

	start := time.Now()

	resp, err := s.client.Do(req)
	if err != nil {
		s.debughttplog(reqID, nil, url, start, sentSize, bodyBytes, nil)
		return 0, 0, nil, fmt.Errorf("making http request: %w", err)
	}

	if !mnd.Log.DebugEnabled() { // no debug, just return the body.
		return resp.StatusCode, sentSize, resp.Body, nil
	}

	return resp.StatusCode, sentSize, s.debugLogResponseBody(reqID, start, resp, url, sentSize, bodyBytes, log), nil
}

func resetRetryBody(req *http.Request) error {
	if rebuild, ok := req.Context().Value(retryBodyKey{}).(func() error); ok && rebuild != nil {
		if err := rebuild(); err != nil {
			return fmt.Errorf("rebuilding request body: %w", err)
		}

		return nil
	}

	if req.GetBody == nil {
		return nil
	}

	body, err := req.GetBody()
	if err != nil {
		return fmt.Errorf("resetting request body: %w", err)
	}

	req.Body = body

	return nil
}

func (s *server) compressPayload(reqID string, bodyBytes []byte) ([]byte, bool) {
	compressed, addHeader, err := s.compressBzip2(bodyBytes)
	if err != nil {
		// Errorf would enqueue another website post. The sender is this goroutine, so a full queue deadlocks.
		mnd.Log.ErrorfNoShare(reqID, "Compressing payload: %v", err)
		return bodyBytes, false
	}

	return compressed.Bytes(), addHeader
}

func setReplayBody(req *http.Request, body []byte, bzip bool) {
	replay := append([]byte(nil), body...)

	if bzip {
		req.Header.Set("Content-Encoding", "bzip2")
	} else {
		req.Header.Del("Content-Encoding")
	}

	req.Body = io.NopCloser(bytes.NewReader(replay))
	req.ContentLength = int64(len(replay))
	req.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(replay)), nil
	}
}

func (s *server) getTimeout() time.Duration {
	timeout := s.config.Timeout.Duration
	if timeout > MaxTimeout {
		timeout = MaxTimeout
	} else if timeout < MinTimeout {
		timeout = MinTimeout
	}

	const multiplier = 0.92

	// As the channel fills up, we reduce the timeout proportionally to avoid long waits.
	channelUtilization := float64(len(s.sendData)) / float64(cap(s.sendData))
	// Minimum timeout is 8% of original, maximum is 100% of original
	timeoutMultiplier := 1.0 - (channelUtilization * multiplier)

	return time.Duration(float64(timeout) * timeoutMultiplier)
}

// unmarshalResponse attempts to turn the reply from the website into structured data.
func unmarshalResponse(url string, code int, body io.ReadCloser) (*Response, error) {
	var (
		buf     bytes.Buffer
		resp    Response
		counter = datacounter.NewReaderCounter(body)
	)

	defer func() {
		resp.size = int64(counter.Count())
		mnd.Website.Add("POST"+mnd.BytesReceived, resp.size)
		body.Close()
	}()

	err := json.NewDecoder(io.TeeReader(counter, &buf)).Decode(&resp)
	if code < http.StatusOK || code > http.StatusIMUsed {
		var out error
		if err != nil {
			out = fmt.Errorf("%w: %s: %d %s (unmarshal error: %v), body: %s",
				ErrNon200, url, code, http.StatusText(code), err, buf.String()) //nolint:errorlint
		} else {
			out = fmt.Errorf("%w: %s: %d %s", ErrNon200, url, code, http.StatusText(code))
		}

		if code == http.StatusUnauthorized || code == http.StatusForbidden {
			out = fmt.Errorf("%w: %w", ErrInvalidAPIKey, out)
		}

		if err != nil {
			return nil, out
		}

		return &resp, out
	}

	if err != nil {
		return nil, fmt.Errorf("converting json response: %w, body: %s", err, buf.String())
	}

	return &resp, nil
}

// TestAPIKey tests if the API key is valid.
func TestAPIKey(ctx context.Context, apiKey string) error {
	reqID := mnd.Log.Trace(mnd.GetID(ctx), "start: TestApiKey")
	defer mnd.Log.Trace(reqID, "end: TestApiKey")

	if len(apiKey) != APIKeyLength {
		return errAPIKeyLength()
	}

	if site == nil {
		return ErrNoChannel // this will never happen, but we'll be safe.
	}

	path := BaseURL + ValidateRoute.Path(EventUser)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, path, nil)
	if err != nil {
		return fmt.Errorf("creating notifiarr.com request: %w", err)
	}

	req.Header.Set("X-Api-Key", apiKey)

	resp, err := site.client.Do(req)
	if err != nil {
		return fmt.Errorf("making notifiarr.com request: %w", err)
	}
	defer resp.Body.Close()

	_, _ = io.Copy(io.Discard, resp.Body)

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: %s", ErrInvalidAPIKey, resp.Status)
	}

	return nil
}
