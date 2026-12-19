package zellwo

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestClientIsolation(t *testing.T) {
	for _, test := range []struct{ workspace, host, token string }{
		{"acme", "acme.zellwo.com", "first-token"},
		{"https://example.com:8443/", "example.com:8443", "second-token"},
	} {
		t.Run(test.workspace, func(t *testing.T) {
			t.Parallel()
			transport := roundTripFunc(func(request *http.Request) (*http.Response, error) {
				if request.URL.Host != test.host || request.Header.Get("Authorization") != "Bearer "+test.token {
					t.Fatal("request escaped its workspace configuration")
				}
				return &http.Response{StatusCode: 204, Body: unreadableBody{}}, nil
			})
			client, err := New(test.workspace, test.token, WithHTTPClient(&http.Client{Transport: transport}))
			if err != nil {
				t.Fatal(err)
			}
			if err := client.Events.Log(context.Background(), Event{Event: "pageview"}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

type unreadableBody struct{}

func (unreadableBody) Read([]byte) (int, error) { panic("204 response body was read") }
func (unreadableBody) Close() error             { return nil }

func TestClientAttemptPolicy(t *testing.T) {
	for _, test := range []struct {
		name, method              string
		status, retries, attempts int
		transportErr              error
	}{
		{name: "GET exhaustion", method: http.MethodGet, status: 503, retries: 2, attempts: 3},
		{name: "GET retries disabled", method: http.MethodGet, status: 503, attempts: 1},
		{name: "GET permanent error", method: http.MethodGet, status: 403, retries: 2, attempts: 1},
		{name: "ambiguous write timeout", method: http.MethodPost, transportErr: context.DeadlineExceeded, retries: 2, attempts: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			attempts := 0
			transport := roundTripFunc(func(request *http.Request) (*http.Response, error) {
				attempts++
				if test.transportErr != nil {
					if request.GetBody != nil {
						t.Fatal("write is replayable by transport")
					}
					return nil, test.transportErr
				}
				return &http.Response{StatusCode: test.status, Body: io.NopCloser(strings.NewReader("gateway"))}, nil
			})
			client, err := New("acme", "test-token", WithHTTPClient(&http.Client{Transport: transport}), WithGETRetries(test.retries))
			if err != nil {
				t.Fatal(err)
			}
			if test.method == http.MethodGet {
				_, err = client.Contacts.Get(context.Background(), ContactsGetQuery{})
				var failure *APIError
				if !errors.As(err, &failure) || failure.Status != test.status || failure.Detail == "gateway" {
					t.Fatalf("unexpected API error %#v", err)
				}
			} else {
				_, err = client.Messages.Send(context.Background(), MessageIn{})
				if !errors.Is(err, context.DeadlineExceeded) {
					t.Fatalf("unexpected transport error %v", err)
				}
			}
			if attempts != test.attempts {
				t.Fatalf("got %d attempts, want %d", attempts, test.attempts)
			}
		})
	}
}

func TestRetryAfter(t *testing.T) {
	if delay := backoff(0, "5"); delay != 5*time.Second {
		t.Fatalf("got %s", delay)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := wait(ctx, time.Hour); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
}

func TestResponseBoundaries(t *testing.T) {
	for _, test := range []struct {
		name, body string
		status     int
	}{
		{name: "unexpected empty response", status: 204},
		{name: "malformed success", body: `{"id":`, status: 200},
		{name: "redirect", body: "redirect", status: 302},
	} {
		t.Run(test.name, func(t *testing.T) {
			attempts := 0
			client, err := New("acme", "test-token", WithHTTPClient(&http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
				attempts++
				return &http.Response{
					StatusCode: test.status,
					Header:     http.Header{"Location": []string{"https://example.com/"}},
					Body:       io.NopCloser(strings.NewReader(test.body)),
				}, nil
			})}))
			if err != nil {
				t.Fatal(err)
			}
			_, err = client.Contacts.Get(context.Background(), ContactsGetQuery{})
			var malformed *ResponseError
			var redirected *APIError
			if test.status < 300 && !errors.As(err, &malformed) {
				t.Fatalf("unexpected malformed response result %v", err)
			}
			if test.status == 302 && (!errors.As(err, &redirected) || redirected.Status != 302) {
				t.Fatalf("unexpected redirect result %v", err)
			}
			if attempts != 1 {
				t.Fatalf("got %d attempts", attempts)
			}
		})
	}
}
