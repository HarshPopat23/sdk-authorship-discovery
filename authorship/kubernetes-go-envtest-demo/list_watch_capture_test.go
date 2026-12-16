package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

type capturedSDKCall struct {
	Name         string
	Method       string
	Path         string
	WatchValues  []string
	HTTPStatus   int
	SDKDecodeOK  bool
	WatchEventOK bool
	SDKError     string
}

func TestClientGoPodListWatchRequests(t *testing.T) {
	const ns = "capture-ns"
	pod := corev1.Pod{
		TypeMeta:   metav1.TypeMeta{APIVersion: "v1", Kind: "Pod"},
		ObjectMeta: metav1.ObjectMeta{Name: "p1", Namespace: ns},
	}
	podList := corev1.PodList{
		TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "PodList"},
		Items:    []corev1.Pod{pod},
	}
	rawPod, err := json.Marshal(pod)
	if err != nil {
		t.Fatal(err)
	}
	watchEvent := metav1.WatchEvent{
		Type:   "ADDED",
		Object: runtime.RawExtension{Raw: rawPod},
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("watch") == "true" {
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(watchEvent)
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			return
		}
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(podList)
	}))
	defer srv.Close()

	runCase := func(name string, fn func(context.Context, *kubernetes.Clientset) (bool, bool, error)) capturedSDKCall {
		var mu sync.Mutex
		var method, path string
		var watchVals []string
		var status int

		cfg := &rest.Config{
			Host: srv.URL,
			WrapTransport: func(base http.RoundTripper) http.RoundTripper {
				return roundTripFunc(func(req *http.Request) (*http.Response, error) {
					resp, err := base.RoundTrip(req)
					q, _ := url.ParseQuery(req.URL.RawQuery)
					mu.Lock()
					method = req.Method
					path = req.URL.EscapedPath()
					if vs, ok := q["watch"]; ok {
						watchVals = append([]string(nil), vs...)
					}
					if resp != nil {
						status = resp.StatusCode
					}
					mu.Unlock()
					return resp, err
				})
			},
		}
		cs, err := kubernetes.NewForConfig(cfg)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		decodeOK, eventOK, callErr := fn(ctx, cs)
		errStr := ""
		if callErr != nil {
			errStr = callErr.Error()
		}
		return capturedSDKCall{
			Name:         name,
			Method:       method,
			Path:         path,
			WatchValues:  watchVals,
			HTTPStatus:   status,
			SDKDecodeOK:  decodeOK,
			WatchEventOK: eventOK,
			SDKError:     errStr,
		}
	}

	listFn := func(opts metav1.ListOptions) func(context.Context, *kubernetes.Clientset) (bool, bool, error) {
		return func(ctx context.Context, cs *kubernetes.Clientset) (bool, bool, error) {
			pl, err := cs.CoreV1().Pods(ns).List(ctx, opts)
			return err == nil && pl != nil && len(pl.Items) == 1, false, err
		}
	}
	watchFn := func(opts metav1.ListOptions) func(context.Context, *kubernetes.Clientset) (bool, bool, error) {
		return func(ctx context.Context, cs *kubernetes.Clientset) (bool, bool, error) {
			w, err := cs.CoreV1().Pods(ns).Watch(ctx, opts)
			if err != nil {
				return false, false, err
			}
			defer w.Stop()
			select {
			case ev, ok := <-w.ResultChan():
				return false, ok && ev.Type == "ADDED", nil
			case <-ctx.Done():
				return false, false, ctx.Err()
			}
		}
	}

	results := []capturedSDKCall{
		runCase("list_empty", listFn(metav1.ListOptions{})),
		runCase("list_watch_false", listFn(metav1.ListOptions{Watch: false})),
		runCase("list_watch_true", listFn(metav1.ListOptions{Watch: true})),
		runCase("watch_empty", watchFn(metav1.ListOptions{})),
		runCase("watch_watch_false", watchFn(metav1.ListOptions{Watch: false})),
		runCase("watch_watch_true", watchFn(metav1.ListOptions{Watch: true})),
	}

	expectedPath := "/api/v1/namespaces/" + ns + "/pods"
	for i, r := range results {
		if r.Method != "GET" || r.Path != expectedPath || r.HTTPStatus != 200 {
			t.Fatalf("case %s unexpected HTTP: %+v", r.Name, r)
		}
		if i < 2 {
			if len(r.WatchValues) != 0 || !r.SDKDecodeOK {
				t.Fatalf("case %s expected absent watch & List decode OK: %+v", r.Name, r)
			}
		} else if i == 2 {
			// List with Watch:true sends watch=true on the wire while List fails to decode WatchEvent as PodList items
			if len(r.WatchValues) != 1 || r.WatchValues[0] != "true" || r.SDKDecodeOK {
				t.Fatalf("case %s expected watch=true & List decode failure: %+v", r.Name, r)
			}
		} else {
			// Watch with absent, explicit false, or true always sends watch=true
			if len(r.WatchValues) != 1 || r.WatchValues[0] != "true" || !r.WatchEventOK {
				t.Fatalf("case %s expected watch=true & WatchEvent OK: %+v", r.Name, r)
			}
		}
	}
}
