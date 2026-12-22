// Package zellwo provides a Go client for the Zellwo Basic API.
package zellwo

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const userAgent = "zellwo-go/0.3.0"

var workspaceSlug = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

var (
	apiPath    = regexp.MustCompile(`^/api/(?:[A-Za-z0-9._~!$&'()*+,;=:@/-]|%[0-9A-Fa-f]{2})*$`)
	dotSegment = regexp.MustCompile(`(?i)(?:/|%2f|%5c)(?:\.|%2e){1,2}(?:/|%2f|%5c|$)`)
)

// Client is safe to share across goroutines when its exported resources are left intact.
type Client struct {
	Contacts      ContactsResource
	Audiences     AudiencesResource
	Articles      ArticlesResource
	Tasks         TasksResource
	Campaigns     CampaignsResource
	Companies     CompaniesResource
	Products      ProductsResource
	Conversations ConversationsResource
	Messages      MessagesResource
	Events        EventsResource
	origin        string
	token         string
	reads         http.Client
	writes        http.Client
	retries       int
}

// Option configures a new client.
type Option func(*settings) error

type settings struct {
	httpClient *http.Client
	timeout    time.Duration
	retries    int
}

// WithHTTPClient injects HTTP settings and a transport. The SDK copies the client.
func WithHTTPClient(client *http.Client) Option {
	return func(config *settings) error {
		if client == nil {
			return &ConfigError{"HTTP client is nil"}
		}
		config.httpClient = client
		return nil
	}
}

// WithTimeout sets the per-attempt timeout. Zero permits a context-only deadline.
func WithTimeout(timeout time.Duration) Option {
	return func(config *settings) error {
		if timeout < 0 {
			return &ConfigError{"timeout must be non-negative"}
		}
		config.timeout = timeout
		return nil
	}
}

// WithGETRetries sets the additional attempts after a retryable GET failure.
func WithGETRetries(retries int) Option {
	return func(config *settings) error {
		if retries < 0 || retries > 2 {
			return &ConfigError{"GET retries must be between zero and two"}
		}
		config.retries = retries
		return nil
	}
}

// New configures a client for a workspace slug or HTTPS origin and a bearer token.
func New(workspace, token string, options ...Option) (*Client, error) {
	origin, err := workspaceOrigin(workspace)
	if err != nil {
		return nil, err
	}
	if token == "" || strings.IndexFunc(token, func(r rune) bool { return r <= ' ' || r >= 127 }) >= 0 {
		return nil, &ConfigError{"provide a valid bearer token"}
	}
	config := settings{httpClient: http.DefaultClient, timeout: 10 * time.Second, retries: 2}
	for _, option := range options {
		if option == nil {
			return nil, &ConfigError{"option is nil"}
		}
		if err := option(&config); err != nil {
			return nil, err
		}
	}
	reads, writes := clients(config)
	client := &Client{origin: origin, token: token, reads: reads, writes: writes, retries: config.retries}
	client.Contacts = ContactsResource{client}
	client.Audiences = AudiencesResource{client}
	client.Articles = ArticlesResource{client}
	client.Tasks = TasksResource{client}
	client.Campaigns = CampaignsResource{client}
	client.Companies = CompaniesResource{client}
	client.Products = ProductsResource{client}
	client.Conversations = ConversationsResource{client}
	client.Messages = MessagesResource{client}
	client.Events = EventsResource{client}
	return client, nil
}

func workspaceOrigin(workspace string) (string, error) {
	if workspaceSlug.MatchString(workspace) {
		return "https://" + workspace + ".zellwo.com", nil
	}
	origin, err := url.Parse(workspace)
	if err != nil || origin.Scheme != "https" || origin.Hostname() == "" || origin.User != nil ||
		(origin.EscapedPath() != "" && origin.EscapedPath() != "/") || origin.RawQuery != "" ||
		origin.ForceQuery || strings.Contains(workspace, "#") {
		return "", &ConfigError{"workspace must be a slug or HTTPS origin"}
	}
	return "https://" + origin.Host, nil
}

func clients(config settings) (http.Client, http.Client) {
	reads := *config.httpClient
	reads.Timeout = config.timeout
	reads.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	writes := reads
	transport := reads.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	if standard, ok := transport.(*http.Transport); ok {
		dedicated := standard.Clone()
		// Use a fresh HTTP/1 connection for writes to avoid transport-level replay.
		dedicated.DisableKeepAlives = true
		dedicated.ForceAttemptHTTP2 = false
		dedicated.TLSNextProto = make(map[string]func(string, *tls.Conn) http.RoundTripper)
		if dedicated.TLSClientConfig != nil {
			dedicated.TLSClientConfig = dedicated.TLSClientConfig.Clone()
			dedicated.TLSClientConfig.NextProtos = []string{"http/1.1"}
		}
		writes.Transport = dedicated
	}
	return reads, writes
}

// ConfigError indicates invalid client configuration.
type ConfigError struct{ Detail string }

func (err *ConfigError) Error() string { return "zellwo configuration: " + err.Detail }

// InputError indicates input that could not be sent.
type InputError struct{ Detail string }

func (err *InputError) Error() string { return "zellwo input: " + err.Detail }

// APIError describes a rejected API request.
type APIError struct {
	Status int
	Detail string
	Field  string
}

func (err *APIError) Error() string { return fmt.Sprintf("zellwo API returned HTTP %d", err.Status) }

