package zellwo

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) { return fn(request) }

type contractFixture struct {
	OperationID string
	Binding     string
	Request     struct {
		Method, Path string
		Query        map[string]string
		Body         json.RawMessage
	}
	PathParams map[string]string
	Responses  []struct {
		Status int
		Body   json.RawMessage
	}
	Expect struct{ Attempts int }
}

func (fixture contractFixture) decodeQuery(t *testing.T, target any) {
	t.Helper()
	fields := reflect.ValueOf(target).Elem()
	for index := 0; index < fields.NumField(); index++ {
		value, supplied := fixture.Request.Query[fields.Type().Field(index).Tag.Get("json")]
		if !supplied {
			continue
		}
		field := fields.Field(index)
		if field.Kind() == reflect.Pointer {
			field.Set(reflect.New(field.Type().Elem()))
			field = field.Elem()
		}
		if field.Kind() == reflect.String {
			field.SetString(value)
			continue
		}
		number, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		field.SetInt(number)
	}
}

func (fixture contractFixture) decodeInput(t *testing.T, target any) {
	t.Helper()
	if err := decode(fixture.Request.Body, target); err != nil {
		t.Fatal(err)
	}
}

func equalJSON(t *testing.T, want, got []byte) {
	t.Helper()
	var left, right any
	if err := decode(want, &left); err != nil {
		t.Fatal(err)
	}
	if err := decode(got, &right); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(left, right) {
		t.Fatalf("JSON mismatch\nwant %s\n got %s", want, got)
	}
}

func TestContract(t *testing.T) {
	files, err := filepath.Glob("contract/cases/*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("no shared fixtures: %v", err)
	}
	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			var fixture contractFixture
			if err := json.Unmarshal(data, &fixture); err != nil {
				t.Fatal(err)
			}
			fixture.run(t)
		})
	}
}

func (fixture contractFixture) run(t *testing.T) {
	t.Helper()
	attempts := 0
	transport := roundTripFunc(func(request *http.Request) (*http.Response, error) {
		if attempts >= len(fixture.Responses) {
			t.Fatal("unexpected extra request")
		}
		fixture.checkRequest(t, request)
		response := fixture.Responses[attempts]
		attempts++
		return &http.Response{StatusCode: response.Status, Body: io.NopCloser(bytes.NewReader(response.Body))}, nil
	})
	client, err := New("acme", "fixture-token", WithHTTPClient(&http.Client{Transport: transport}))
	if err != nil {
		t.Fatal(err)
	}
	result, err := fixture.call(t, client)
	if attempts != fixture.Expect.Attempts {
		t.Fatalf("attempts=%d, want %d", attempts, fixture.Expect.Attempts)
	}
	response := fixture.Responses[attempts-1]
	if response.Status >= 300 {
		var failure *APIError
		var expected struct{ Field, Detail string }
		_ = json.Unmarshal(response.Body, &expected)
		if !errors.As(err, &failure) || failure.Status != response.Status ||
			failure.Field != expected.Field || (expected.Detail != "" && failure.Detail != expected.Detail) {
			t.Fatalf("unexpected API error: %#v", err)
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if response.Status == 204 {
		if result != nil {
			t.Fatalf("expected no result, got %v", result)
		}
		return
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	equalJSON(t, response.Body, encoded)
}

func (fixture contractFixture) checkRequest(t *testing.T, request *http.Request) {
	t.Helper()
	want := fixture.Request
	if request.Method != want.Method || request.URL.Path != want.Path || request.URL.Host != "acme.zellwo.com" {
		t.Fatalf("unexpected request %s %s", request.Method, request.URL)
	}
	if request.Header.Get("Authorization") != "Bearer fixture-token" ||
		request.Header.Get("Accept") != "application/json" || request.Header.Get("User-Agent") != userAgent {
		t.Fatalf("unexpected headers: %v", request.Header)
	}
	query := request.URL.Query()
	if len(query) != len(want.Query) {
		t.Fatalf("unexpected query %v", query)
	}
	for key, expected := range want.Query {
		if !reflect.DeepEqual(query[key], []string{expected}) {
			t.Fatalf("query %s=%v, want %q", key, query[key], expected)
		}
	}
	if want.Body == nil {
		if request.Body != nil || request.Header.Get("Content-Type") != "" {
			t.Fatal("unexpected request body")
		}
		return
	}
	if request.Body == nil || request.Header.Get("Content-Type") != "application/json" {
		t.Fatal("expected JSON request body")
	}
	body, err := io.ReadAll(request.Body)
	if err != nil {
		t.Fatal(err)
	}
	equalJSON(t, want.Body, body)
}
