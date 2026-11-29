// Code generated from mapping and provenance records. DO NOT EDIT.
package main

import (
	"context"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

type generatedCase func(ctx context.Context, clientset *kubernetes.Clientset) (sdkMethod string, responseVerified bool, err error)

var generatedCases = map[string]generatedCase{
	"componentstatuses-get": func(ctx context.Context, clientset *kubernetes.Clientset) (string, bool, error) {
		res, err := clientset.CoreV1().ComponentStatuses().Get(ctx, "fixture-item", metav1.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ComponentStatusInterface.Get", err == nil && res != nil && res.Name == "fixture-item", err
	},
	"componentstatuses-list": func(ctx context.Context, clientset *kubernetes.Clientset) (string, bool, error) {
		res, err := clientset.CoreV1().ComponentStatuses().List(ctx, metav1.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ComponentStatusInterface.List", err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"configmaps-get": func(ctx context.Context, clientset *kubernetes.Clientset) (string, bool, error) {
		res, err := clientset.CoreV1().ConfigMaps("demo").Get(ctx, "fixture-item", metav1.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ConfigMapInterface.Get", err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"configmaps-list": func(ctx context.Context, clientset *kubernetes.Clientset) (string, bool, error) {
		res, err := clientset.CoreV1().ConfigMaps("demo").List(ctx, metav1.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ConfigMapInterface.List", err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"endpoints-get": func(ctx context.Context, clientset *kubernetes.Clientset) (string, bool, error) {
		res, err := clientset.CoreV1().Endpoints("demo").Get(ctx, "fixture-item", metav1.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.EndpointsInterface.Get", err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"endpoints-list": func(ctx context.Context, clientset *kubernetes.Clientset) (string, bool, error) {
		res, err := clientset.CoreV1().Endpoints("demo").List(ctx, metav1.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.EndpointsInterface.List", err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"events-get": func(ctx context.Context, clientset *kubernetes.Clientset) (string, bool, error) {
		res, err := clientset.CoreV1().Events("demo").Get(ctx, "fixture-item", metav1.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.EventInterface.Get", err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"events-list": func(ctx context.Context, clientset *kubernetes.Clientset) (string, bool, error) {
		res, err := clientset.CoreV1().Events("demo").List(ctx, metav1.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.EventInterface.List", err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"limitranges-get": func(ctx context.Context, clientset *kubernetes.Clientset) (string, bool, error) {
		res, err := clientset.CoreV1().LimitRanges("demo").Get(ctx, "fixture-item", metav1.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.LimitRangeInterface.Get", err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"limitranges-list": func(ctx context.Context, clientset *kubernetes.Clientset) (string, bool, error) {
		res, err := clientset.CoreV1().LimitRanges("demo").List(ctx, metav1.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.LimitRangeInterface.List", err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"namespaces-get": func(ctx context.Context, clientset *kubernetes.Clientset) (string, bool, error) {
		res, err := clientset.CoreV1().Namespaces().Get(ctx, "fixture-item", metav1.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.NamespaceInterface.Get", err == nil && res != nil && res.Name == "fixture-item", err
	},
	"namespaces-list": func(ctx context.Context, clientset *kubernetes.Clientset) (string, bool, error) {
		res, err := clientset.CoreV1().Namespaces().List(ctx, metav1.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.NamespaceInterface.List", err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"nodes-get": func(ctx context.Context, clientset *kubernetes.Clientset) (string, bool, error) {
		res, err := clientset.CoreV1().Nodes().Get(ctx, "fixture-item", metav1.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.NodeInterface.Get", err == nil && res != nil && res.Name == "fixture-item", err
	},
	"nodes-list": func(ctx context.Context, clientset *kubernetes.Clientset) (string, bool, error) {
		res, err := clientset.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.NodeInterface.List", err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"persistentvolumeclaims-get": func(ctx context.Context, clientset *kubernetes.Clientset) (string, bool, error) {
		res, err := clientset.CoreV1().PersistentVolumeClaims("demo").Get(ctx, "fixture-item", metav1.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeClaimInterface.Get", err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"persistentvolumeclaims-list": func(ctx context.Context, clientset *kubernetes.Clientset) (string, bool, error) {
		res, err := clientset.CoreV1().PersistentVolumeClaims("demo").List(ctx, metav1.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeClaimInterface.List", err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"persistentvolumes-get": func(ctx context.Context, clientset *kubernetes.Clientset) (string, bool, error) {
		res, err := clientset.CoreV1().PersistentVolumes().Get(ctx, "fixture-item", metav1.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeInterface.Get", err == nil && res != nil && res.Name == "fixture-item", err
	},
	"persistentvolumes-list": func(ctx context.Context, clientset *kubernetes.Clientset) (string, bool, error) {
		res, err := clientset.CoreV1().PersistentVolumes().List(ctx, metav1.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeInterface.List", err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"pods-get": func(ctx context.Context, clientset *kubernetes.Clientset) (string, bool, error) {
		res, err := clientset.CoreV1().Pods("demo").Get(ctx, "fixture-item", metav1.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.Get", err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"pods-list": func(ctx context.Context, clientset *kubernetes.Clientset) (string, bool, error) {
		res, err := clientset.CoreV1().Pods("demo").List(ctx, metav1.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.List", err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"podtemplates-get": func(ctx context.Context, clientset *kubernetes.Clientset) (string, bool, error) {
		res, err := clientset.CoreV1().PodTemplates("demo").Get(ctx, "fixture-item", metav1.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PodTemplateInterface.Get", err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"podtemplates-list": func(ctx context.Context, clientset *kubernetes.Clientset) (string, bool, error) {
		res, err := clientset.CoreV1().PodTemplates("demo").List(ctx, metav1.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PodTemplateInterface.List", err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"replicationcontrollers-get": func(ctx context.Context, clientset *kubernetes.Clientset) (string, bool, error) {
		res, err := clientset.CoreV1().ReplicationControllers("demo").Get(ctx, "fixture-item", metav1.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ReplicationControllerInterface.Get", err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"replicationcontrollers-list": func(ctx context.Context, clientset *kubernetes.Clientset) (string, bool, error) {
		res, err := clientset.CoreV1().ReplicationControllers("demo").List(ctx, metav1.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ReplicationControllerInterface.List", err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"resourcequotas-get": func(ctx context.Context, clientset *kubernetes.Clientset) (string, bool, error) {
		res, err := clientset.CoreV1().ResourceQuotas("demo").Get(ctx, "fixture-item", metav1.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ResourceQuotaInterface.Get", err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"resourcequotas-list": func(ctx context.Context, clientset *kubernetes.Clientset) (string, bool, error) {
		res, err := clientset.CoreV1().ResourceQuotas("demo").List(ctx, metav1.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ResourceQuotaInterface.List", err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"secrets-get": func(ctx context.Context, clientset *kubernetes.Clientset) (string, bool, error) {
		res, err := clientset.CoreV1().Secrets("demo").Get(ctx, "fixture-item", metav1.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.SecretInterface.Get", err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"secrets-list": func(ctx context.Context, clientset *kubernetes.Clientset) (string, bool, error) {
		res, err := clientset.CoreV1().Secrets("demo").List(ctx, metav1.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.SecretInterface.List", err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"serviceaccounts-get": func(ctx context.Context, clientset *kubernetes.Clientset) (string, bool, error) {
		res, err := clientset.CoreV1().ServiceAccounts("demo").Get(ctx, "fixture-item", metav1.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceAccountInterface.Get", err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"serviceaccounts-list": func(ctx context.Context, clientset *kubernetes.Clientset) (string, bool, error) {
		res, err := clientset.CoreV1().ServiceAccounts("demo").List(ctx, metav1.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceAccountInterface.List", err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"services-get": func(ctx context.Context, clientset *kubernetes.Clientset) (string, bool, error) {
		res, err := clientset.CoreV1().Services("demo").Get(ctx, "fixture-item", metav1.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceInterface.Get", err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"services-list": func(ctx context.Context, clientset *kubernetes.Clientset) (string, bool, error) {
		res, err := clientset.CoreV1().Services("demo").List(ctx, metav1.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceInterface.List", err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
}
