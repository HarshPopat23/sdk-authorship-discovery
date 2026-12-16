package listwatchfixture

import (
	"context"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

func init() { panic("this list/watch workload must never execute") }

func InspectListWatch(ctx context.Context, clientset *kubernetes.Clientset) {
	_, _ = clientset.CoreV1().Pods("team-a").List(ctx, metav1.ListOptions{})
	_, _ = clientset.CoreV1().Pods("team-a").Watch(ctx, metav1.ListOptions{})
	_, _ = clientset.CoreV1().Pods("team-a").Watch(ctx, metav1.ListOptions{Watch: false})
}
