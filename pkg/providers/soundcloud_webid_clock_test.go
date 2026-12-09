package providers

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

type webID392Transport func(*http.Request) (*http.Response, error)

func (f webID392Transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Use a virtual clock and an in-memory transport, not an implementation-specific
// cache timestamp or a live website. A public client ID can rotate while the
// process and site stay up. Later, a short site outage must not disable an ID
// that the API still accepts.
func TestWebID392RotationAndOutage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const site = "https://webid392.invalid"
		const a = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		const b = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
		id := a
		requests := 0
		unavailable := false
		h := &http.Client{Transport: webID392Transport(func(r *http.Request) (*http.Response, error) {
			var body string
			code := http.StatusOK
			switch r.URL.Path {
			case "/":
				requests++
				if unavailable {
					code = http.StatusServiceUnavailable
				} else {
					body = `<script src="` + site + `/site.js"></script>`
				}
			case "/site.js":
				body = fmt.Sprintf(`client_id:"%s"`, id)
			default:
				t.Fatalf("unexpected request: %s", r.URL)
			}
			return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
		})}
		defer func() { scWebMu.Lock(); delete(scWebIDs, site); scWebMu.Unlock() }()
		sc := &SoundCloud{SiteURL: site, HTTP: h}
		check := func(want string, n int) {
			t.Helper()
			got, err := sc.webClientID(context.Background(), false)
			if err != nil || got != want || requests != n {
				t.Fatalf("ID=%q, site requests=%d, error=%v; want %q, %d requests", got, requests, err, want, n)
			}
		}
		check(a, 1)
		id = b
		time.Sleep(23 * time.Hour)
		check(a, 1)
		time.Sleep(time.Hour)
		check(b, 2)
		unavailable = true
		time.Sleep(24 * time.Hour)
		check(b, 3)
		check(b, 3)
		if _, err := sc.webClientID(context.Background(), true); err == nil {
			t.Fatal("explicit rejection must not fall back to cached ID")
		}
	})
}
