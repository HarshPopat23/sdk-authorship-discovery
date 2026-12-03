package main

import (
	"testing"
)

func TestCaptureListAndWatch(t *testing.T) {
	records, err := CaptureListAndWatch("perm-demo")
	if err != nil {
		t.Fatalf("CaptureListAndWatch failed: %v", err)
	}
	if len(records) != 2 {
		t.Fatalf("expected 2 captured requests, got %d", len(records))
	}
	listReq, watchReq := records[0], records[1]
	if listReq.Method != "GET" || watchReq.Method != "GET" {
		t.Fatalf("expected GET methods, got %q and %q", listReq.Method, watchReq.Method)
	}
	if listReq.Path != "/api/v1/namespaces/perm-demo/pods" || watchReq.Path != listReq.Path {
		t.Fatalf("expected identical collection path, got %q and %q", listReq.Path, watchReq.Path)
	}
	if _, hasWatch := listReq.DecodedQuery["watch"]; hasWatch {
		t.Fatalf("List request unexpectedly included watch query: %v", listReq.DecodedQuery)
	}
	if vals := watchReq.DecodedQuery["watch"]; len(vals) != 1 || vals[0] != "true" {
		t.Fatalf("expected client-go Watch to send watch=[true], got %v", watchReq.DecodedQuery)
	}
}
