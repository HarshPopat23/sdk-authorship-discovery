package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"sync"
	"testing"
	"time"
)

// A controlled local server supplies actual 409/404 responses; this is not Microcks evidence.
func TestRetrySequenceAndIsolation(t *testing.T) {
	for _, missing := range []bool{false, true} {
		t.Run(map[bool]string{false: "conflict_then_success", true: "missing_intermediate_response"}[missing], func(t *testing.T) {
			var mu sync.Mutex
			attempts := map[string]int{}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				defer mu.Unlock()
				trace := r.Header.Get("X-Trace-Id")
				if trace == "" {
					t.Error("missing trace")
				}
				w.Header().Set("Content-Type", "application/json")
				if r.Method == "PUT" {
					attempts[trace]++
					if missing {
						w.WriteHeader(404)
						json.NewEncoder(w).Encode(map[string]any{"kind": "Status", "apiVersion": "v1", "status": "Failure", "reason": "NotFound", "code": 404})
						return
					}
					if attempts[trace] == 1 {
						w.WriteHeader(409)
						json.NewEncoder(w).Encode(map[string]any{"kind": "Status", "apiVersion": "v1", "status": "Failure", "reason": "Conflict", "code": 409})
						return
					}
				}
				json.NewEncoder(w).Encode(map[string]any{"apiVersion": "v1", "kind": "ConfigMap", "metadata": map[string]string{"name": "fixture-item", "namespace": "demo", "resourceVersion": "1"}})
			}))
			defer server.Close()
			traces := map[string]bool{}
			for i := 0; i < 2; i++ {
				result, err := invoke(context.Background(), server.URL, "Kubernetes", "unversioned", "handwritten-configmap-get-update-retry")
				if err != nil {
					t.Fatal(err)
				}
				if traces[result.TraceID] {
					t.Fatal("trace reused")
				}
				traces[result.TraceID] = true
				var methods []string
				var statuses []int
				for _, req := range result.Requests {
					methods = append(methods, req.Method)
					statuses = append(statuses, req.Status)
				}
				expected := []string{"GET", "PUT", "GET", "PUT"}
				expectedStatuses := []int{200, 409, 200, 200}
				if missing {
					expected = []string{"GET", "PUT"}
					expectedStatuses = []int{200, 404}
				}
				if !reflect.DeepEqual(methods, expected) {
					t.Fatalf("methods: %v", methods)
				}
				if result.SDKSuccess == missing {
					t.Fatalf("unexpected success: %v", result)
				}
				if !reflect.DeepEqual(statuses, expectedStatuses) || result.ResponseVerified == missing {
					t.Fatalf("unexpected response evidence: %v", result)
				}
				if attempts[result.TraceID] != len(expectedStatuses)/2 {
					t.Fatal("request attempts leaked between invocation traces")
				}
			}
		})
	}
}

func TestSequenceTerminatesOnDeadline(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(time.Second):
		}
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	started := time.Now()
	result, err := invoke(ctx, server.URL, "Kubernetes", "unversioned", "handwritten-configmap-get-update-retry")
	if err != nil || result.SDKSuccess || result.ResponseVerified || time.Since(started) > time.Second {
		t.Fatalf("invocation did not terminate on its deadline: %v, %v", result, err)
	}
	if len(result.Requests) != 1 || !result.Requests[0].TransportError {
		t.Fatalf("missing failed-request evidence: %v", result.Requests)
	}
}

func TestSafeQueryValues(t *testing.T) {
	got := safeQueryValues(url.Values{"force": {"false"}, "watch": {"true", "false"}, "token": {"secret"}, "forceExtra": {"secret"}})
	want := map[string][]string{"force": {"false"}, "watch": {"true", "false"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected query: %v", got)
	}
	if got := safeQueryValues(url.Values{"force": {"secret", "FALSE", "false", "false"}, "watch": {"0"}}); !reflect.DeepEqual(got, map[string][]string{"force": {"false", "false"}}) {
		t.Fatalf("unsafe or repeated query handling: %v", got)
	}
	if got := safeQueryValues(url.Values{"force": {"false", "false", "false", "false", "false", "false", "false", "false", "false"}}); len(got) != 0 {
		t.Fatalf("unbounded query diagnostics: %v", got)
	}
}
