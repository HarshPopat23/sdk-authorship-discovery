package main

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestRecorderClonesAndCaptures(t *testing.T) {
	original, _ := http.NewRequest("GET", "http://127.0.0.1/private?secret=not-recorded", nil)
	original.Header.Set("Authorization", "not-recorded")
	recorder := &Recorder{
		TraceID:      "0123456789abcdef0123456789abcdef",
		ParentSpanID: "0123456789abcdef",
		Next: transportFunc(func(r *http.Request) (*http.Response, error) {
			if r.Header.Get("X-Trace-Id") != "0123456789abcdef0123456789abcdef" {
				t.Fatal("X-Trace-Id not propagated")
			}
			if r.Header.Get("traceparent") != "00-0123456789abcdef0123456789abcdef-0123456789abcdef-01" {
				t.Fatal("traceparent not propagated")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("not-recorded"))}, nil
		}),
	}
	response, err := recorder.RoundTrip(original)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if original.Header.Get("X-Trace-Id") != "" || original.Header.Get("traceparent") != "" {
		t.Fatal("original request mutated")
	}
	if len(recorder.Requests) != 1 || !recorder.Requests[0].HasQuery || len(recorder.Requests[0].QueryKeys) != 1 || recorder.Requests[0].QueryKeys[0] != "secret" || recorder.Requests[0].Status != 200 || recorder.Requests[0].Path != "/private" {
		t.Fatal(recorder.Requests)
	}
}

func TestRecorderTransportFailure(t *testing.T) {
	recorder := &Recorder{Next: transportFunc(func(*http.Request) (*http.Response, error) { return nil, errors.New("private error") })}
	req, _ := http.NewRequest("GET", "http://127.0.0.1/failure", nil)
	_, err := recorder.RoundTrip(req)
	if err == nil || len(recorder.Requests) != 1 || !recorder.Requests[0].TransportError || recorder.Requests[0].Status != 0 {
		t.Fatal("lost failure evidence")
	}
}

func TestClassifyCallError(t *testing.T) {
	if _, cat := classifyCallError(errors.New("bad"), nil, false, nil); cat != "constructor_error" {
		t.Fatalf("expected constructor_error, got %s", cat)
	}
	if _, cat := classifyCallError(nil, errors.New("pre-req"), false, nil); cat != "sdk_error_before_request" {
		t.Fatalf("expected sdk_error_before_request, got %s", cat)
	}
	if _, cat := classifyCallError(nil, errors.New("net"), false, []Request{{TransportError: true}}); cat != "transport_error" {
		t.Fatalf("expected transport_error, got %s", cat)
	}
	if _, cat := classifyCallError(nil, errors.New("400"), false, []Request{{Status: 400}}); cat != "http_api_error" {
		t.Fatalf("expected http_api_error, got %s", cat)
	}
	if _, cat := classifyCallError(nil, errors.New("decode"), false, []Request{{Status: 200}}); cat != "sdk_decode_or_client_error" {
		t.Fatalf("expected sdk_decode_or_client_error, got %s", cat)
	}
	if _, cat := classifyCallError(nil, nil, false, []Request{{Status: 200}}); cat != "response_check_failed" {
		t.Fatalf("expected response_check_failed, got %s", cat)
	}
	if _, cat := classifyCallError(nil, nil, true, []Request{{Status: 200}}); cat != "none" {
		t.Fatalf("expected none, got %s", cat)
	}
}
