// Static replay fixture; never executed as an application.
package main

import (
	"context"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

func init() {
	panic("static fixture must never be executed")
}

func exercise(clientset *kubernetes.Clientset, ns, name string) {
	ctx := context.Background()

	// Positive cases (must emit Conditions):
	_, _ = clientset.CoreV1().Pods("demo").List(ctx, metav1.ListOptions{})
	_, _ = clientset.CoreV1().ConfigMaps("demo").Get(ctx, "settings", metav1.GetOptions{})
	_, _ = clientset.CoreV1().Endpoints("demo").List(ctx, metav1.ListOptions{})
	_, _ = clientset.CoreV1().Endpoints("demo").Get(ctx, "kubernetes", metav1.GetOptions{})
	_, _ = clientset.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	_, _ = clientset.CoreV1().Nodes().Get(ctx, "node-1", metav1.GetOptions{})
	_, _ = clientset.CoreV1().Namespaces().List(ctx, metav1.ListOptions{})
	_, _ = clientset.CoreV1().Namespaces().Get(ctx, "default", metav1.GetOptions{})

	// Negative cases (must emit zero Conditions):
	_, _ = clientset.CoreV1().Pods("").List(ctx, metav1.ListOptions{})
	_, _ = clientset.CoreV1().Pods(ns).List(ctx, metav1.ListOptions{})
	_, _ = clientset.CoreV1().ConfigMaps("demo").Get(ctx, name, metav1.GetOptions{})
	_, _ = clientset.CoreV1().Pods("demo").List(ctx, metav1.ListOptions{Limit: 10})
}

func main() {}
