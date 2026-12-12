// Explicitly handwritten experimental controls. These are not SDK discovery rules.
package main

import (
	"context"
	"errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/util/retry"
)

// Kept outside generatedCases so handwritten controls cannot inflate generated coverage.
func handwrittenControl(name string) (func(context.Context, *rest.Config) (string, error, bool, error), bool) {
	switch name {
	case "handwritten-configmap-get-update":
		return getUpdate, true
	case "handwritten-configmap-get-update-retry":
		return retryGetUpdate, true
	default:
		return nil, false
	}
}

func getUpdate(ctx context.Context, cfg *rest.Config) (string, error, bool, error) {
	cs, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return "handwritten.ConfigMap.GetThenUpdate", err, false, nil
	}
	cm, err := cs.CoreV1().ConfigMaps("demo").Get(ctx, "fixture-item", metav1.GetOptions{})
	if err != nil {
		return "handwritten.ConfigMap.GetThenUpdate", nil, false, err
	}
	updated, err := cs.CoreV1().ConfigMaps("demo").Update(ctx, cm, metav1.UpdateOptions{})
	if err != nil {
		return "handwritten.ConfigMap.GetThenUpdate", nil, false, err
	}
	return "handwritten.ConfigMap.GetThenUpdate", nil, updated != nil, nil
}

// Handwritten orchestration control; never counted as an automatically generated SDK candidate.
func retryGetUpdate(ctx context.Context, cfg *rest.Config) (string, error, bool, error) {
	cs, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return "handwritten.ConfigMap.RetryGetUpdate", err, false, nil
	}
	updated := false
	err = retry.RetryOnConflict(retry.DefaultRetry, func() error {
		cm, err := cs.CoreV1().ConfigMaps("demo").Get(ctx, "fixture-item", metav1.GetOptions{})
		if err != nil {
			return err
		}
		result, err := cs.CoreV1().ConfigMaps("demo").Update(ctx, cm, metav1.UpdateOptions{})
		updated = err == nil && result != nil
		return err
	})
	// RetryOnConflict may return nil for an interrupted backoff with no prior conflict.
	if err == nil && !updated {
		err = ctx.Err()
		if err == nil {
			err = errors.New("retry control completed without an update")
		}
	}
	return "handwritten.ConfigMap.RetryGetUpdate", nil, updated && err == nil, err
}