// TransportError reports a failed HTTP exchange and unwraps cancellation or timeout.
type TransportError struct{ cause error }

func (*TransportError) Error() string     { return "zellwo HTTP exchange failed" }
func (err *TransportError) Unwrap() error { return err.cause }

// ResponseError indicates invalid JSON in a successful response.
type ResponseError struct{ Status int }

func (err *ResponseError) Error() string {
	return fmt.Sprintf("zellwo received an invalid HTTP %d response body", err.Status)
}

// Request calls any API path the token may use and decodes its JSON into result.
// Paths and answers are not covered by SDK versioning. An empty answer leaves
// result unchanged and a nil result discards the body. When ctx has a deadline
// it replaces the client timeout for this call.
func (client *Client) Request(ctx context.Context, method, path string, query url.Values, body, result any) error {
	// Keep the token on the workspace host: no origin, query, fragment or dot segment, also percent-encoded.
	if !apiPath.MatchString(path) || dotSegment.MatchString(path) {
		return &InputError{"expected a percent-encoded path under /api/ without a query, fragment or dot segments"}
	}
	call := *client
	if _, ok := ctx.Deadline(); ok {
		call.reads.Timeout, call.writes.Timeout = 0, 0
	}
	return call.request(ctx, method, path, query, body, result)
}

// request accepts any success status and any JSON when no success status is named.
func (client *Client) request(ctx context.Context, method, path string, query url.Values, input, result any, success ...int) error {
	var payload []byte
	if input != nil {
		var err error
		payload, err = json.Marshal(input)
		if err != nil {
			return &InputError{"could not encode JSON body"}
		}
	}
	endpoint := client.origin + path
	if len(query) != 0 {
		endpoint += "?" + query.Encode()
	}
	retries := 0
	if method == http.MethodGet {
		retries = client.retries
	}
	for attempt := 0; ; attempt++ {
		status, retryAfter, err := client.attempt(ctx, method, endpoint, payload, result, success)
		if attempt == retries || !retryable(status, err) || ctx.Err() != nil {
			return err
		}
		delay := backoff(attempt, retryAfter)
		if client.reads.Timeout > 0 && delay >= client.reads.Timeout {
			return err
		}
		if deadline, ok := ctx.Deadline(); ok && delay >= time.Until(deadline) {
			return err
		}
		if err := wait(ctx, delay); err != nil {
			return &TransportError{err}
		}
	}
}

func (client *Client) attempt(ctx context.Context, method, endpoint string, payload []byte, result any, success []int) (int, string, error) {
	var reader io.Reader
	if payload != nil {
		reader = bytes.NewReader(payload)
	}
	request, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return 0, "", &InputError{"could not construct HTTP request"}
	}
	request.Header.Set("Authorization", "Bearer "+client.token)
	request.Header.Set("User-Agent", userAgent)
	request.Header.Set("Accept", "application/json")
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}

	httpClient := &client.reads
	if method != http.MethodGet {
		httpClient = &client.writes
		request.GetBody = nil
	}
	response, err := httpClient.Do(request)
	if err != nil {
		var exchange *url.Error
		if errors.As(err, &exchange) {
			err = exchange.Err
		}
		return 0, "", &TransportError{err}
	}
	defer response.Body.Close()
	return response.StatusCode, response.Header.Get("Retry-After"), readResponse(response, result, success)
}

func readResponse(response *http.Response, result any, success []int) error {
	status := response.StatusCode
	if status < 200 || status >= 300 {
		failure := &APIError{Status: status, Detail: http.StatusText(status)}
		data, err := io.ReadAll(io.LimitReader(response.Body, 64<<10))
		if err == nil {
			var fields struct {
				Detail string
				Field  string
			}
			if json.Unmarshal(data, &fields) == nil {
				if fields.Detail != "" {
					failure.Detail = fields.Detail
				}
				failure.Field = fields.Field
			}
		}
		if failure.Detail == "" {
			failure.Detail = "API request failed"
		}
		return failure
	}
	if len(success) != 0 && !slices.Contains(success, status) {
		return &ResponseError{Status: status}
	}
	if status == http.StatusNoContent {
		return nil
	}
	data, err := io.ReadAll(response.Body)
	if err != nil {
		return &TransportError{err}
	}
	if len(success) == 0 {
		if len(data) == 0 || result == nil {
			return nil
		}
		if !json.Valid(data) || decode(data, result) != nil {
			return &ResponseError{Status: status}
		}
		return nil
	}
	if !json.Valid(data) || bytes.Equal(bytes.TrimSpace(data), []byte("null")) || decode(data, result) != nil {
		return &ResponseError{Status: status}
	}
	return nil
}

func retryable(status int, err error) bool {
	var transport *TransportError
	if errors.As(err, &transport) {
		return !errors.Is(err, context.Canceled)
	}
	switch status {
	case 429, 500, 502, 503, 504:
		return true
	default:
		return false
	}
}

func backoff(attempt int, retryAfter string) time.Duration {
	base := 100 * time.Millisecond << attempt
	delay := base + time.Duration(rand.Int64N(int64(base)))
	if seconds, err := strconv.ParseUint(strings.TrimSpace(retryAfter), 10, 32); err == nil {
		return max(delay, time.Duration(seconds)*time.Second)
	}
	if date, err := http.ParseTime(retryAfter); err == nil {
		return max(delay, time.Until(date))
	}
	return delay
}

func wait(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
