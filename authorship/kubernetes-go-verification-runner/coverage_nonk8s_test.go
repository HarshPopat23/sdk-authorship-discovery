package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNonK8sSDKDiscoveryUnsupported(t *testing.T) {
	dir := t.TempDir()
	goMod := "module example.com/nonk8ssdk\n\ngo 1.21\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	src := `package nonk8ssdk

import (
	"context"
	"net/http"
)

type Repo struct {
	Name string
}

type Response struct {
	*http.Response
}

type ReposService struct{}

func (s *ReposService) Get(ctx context.Context, owner, repo string) (*Repo, *Response, error) {
	return &Repo{Name: repo}, nil, nil
}

type Client struct {
	Repos *ReposService
}

func NewClient(httpClient *http.Client) *Client {
	return &Client{Repos: &ReposService{}}
}
`
	if err := os.WriteFile(filepath.Join(dir, "client.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := DiscoverPlanFromSDK(nil, dir, []string{"example.com/nonk8ssdk"}, "", "")
	if err == nil {
		t.Fatal("expected DiscoverPlanFromSDK to fail on non-Kubernetes *http.Client SDK")
	}
	if !strings.Contains(err.Error(), "no HTTP transport config struct found") {
		t.Fatalf("unexpected error: %v", err)
	}
	t.Logf("offline non-K8s SDK fixture rejected as expected: %v", err)

	if probeDir := os.Getenv("RC_GOGITHUB_PROBE_DIR"); probeDir != "" {
		_, gErr := DiscoverPlanFromSDK(nil, probeDir, []string{"github.com/google/go-github/v69/github"}, "", "")
		if gErr == nil {
			t.Fatal("expected DiscoverPlanFromSDK to fail on go-github")
		}
		t.Logf("real go-github v69.2.0 rejected as expected: %v", gErr)
	}
}
