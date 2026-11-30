// Code generated from mapping, provenance, and discovered typed chains. DO NOT EDIT.
package main

import (
	"context"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

type generatedCase func(ctx context.Context, config *rest.Config) (sdkMethod string, constructionErr error, responseVerified bool, err error)

var generatedCases = map[string]generatedCase{
	"componentstatuses-get": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ComponentStatusInterface.Get", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ComponentStatuses()
		res, err := c2.Get(ctx, "fixture-item", metav1.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ComponentStatusInterface.Get", nil, err == nil && res != nil && res.Name == "fixture-item", err
	},
	"componentstatuses-list": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ComponentStatusInterface.List", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ComponentStatuses()
		res, err := c2.List(ctx, metav1.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ComponentStatusInterface.List", nil, err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"configmaps-get": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ConfigMapInterface.Get", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ConfigMaps("demo")
		res, err := c2.Get(ctx, "fixture-item", metav1.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ConfigMapInterface.Get", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"configmaps-list": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ConfigMapInterface.List", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ConfigMaps("demo")
		res, err := c2.List(ctx, metav1.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ConfigMapInterface.List", nil, err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"endpoints-get": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.EndpointsInterface.Get", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Endpoints("demo")
		res, err := c2.Get(ctx, "fixture-item", metav1.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.EndpointsInterface.Get", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"endpoints-list": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.EndpointsInterface.List", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Endpoints("demo")
		res, err := c2.List(ctx, metav1.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.EndpointsInterface.List", nil, err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"events-get": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.EventInterface.Get", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Events("demo")
		res, err := c2.Get(ctx, "fixture-item", metav1.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.EventInterface.Get", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"events-list": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.EventInterface.List", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Events("demo")
		res, err := c2.List(ctx, metav1.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.EventInterface.List", nil, err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"limitranges-get": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.LimitRangeInterface.Get", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.LimitRanges("demo")
		res, err := c2.Get(ctx, "fixture-item", metav1.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.LimitRangeInterface.Get", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"limitranges-list": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.LimitRangeInterface.List", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.LimitRanges("demo")
		res, err := c2.List(ctx, metav1.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.LimitRangeInterface.List", nil, err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"namespaces-get": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.NamespaceInterface.Get", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Namespaces()
		res, err := c2.Get(ctx, "fixture-item", metav1.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.NamespaceInterface.Get", nil, err == nil && res != nil && res.Name == "fixture-item", err
	},
	"namespaces-list": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.NamespaceInterface.List", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Namespaces()
		res, err := c2.List(ctx, metav1.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.NamespaceInterface.List", nil, err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"nodes-get": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.NodeInterface.Get", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Nodes()
		res, err := c2.Get(ctx, "fixture-item", metav1.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.NodeInterface.Get", nil, err == nil && res != nil && res.Name == "fixture-item", err
	},
	"nodes-list": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.NodeInterface.List", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Nodes()
		res, err := c2.List(ctx, metav1.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.NodeInterface.List", nil, err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"persistentvolumeclaims-get": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeClaimInterface.Get", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.PersistentVolumeClaims("demo")
		res, err := c2.Get(ctx, "fixture-item", metav1.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeClaimInterface.Get", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"persistentvolumeclaims-list": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeClaimInterface.List", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.PersistentVolumeClaims("demo")
		res, err := c2.List(ctx, metav1.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeClaimInterface.List", nil, err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"persistentvolumes-get": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeInterface.Get", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.PersistentVolumes()
		res, err := c2.Get(ctx, "fixture-item", metav1.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeInterface.Get", nil, err == nil && res != nil && res.Name == "fixture-item", err
	},
	"persistentvolumes-list": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeInterface.List", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.PersistentVolumes()
		res, err := c2.List(ctx, metav1.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeInterface.List", nil, err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"pods-get": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.Get", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Pods("demo")
		res, err := c2.Get(ctx, "fixture-item", metav1.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.Get", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"pods-list": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.List", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Pods("demo")
		res, err := c2.List(ctx, metav1.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.List", nil, err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"podtemplates-get": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PodTemplateInterface.Get", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.PodTemplates("demo")
		res, err := c2.Get(ctx, "fixture-item", metav1.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PodTemplateInterface.Get", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"podtemplates-list": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PodTemplateInterface.List", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.PodTemplates("demo")
		res, err := c2.List(ctx, metav1.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PodTemplateInterface.List", nil, err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"replicationcontrollers-get": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ReplicationControllerInterface.Get", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ReplicationControllers("demo")
		res, err := c2.Get(ctx, "fixture-item", metav1.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ReplicationControllerInterface.Get", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"replicationcontrollers-list": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ReplicationControllerInterface.List", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ReplicationControllers("demo")
		res, err := c2.List(ctx, metav1.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ReplicationControllerInterface.List", nil, err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"resourcequotas-get": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ResourceQuotaInterface.Get", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ResourceQuotas("demo")
		res, err := c2.Get(ctx, "fixture-item", metav1.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ResourceQuotaInterface.Get", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"resourcequotas-list": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ResourceQuotaInterface.List", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ResourceQuotas("demo")
		res, err := c2.List(ctx, metav1.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ResourceQuotaInterface.List", nil, err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"secrets-get": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.SecretInterface.Get", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Secrets("demo")
		res, err := c2.Get(ctx, "fixture-item", metav1.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.SecretInterface.Get", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"secrets-list": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.SecretInterface.List", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Secrets("demo")
		res, err := c2.List(ctx, metav1.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.SecretInterface.List", nil, err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"serviceaccounts-get": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceAccountInterface.Get", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ServiceAccounts("demo")
		res, err := c2.Get(ctx, "fixture-item", metav1.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceAccountInterface.Get", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"serviceaccounts-list": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceAccountInterface.List", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ServiceAccounts("demo")
		res, err := c2.List(ctx, metav1.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceAccountInterface.List", nil, err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"services-get": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceInterface.Get", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Services("demo")
		res, err := c2.Get(ctx, "fixture-item", metav1.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceInterface.Get", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"services-list": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceInterface.List", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Services("demo")
		res, err := c2.List(ctx, metav1.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceInterface.List", nil, err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
}
