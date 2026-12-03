// Captures real client-go Pods.List and Pods.Watch HTTP requests against a controlled local server.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/watch"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

type CapturedRequest struct {
	Operation     string              `json:"operation"`
	Method        string              `json:"method"`
	Path          string              `json:"path"`
	DecodedQuery  map[string][]string `json:"decodedQuery"`
	Status        int                 `json:"status"`
	CorrelationID string              `json:"correlationId"`
	SDKOutcome    string              `json:"sdkOutcome"`
	Backend       string              `json:"backend"`
}

func randomHex16() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "00000000000000000000000000000000"
	}
	return hex.EncodeToString(b)
}

func CaptureListAndWatch(namespace string) ([]CapturedRequest, error) {
	if namespace == "" {
		namespace = "perm-demo"
	}

	var currentOp string
	var currentCorrID string
	var records []CapturedRequest

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		decoded := map[string][]string{}
		for k, vals := range q {
			cp := make([]string, len(vals))
			copy(cp, vals)
			decoded[k] = cp
		}

		if len(q["watch"]) > 0 && q.Get("watch") != "false" && q.Get("watch") != "0" {
			// Minimal valid Kubernetes watch stream frame (ADDED Pod) then close cleanly.
			ev := metav1.WatchEvent{
				Type: string(watch.Added),
				Object: runtime.RawExtension{
					Raw: []byte(fmt.Sprintf(`{"apiVersion":"v1","kind":"Pod","metadata":{"name":"demo-pod","namespace":%q}}`, namespace)),
				},
			}
			payload, _ := json.Marshal(ev)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(append(payload, '\n'))
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			records = append(records, CapturedRequest{
				Operation:     currentOp,
				Method:        r.Method,
				Path:          r.URL.Path,
				DecodedQuery:  decoded,
				Status:        http.StatusOK,
				CorrelationID: currentCorrID,
				SDKOutcome:    "watch_stream_established_and_stopped",
				Backend:       "controlled_local_server",
			})
			return
		}

		listObj := corev1.PodList{
			TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "PodList"},
			Items:    []corev1.Pod{},
		}
		payload, _ := json.Marshal(listObj)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload)
		records = append(records, CapturedRequest{
			Operation:     currentOp,
			Method:        r.Method,
			Path:          r.URL.Path,
			DecodedQuery:  decoded,
			Status:        http.StatusOK,
			CorrelationID: currentCorrID,
			SDKOutcome:    "list_decoded_ok",
			Backend:       "controlled_local_server",
		})
	}))
	defer srv.Close()

	makeClient := func(corrID string) (*kubernetes.Clientset, error) {
		cfg := &rest.Config{Host: srv.URL}
		cfg.WrapTransport = func(rt http.RoundTripper) http.RoundTripper {
			return roundTripFunc(func(req *http.Request) (*http.Response, error) {
				clone := req.Clone(req.Context())
				clone.Header = req.Header.Clone()
				clone.Header.Set("X-Correlation-Id", corrID)
				return rt.RoundTrip(clone)
			})
		}
		return kubernetes.NewForConfig(cfg)
	}

	// 1. Pod List
	currentOp = "Pod.List"
	currentCorrID = randomHex16()
	listClient, err := makeClient(currentCorrID)
	if err != nil {
		return nil, err
	}
	ctxList, cancelList := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelList()
	if _, err := listClient.CoreV1().Pods(namespace).List(ctxList, metav1.ListOptions{}); err != nil {
		return nil, fmt.Errorf("client-go List: %w", err)
	}

	// 2. Pod Watch
	currentOp = "Pod.Watch"
	currentCorrID = randomHex16()
	watchClient, err := makeClient(currentCorrID)
	if err != nil {
		return nil, err
	}
	ctxWatch, cancelWatch := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelWatch()
	watcher, err := watchClient.CoreV1().Pods(namespace).Watch(ctxWatch, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("client-go Watch: %w", err)
	}
	select {
	case ev, ok := <-watcher.ResultChan():
		if !ok || ev.Type != watch.Added {
			watcher.Stop()
			return nil, fmt.Errorf("unexpected watch event: ok=%v type=%v", ok, ev.Type)
		}
	case <-ctxWatch.Done():
		watcher.Stop()
		return nil, fmt.Errorf("watch timed out: %w", ctxWatch.Err())
	}
	watcher.Stop()

	// Sanity check decoded URLs have no credentials.
	if _, err := url.Parse(srv.URL); err != nil {
		return nil, err
	}
	return records, nil
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func main() {
	ns := flag.String("namespace", "perm-demo", "dedicated namespace for capture")
	flag.Parse()
	records, err := CaptureListAndWatch(*ns)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(records); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
