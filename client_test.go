package zellwo

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"reflect"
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

func TestRequestAnswers(t *testing.T) {
	object := map[string]any{"id": "1"}
	for _, test := range []struct {
		name, body string
		status     int
		want       any
	}{
		{name: "object", body: `{"id":"1"}`, status: 200, want: object},
		{name: "list", body: `[{"id":"1"}]`, status: 202, want: []any{object}},
		{name: "no content", status: 204},
		{name: "empty", status: 200},
	} {
		t.Run(test.name, func(t *testing.T) {
			client, err := New("acme", "test-token", WithHTTPClient(&http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
				if request.URL.String() != "https://acme.zellwo.com/api/v1/contacts?q=a%2Bb" || request.Header.Get("Authorization") != "Bearer test-token" {
					t.Fatalf("unexpected request %s", request.URL)
				}
				return &http.Response{StatusCode: test.status, Body: io.NopCloser(strings.NewReader(test.body))}, nil
			})}))
			if err != nil {
				t.Fatal(err)
			}
			var result any
			if err := client.Request(context.Background(), http.MethodGet, "/api/v1/contacts", url.Values{"q": {"a+b"}}, nil, &result); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(result, test.want) {
				t.Fatalf("got %#v, want %#v", result, test.want)
			}
		})
	}
}

func TestRequestWritesOnceAndUsesTheContextDeadline(t *testing.T) {
	attempts, body := 0, ""
	refuse := roundTripFunc(func(request *http.Request) (*http.Response, error) {
		attempts++
		data, _ := io.ReadAll(request.Body)
		body = string(data)
		return &http.Response{StatusCode: 503, Body: io.NopCloser(strings.NewReader(`{"detail":"Refused","field":"email"}`))}, nil
	})
	client, err := New("acme", "test-token", WithHTTPClient(&http.Client{Transport: refuse}))
	if err != nil {
		t.Fatal(err)
	}
	err = client.Request(context.Background(), http.MethodPost, "/api/v1/contacts", nil, map[string]any{"id": 1}, nil)
	var failure *APIError
	if !errors.As(err, &failure) || *failure != (APIError{503, "Refused", "email"}) || attempts != 1 || body != `{"id":1}` {
		t.Fatalf("got %#v after %d attempts with %s", err, attempts, body)
	}
	slow := roundTripFunc(func(request *http.Request) (*http.Response, error) {
		select {
		case <-request.Context().Done():
			return nil, request.Context().Err()
		case <-time.After(60 * time.Millisecond):
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("[]"))}, nil
		}
	})
	client, err = New("acme", "test-token", WithHTTPClient(&http.Client{Transport: slow}), WithTimeout(10*time.Millisecond), WithGETRetries(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Request(context.Background(), http.MethodGet, "/api/v1/contacts", nil, nil, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("client timeout was not applied: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Request(ctx, http.MethodGet, "/api/v1/contacts", nil, nil, nil); err != nil {
		t.Fatalf("context deadline did not replace the client timeout: %v", err)
	}
}

func TestRequestRefusesForeignPaths(t *testing.T) {
	client, err := New("acme", "test-token", WithHTTPClient(&http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		t.Fatalf("unexpected request %s", request.URL)
		return nil, nil
	})}))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"https://other.example.com/api/x", "//other.example.com/api/x", "/other", "/api", "/api/../admin", "/api/v1/..", "/api/%2e%2E/admin", "/api/v1/.%2e%2fadmin", "/api/x%5c..%5cadmin", "/api/x\\..\\admin", "/api/x?a=1", "/api/x#a", "/api/x y", "/api/x%2", "/api/x\n"} {
		var refused *InputError
		if err := client.Request(context.Background(), http.MethodGet, path, nil, nil, nil); !errors.As(err, &refused) {
			t.Fatalf("%q was not refused: %v", path, err)
		}
	}
}
