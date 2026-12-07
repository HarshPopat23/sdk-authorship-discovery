// Code generated from mapping, provenance, and discovered typed chains. DO NOT EDIT.
package main

import (
	"context"
	v17 "k8s.io/api/authentication/v1"
	v16 "k8s.io/api/autoscaling/v1"
	v14 "k8s.io/api/core/v1"
	v15 "k8s.io/api/policy/v1"
	"k8s.io/api/policy/v1beta1"
	v13 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/applyconfigurations/core/v1"
	v12 "k8s.io/client-go/applyconfigurations/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

func rcStrPtr(s string) *string { return &s }

type generatedCase func(ctx context.Context, config *rest.Config) (sdkMethod string, constructionErr error, responseVerified bool, err error)

var generatedCases = map[string]generatedCase{
	"componentstatuses-apply": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ComponentStatusInterface.Apply", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ComponentStatuses()
		res, err := c2.Apply(ctx, &v1.ComponentStatusApplyConfiguration{ObjectMetaApplyConfiguration: &v12.ObjectMetaApplyConfiguration{Name: rcStrPtr("fixture-item")}}, v13.ApplyOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ComponentStatusInterface.Apply", nil, err == nil && res != nil && res.Name == "fixture-item", err
	},
	"componentstatuses-create": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ComponentStatusInterface.Create", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ComponentStatuses()
		res, err := c2.Create(ctx, &v14.ComponentStatus{ObjectMeta: v13.ObjectMeta{Name: "fixture-item"}}, v13.CreateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ComponentStatusInterface.Create", nil, err == nil && res != nil && res.Name == "fixture-item", err
	},
	"componentstatuses-delete": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ComponentStatusInterface.Delete", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ComponentStatuses()
		err = c2.Delete(ctx, "fixture-item", v13.DeleteOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ComponentStatusInterface.Delete", nil, err == nil, err
	},
	"componentstatuses-deletecollection": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ComponentStatusInterface.DeleteCollection", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ComponentStatuses()
		err = c2.DeleteCollection(ctx, v13.DeleteOptions{}, v13.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ComponentStatusInterface.DeleteCollection", nil, err == nil, err
	},
	"componentstatuses-get": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ComponentStatusInterface.Get", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ComponentStatuses()
		res, err := c2.Get(ctx, "fixture-item", v13.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ComponentStatusInterface.Get", nil, err == nil && res != nil && res.Name == "fixture-item", err
	},
	"componentstatuses-list": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ComponentStatusInterface.List", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ComponentStatuses()
		res, err := c2.List(ctx, v13.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ComponentStatusInterface.List", nil, err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"componentstatuses-patch": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ComponentStatusInterface.Patch", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ComponentStatuses()
		res, err := c2.Patch(ctx, "fixture-item", types.PatchType("application/merge-patch+json"), []byte("{}"), v13.PatchOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ComponentStatusInterface.Patch", nil, err == nil && res != nil && res.Name == "fixture-item", err
	},
	"componentstatuses-update": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ComponentStatusInterface.Update", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ComponentStatuses()
		res, err := c2.Update(ctx, &v14.ComponentStatus{ObjectMeta: v13.ObjectMeta{Name: "fixture-item"}}, v13.UpdateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ComponentStatusInterface.Update", nil, err == nil && res != nil && res.Name == "fixture-item", err
	},
	"configmaps-apply": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ConfigMapInterface.Apply", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ConfigMaps("demo")
		res, err := c2.Apply(ctx, &v1.ConfigMapApplyConfiguration{ObjectMetaApplyConfiguration: &v12.ObjectMetaApplyConfiguration{Name: rcStrPtr("fixture-item"), Namespace: rcStrPtr("demo")}}, v13.ApplyOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ConfigMapInterface.Apply", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"configmaps-create": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ConfigMapInterface.Create", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ConfigMaps("demo")
		res, err := c2.Create(ctx, &v14.ConfigMap{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}}, v13.CreateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ConfigMapInterface.Create", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"configmaps-delete": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ConfigMapInterface.Delete", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ConfigMaps("demo")
		err = c2.Delete(ctx, "fixture-item", v13.DeleteOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ConfigMapInterface.Delete", nil, err == nil, err
	},
	"configmaps-deletecollection": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ConfigMapInterface.DeleteCollection", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ConfigMaps("demo")
		err = c2.DeleteCollection(ctx, v13.DeleteOptions{}, v13.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ConfigMapInterface.DeleteCollection", nil, err == nil, err
	},
	"configmaps-get": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ConfigMapInterface.Get", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ConfigMaps("demo")
		res, err := c2.Get(ctx, "fixture-item", v13.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ConfigMapInterface.Get", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"configmaps-list": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ConfigMapInterface.List", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ConfigMaps("demo")
		res, err := c2.List(ctx, v13.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ConfigMapInterface.List", nil, err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"configmaps-patch": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ConfigMapInterface.Patch", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ConfigMaps("demo")
		res, err := c2.Patch(ctx, "fixture-item", types.PatchType("application/merge-patch+json"), []byte("{}"), v13.PatchOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ConfigMapInterface.Patch", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"configmaps-update": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ConfigMapInterface.Update", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ConfigMaps("demo")
		res, err := c2.Update(ctx, &v14.ConfigMap{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}}, v13.UpdateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ConfigMapInterface.Update", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"endpoints-apply": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.EndpointsInterface.Apply", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Endpoints("demo")
		res, err := c2.Apply(ctx, &v1.EndpointsApplyConfiguration{ObjectMetaApplyConfiguration: &v12.ObjectMetaApplyConfiguration{Name: rcStrPtr("fixture-item"), Namespace: rcStrPtr("demo")}}, v13.ApplyOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.EndpointsInterface.Apply", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"endpoints-create": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.EndpointsInterface.Create", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Endpoints("demo")
		res, err := c2.Create(ctx, &v14.Endpoints{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}}, v13.CreateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.EndpointsInterface.Create", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"endpoints-delete": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.EndpointsInterface.Delete", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Endpoints("demo")
		err = c2.Delete(ctx, "fixture-item", v13.DeleteOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.EndpointsInterface.Delete", nil, err == nil, err
	},
	"endpoints-deletecollection": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.EndpointsInterface.DeleteCollection", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Endpoints("demo")
		err = c2.DeleteCollection(ctx, v13.DeleteOptions{}, v13.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.EndpointsInterface.DeleteCollection", nil, err == nil, err
	},
	"endpoints-get": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.EndpointsInterface.Get", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Endpoints("demo")
		res, err := c2.Get(ctx, "fixture-item", v13.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.EndpointsInterface.Get", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"endpoints-list": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.EndpointsInterface.List", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Endpoints("demo")
		res, err := c2.List(ctx, v13.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.EndpointsInterface.List", nil, err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"endpoints-patch": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.EndpointsInterface.Patch", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Endpoints("demo")
		res, err := c2.Patch(ctx, "fixture-item", types.PatchType("application/merge-patch+json"), []byte("{}"), v13.PatchOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.EndpointsInterface.Patch", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"endpoints-update": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.EndpointsInterface.Update", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Endpoints("demo")
		res, err := c2.Update(ctx, &v14.Endpoints{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}}, v13.UpdateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.EndpointsInterface.Update", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"events-apply": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.EventInterface.Apply", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Events("demo")
		res, err := c2.Apply(ctx, &v1.EventApplyConfiguration{ObjectMetaApplyConfiguration: &v12.ObjectMetaApplyConfiguration{Name: rcStrPtr("fixture-item"), Namespace: rcStrPtr("demo")}}, v13.ApplyOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.EventInterface.Apply", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"events-create": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.EventInterface.Create", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Events("demo")
		res, err := c2.Create(ctx, &v14.Event{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}}, v13.CreateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.EventInterface.Create", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"events-createwitheventnamespace": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.EventInterface.CreateWithEventNamespace", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Events("demo")
		res, err := c2.CreateWithEventNamespace(&v14.Event{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}})
		return "k8s.io/client-go/kubernetes/typed/core/v1.EventInterface.CreateWithEventNamespace", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"events-createwitheventnamespacewithcontext": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.EventInterface.CreateWithEventNamespaceWithContext", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Events("demo")
		res, err := c2.CreateWithEventNamespaceWithContext(ctx, &v14.Event{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}})
		return "k8s.io/client-go/kubernetes/typed/core/v1.EventInterface.CreateWithEventNamespaceWithContext", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"events-delete": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.EventInterface.Delete", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Events("demo")
		err = c2.Delete(ctx, "fixture-item", v13.DeleteOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.EventInterface.Delete", nil, err == nil, err
	},
	"events-deletecollection": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.EventInterface.DeleteCollection", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Events("demo")
		err = c2.DeleteCollection(ctx, v13.DeleteOptions{}, v13.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.EventInterface.DeleteCollection", nil, err == nil, err
	},
	"events-get": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.EventInterface.Get", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Events("demo")
		res, err := c2.Get(ctx, "fixture-item", v13.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.EventInterface.Get", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"events-list": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.EventInterface.List", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Events("demo")
		res, err := c2.List(ctx, v13.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.EventInterface.List", nil, err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"events-patch": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.EventInterface.Patch", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Events("demo")
		res, err := c2.Patch(ctx, "fixture-item", types.PatchType("application/merge-patch+json"), []byte("{}"), v13.PatchOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.EventInterface.Patch", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"events-patchwitheventnamespace": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.EventInterface.PatchWithEventNamespace", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Events("demo")
		res, err := c2.PatchWithEventNamespace(&v14.Event{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}}, []byte("{}"))
		return "k8s.io/client-go/kubernetes/typed/core/v1.EventInterface.PatchWithEventNamespace", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"events-patchwitheventnamespacewithcontext": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.EventInterface.PatchWithEventNamespaceWithContext", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Events("demo")
		res, err := c2.PatchWithEventNamespaceWithContext(ctx, &v14.Event{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}}, []byte("{}"))
		return "k8s.io/client-go/kubernetes/typed/core/v1.EventInterface.PatchWithEventNamespaceWithContext", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"events-update": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.EventInterface.Update", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Events("demo")
		res, err := c2.Update(ctx, &v14.Event{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}}, v13.UpdateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.EventInterface.Update", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"events-updatewitheventnamespace": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.EventInterface.UpdateWithEventNamespace", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Events("demo")
		res, err := c2.UpdateWithEventNamespace(&v14.Event{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}})
		return "k8s.io/client-go/kubernetes/typed/core/v1.EventInterface.UpdateWithEventNamespace", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"events-updatewitheventnamespacewithcontext": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.EventInterface.UpdateWithEventNamespaceWithContext", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Events("demo")
		res, err := c2.UpdateWithEventNamespaceWithContext(ctx, &v14.Event{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}})
		return "k8s.io/client-go/kubernetes/typed/core/v1.EventInterface.UpdateWithEventNamespaceWithContext", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"limitranges-apply": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.LimitRangeInterface.Apply", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.LimitRanges("demo")
		res, err := c2.Apply(ctx, &v1.LimitRangeApplyConfiguration{ObjectMetaApplyConfiguration: &v12.ObjectMetaApplyConfiguration{Name: rcStrPtr("fixture-item"), Namespace: rcStrPtr("demo")}}, v13.ApplyOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.LimitRangeInterface.Apply", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"limitranges-create": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.LimitRangeInterface.Create", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.LimitRanges("demo")
		res, err := c2.Create(ctx, &v14.LimitRange{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}}, v13.CreateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.LimitRangeInterface.Create", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"limitranges-delete": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.LimitRangeInterface.Delete", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.LimitRanges("demo")
		err = c2.Delete(ctx, "fixture-item", v13.DeleteOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.LimitRangeInterface.Delete", nil, err == nil, err
	},
	"limitranges-deletecollection": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.LimitRangeInterface.DeleteCollection", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.LimitRanges("demo")
		err = c2.DeleteCollection(ctx, v13.DeleteOptions{}, v13.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.LimitRangeInterface.DeleteCollection", nil, err == nil, err
	},
	"limitranges-get": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.LimitRangeInterface.Get", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.LimitRanges("demo")
		res, err := c2.Get(ctx, "fixture-item", v13.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.LimitRangeInterface.Get", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"limitranges-list": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.LimitRangeInterface.List", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.LimitRanges("demo")
		res, err := c2.List(ctx, v13.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.LimitRangeInterface.List", nil, err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"limitranges-patch": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.LimitRangeInterface.Patch", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.LimitRanges("demo")
		res, err := c2.Patch(ctx, "fixture-item", types.PatchType("application/merge-patch+json"), []byte("{}"), v13.PatchOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.LimitRangeInterface.Patch", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"limitranges-update": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.LimitRangeInterface.Update", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.LimitRanges("demo")
		res, err := c2.Update(ctx, &v14.LimitRange{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}}, v13.UpdateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.LimitRangeInterface.Update", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"namespaces-apply": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.NamespaceInterface.Apply", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Namespaces()
		res, err := c2.Apply(ctx, &v1.NamespaceApplyConfiguration{ObjectMetaApplyConfiguration: &v12.ObjectMetaApplyConfiguration{Name: rcStrPtr("fixture-item")}}, v13.ApplyOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.NamespaceInterface.Apply", nil, err == nil && res != nil && res.Name == "fixture-item", err
	},
	"namespaces-applystatus": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.NamespaceInterface.ApplyStatus", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Namespaces()
		res, err := c2.ApplyStatus(ctx, &v1.NamespaceApplyConfiguration{ObjectMetaApplyConfiguration: &v12.ObjectMetaApplyConfiguration{Name: rcStrPtr("fixture-item")}}, v13.ApplyOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.NamespaceInterface.ApplyStatus", nil, err == nil && res != nil && res.Name == "fixture-item", err
	},
	"namespaces-create": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.NamespaceInterface.Create", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Namespaces()
		res, err := c2.Create(ctx, &v14.Namespace{ObjectMeta: v13.ObjectMeta{Name: "fixture-item"}}, v13.CreateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.NamespaceInterface.Create", nil, err == nil && res != nil && res.Name == "fixture-item", err
	},
	"namespaces-delete": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.NamespaceInterface.Delete", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Namespaces()
		err = c2.Delete(ctx, "fixture-item", v13.DeleteOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.NamespaceInterface.Delete", nil, err == nil, err
	},
	"namespaces-finalize": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.NamespaceInterface.Finalize", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Namespaces()
		res, err := c2.Finalize(ctx, &v14.Namespace{ObjectMeta: v13.ObjectMeta{Name: "fixture-item"}}, v13.UpdateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.NamespaceInterface.Finalize", nil, err == nil && res != nil && res.Name == "fixture-item", err
	},
	"namespaces-get": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.NamespaceInterface.Get", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Namespaces()
		res, err := c2.Get(ctx, "fixture-item", v13.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.NamespaceInterface.Get", nil, err == nil && res != nil && res.Name == "fixture-item", err
	},
	"namespaces-list": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.NamespaceInterface.List", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Namespaces()
		res, err := c2.List(ctx, v13.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.NamespaceInterface.List", nil, err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"namespaces-patch": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.NamespaceInterface.Patch", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Namespaces()
		res, err := c2.Patch(ctx, "fixture-item", types.PatchType("application/merge-patch+json"), []byte("{}"), v13.PatchOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.NamespaceInterface.Patch", nil, err == nil && res != nil && res.Name == "fixture-item", err
	},
	"namespaces-update": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.NamespaceInterface.Update", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Namespaces()
		res, err := c2.Update(ctx, &v14.Namespace{ObjectMeta: v13.ObjectMeta{Name: "fixture-item"}}, v13.UpdateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.NamespaceInterface.Update", nil, err == nil && res != nil && res.Name == "fixture-item", err
	},
	"namespaces-updatestatus": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.NamespaceInterface.UpdateStatus", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Namespaces()
		res, err := c2.UpdateStatus(ctx, &v14.Namespace{ObjectMeta: v13.ObjectMeta{Name: "fixture-item"}}, v13.UpdateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.NamespaceInterface.UpdateStatus", nil, err == nil && res != nil && res.Name == "fixture-item", err
	},
	"nodes-apply": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.NodeInterface.Apply", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Nodes()
		res, err := c2.Apply(ctx, &v1.NodeApplyConfiguration{ObjectMetaApplyConfiguration: &v12.ObjectMetaApplyConfiguration{Name: rcStrPtr("fixture-item")}}, v13.ApplyOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.NodeInterface.Apply", nil, err == nil && res != nil && res.Name == "fixture-item", err
	},
	"nodes-applystatus": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.NodeInterface.ApplyStatus", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Nodes()
		res, err := c2.ApplyStatus(ctx, &v1.NodeApplyConfiguration{ObjectMetaApplyConfiguration: &v12.ObjectMetaApplyConfiguration{Name: rcStrPtr("fixture-item")}}, v13.ApplyOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.NodeInterface.ApplyStatus", nil, err == nil && res != nil && res.Name == "fixture-item", err
	},
	"nodes-create": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.NodeInterface.Create", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Nodes()
		res, err := c2.Create(ctx, &v14.Node{ObjectMeta: v13.ObjectMeta{Name: "fixture-item"}}, v13.CreateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.NodeInterface.Create", nil, err == nil && res != nil && res.Name == "fixture-item", err
	},
	"nodes-delete": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.NodeInterface.Delete", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Nodes()
		err = c2.Delete(ctx, "fixture-item", v13.DeleteOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.NodeInterface.Delete", nil, err == nil, err
	},
	"nodes-deletecollection": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.NodeInterface.DeleteCollection", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Nodes()
		err = c2.DeleteCollection(ctx, v13.DeleteOptions{}, v13.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.NodeInterface.DeleteCollection", nil, err == nil, err
	},
	"nodes-get": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.NodeInterface.Get", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Nodes()
		res, err := c2.Get(ctx, "fixture-item", v13.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.NodeInterface.Get", nil, err == nil && res != nil && res.Name == "fixture-item", err
	},
	"nodes-list": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.NodeInterface.List", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Nodes()
		res, err := c2.List(ctx, v13.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.NodeInterface.List", nil, err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"nodes-patch": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.NodeInterface.Patch", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Nodes()
		res, err := c2.Patch(ctx, "fixture-item", types.PatchType("application/merge-patch+json"), []byte("{}"), v13.PatchOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.NodeInterface.Patch", nil, err == nil && res != nil && res.Name == "fixture-item", err
	},
	"nodes-patchstatus": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.NodeInterface.PatchStatus", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Nodes()
		res, err := c2.PatchStatus(ctx, "fixture-item", []byte("{}"))
		return "k8s.io/client-go/kubernetes/typed/core/v1.NodeInterface.PatchStatus", nil, err == nil && res != nil && res.Name == "fixture-item", err
	},
	"nodes-update": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.NodeInterface.Update", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Nodes()
		res, err := c2.Update(ctx, &v14.Node{ObjectMeta: v13.ObjectMeta{Name: "fixture-item"}}, v13.UpdateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.NodeInterface.Update", nil, err == nil && res != nil && res.Name == "fixture-item", err
	},
	"nodes-updatestatus": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.NodeInterface.UpdateStatus", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Nodes()
		res, err := c2.UpdateStatus(ctx, &v14.Node{ObjectMeta: v13.ObjectMeta{Name: "fixture-item"}}, v13.UpdateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.NodeInterface.UpdateStatus", nil, err == nil && res != nil && res.Name == "fixture-item", err
	},
	"persistentvolumeclaims-apply": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeClaimInterface.Apply", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.PersistentVolumeClaims("demo")
		res, err := c2.Apply(ctx, &v1.PersistentVolumeClaimApplyConfiguration{ObjectMetaApplyConfiguration: &v12.ObjectMetaApplyConfiguration{Name: rcStrPtr("fixture-item"), Namespace: rcStrPtr("demo")}}, v13.ApplyOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeClaimInterface.Apply", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"persistentvolumeclaims-applystatus": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeClaimInterface.ApplyStatus", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.PersistentVolumeClaims("demo")
		res, err := c2.ApplyStatus(ctx, &v1.PersistentVolumeClaimApplyConfiguration{ObjectMetaApplyConfiguration: &v12.ObjectMetaApplyConfiguration{Name: rcStrPtr("fixture-item"), Namespace: rcStrPtr("demo")}}, v13.ApplyOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeClaimInterface.ApplyStatus", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"persistentvolumeclaims-create": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeClaimInterface.Create", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.PersistentVolumeClaims("demo")
		res, err := c2.Create(ctx, &v14.PersistentVolumeClaim{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}}, v13.CreateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeClaimInterface.Create", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"persistentvolumeclaims-delete": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeClaimInterface.Delete", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.PersistentVolumeClaims("demo")
		err = c2.Delete(ctx, "fixture-item", v13.DeleteOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeClaimInterface.Delete", nil, err == nil, err
	},
	"persistentvolumeclaims-deletecollection": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeClaimInterface.DeleteCollection", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.PersistentVolumeClaims("demo")
		err = c2.DeleteCollection(ctx, v13.DeleteOptions{}, v13.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeClaimInterface.DeleteCollection", nil, err == nil, err
	},
	"persistentvolumeclaims-get": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeClaimInterface.Get", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.PersistentVolumeClaims("demo")
		res, err := c2.Get(ctx, "fixture-item", v13.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeClaimInterface.Get", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"persistentvolumeclaims-list": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeClaimInterface.List", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.PersistentVolumeClaims("demo")
		res, err := c2.List(ctx, v13.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeClaimInterface.List", nil, err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"persistentvolumeclaims-patch": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeClaimInterface.Patch", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.PersistentVolumeClaims("demo")
		res, err := c2.Patch(ctx, "fixture-item", types.PatchType("application/merge-patch+json"), []byte("{}"), v13.PatchOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeClaimInterface.Patch", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"persistentvolumeclaims-update": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeClaimInterface.Update", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.PersistentVolumeClaims("demo")
		res, err := c2.Update(ctx, &v14.PersistentVolumeClaim{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}}, v13.UpdateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeClaimInterface.Update", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"persistentvolumeclaims-updatestatus": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeClaimInterface.UpdateStatus", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.PersistentVolumeClaims("demo")
		res, err := c2.UpdateStatus(ctx, &v14.PersistentVolumeClaim{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}}, v13.UpdateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeClaimInterface.UpdateStatus", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"persistentvolumes-apply": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeInterface.Apply", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.PersistentVolumes()
		res, err := c2.Apply(ctx, &v1.PersistentVolumeApplyConfiguration{ObjectMetaApplyConfiguration: &v12.ObjectMetaApplyConfiguration{Name: rcStrPtr("fixture-item")}}, v13.ApplyOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeInterface.Apply", nil, err == nil && res != nil && res.Name == "fixture-item", err
	},
	"persistentvolumes-applystatus": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeInterface.ApplyStatus", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.PersistentVolumes()
		res, err := c2.ApplyStatus(ctx, &v1.PersistentVolumeApplyConfiguration{ObjectMetaApplyConfiguration: &v12.ObjectMetaApplyConfiguration{Name: rcStrPtr("fixture-item")}}, v13.ApplyOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeInterface.ApplyStatus", nil, err == nil && res != nil && res.Name == "fixture-item", err
	},
	"persistentvolumes-create": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeInterface.Create", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.PersistentVolumes()
		res, err := c2.Create(ctx, &v14.PersistentVolume{ObjectMeta: v13.ObjectMeta{Name: "fixture-item"}}, v13.CreateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeInterface.Create", nil, err == nil && res != nil && res.Name == "fixture-item", err
	},
	"persistentvolumes-delete": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeInterface.Delete", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.PersistentVolumes()
		err = c2.Delete(ctx, "fixture-item", v13.DeleteOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeInterface.Delete", nil, err == nil, err
	},
	"persistentvolumes-deletecollection": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeInterface.DeleteCollection", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.PersistentVolumes()
		err = c2.DeleteCollection(ctx, v13.DeleteOptions{}, v13.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeInterface.DeleteCollection", nil, err == nil, err
	},
	"persistentvolumes-get": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeInterface.Get", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.PersistentVolumes()
		res, err := c2.Get(ctx, "fixture-item", v13.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeInterface.Get", nil, err == nil && res != nil && res.Name == "fixture-item", err
	},
	"persistentvolumes-list": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeInterface.List", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.PersistentVolumes()
		res, err := c2.List(ctx, v13.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeInterface.List", nil, err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"persistentvolumes-patch": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeInterface.Patch", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.PersistentVolumes()
		res, err := c2.Patch(ctx, "fixture-item", types.PatchType("application/merge-patch+json"), []byte("{}"), v13.PatchOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeInterface.Patch", nil, err == nil && res != nil && res.Name == "fixture-item", err
	},
	"persistentvolumes-update": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeInterface.Update", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.PersistentVolumes()
		res, err := c2.Update(ctx, &v14.PersistentVolume{ObjectMeta: v13.ObjectMeta{Name: "fixture-item"}}, v13.UpdateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeInterface.Update", nil, err == nil && res != nil && res.Name == "fixture-item", err
	},
	"persistentvolumes-updatestatus": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeInterface.UpdateStatus", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.PersistentVolumes()
		res, err := c2.UpdateStatus(ctx, &v14.PersistentVolume{ObjectMeta: v13.ObjectMeta{Name: "fixture-item"}}, v13.UpdateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PersistentVolumeInterface.UpdateStatus", nil, err == nil && res != nil && res.Name == "fixture-item", err
	},
	"pods-apply": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.Apply", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Pods("demo")
		res, err := c2.Apply(ctx, &v1.PodApplyConfiguration{ObjectMetaApplyConfiguration: &v12.ObjectMetaApplyConfiguration{Name: rcStrPtr("fixture-item"), Namespace: rcStrPtr("demo")}}, v13.ApplyOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.Apply", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"pods-applystatus": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.ApplyStatus", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Pods("demo")
		res, err := c2.ApplyStatus(ctx, &v1.PodApplyConfiguration{ObjectMetaApplyConfiguration: &v12.ObjectMetaApplyConfiguration{Name: rcStrPtr("fixture-item"), Namespace: rcStrPtr("demo")}}, v13.ApplyOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.ApplyStatus", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"pods-bind": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.Bind", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Pods("demo")
		err = c2.Bind(ctx, &v14.Binding{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}}, v13.CreateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.Bind", nil, err == nil, err
	},
	"pods-create": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.Create", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Pods("demo")
		res, err := c2.Create(ctx, &v14.Pod{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}}, v13.CreateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.Create", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"pods-delete": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.Delete", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Pods("demo")
		err = c2.Delete(ctx, "fixture-item", v13.DeleteOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.Delete", nil, err == nil, err
	},
	"pods-deletecollection": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.DeleteCollection", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Pods("demo")
		err = c2.DeleteCollection(ctx, v13.DeleteOptions{}, v13.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.DeleteCollection", nil, err == nil, err
	},
	"pods-evict": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.Evict", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Pods("demo")
		err = c2.Evict(ctx, &v1beta1.Eviction{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.Evict", nil, err == nil, err
	},
	"pods-evictv1": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.EvictV1", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Pods("demo")
		err = c2.EvictV1(ctx, &v15.Eviction{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.EvictV1", nil, err == nil, err
	},
	"pods-evictv1beta1": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.EvictV1beta1", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Pods("demo")
		err = c2.EvictV1beta1(ctx, &v1beta1.Eviction{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.EvictV1beta1", nil, err == nil, err
	},
	"pods-get": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.Get", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Pods("demo")
		res, err := c2.Get(ctx, "fixture-item", v13.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.Get", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"pods-list": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.List", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Pods("demo")
		res, err := c2.List(ctx, v13.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.List", nil, err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"pods-patch": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.Patch", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Pods("demo")
		res, err := c2.Patch(ctx, "fixture-item", types.PatchType("application/merge-patch+json"), []byte("{}"), v13.PatchOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.Patch", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"pods-update": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.Update", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Pods("demo")
		res, err := c2.Update(ctx, &v14.Pod{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}}, v13.UpdateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.Update", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"pods-updateephemeralcontainers": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.UpdateEphemeralContainers", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Pods("demo")
		res, err := c2.UpdateEphemeralContainers(ctx, "fixture-item", &v14.Pod{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}}, v13.UpdateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.UpdateEphemeralContainers", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"pods-updateresize": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.UpdateResize", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Pods("demo")
		res, err := c2.UpdateResize(ctx, "fixture-item", &v14.Pod{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}}, v13.UpdateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.UpdateResize", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"pods-updatestatus": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.UpdateStatus", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Pods("demo")
		res, err := c2.UpdateStatus(ctx, &v14.Pod{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}}, v13.UpdateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.UpdateStatus", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"podtemplates-apply": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PodTemplateInterface.Apply", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.PodTemplates("demo")
		res, err := c2.Apply(ctx, &v1.PodTemplateApplyConfiguration{ObjectMetaApplyConfiguration: &v12.ObjectMetaApplyConfiguration{Name: rcStrPtr("fixture-item"), Namespace: rcStrPtr("demo")}}, v13.ApplyOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PodTemplateInterface.Apply", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"podtemplates-create": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PodTemplateInterface.Create", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.PodTemplates("demo")
		res, err := c2.Create(ctx, &v14.PodTemplate{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}}, v13.CreateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PodTemplateInterface.Create", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"podtemplates-delete": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PodTemplateInterface.Delete", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.PodTemplates("demo")
		err = c2.Delete(ctx, "fixture-item", v13.DeleteOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PodTemplateInterface.Delete", nil, err == nil, err
	},
	"podtemplates-deletecollection": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PodTemplateInterface.DeleteCollection", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.PodTemplates("demo")
		err = c2.DeleteCollection(ctx, v13.DeleteOptions{}, v13.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PodTemplateInterface.DeleteCollection", nil, err == nil, err
	},
	"podtemplates-get": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PodTemplateInterface.Get", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.PodTemplates("demo")
		res, err := c2.Get(ctx, "fixture-item", v13.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PodTemplateInterface.Get", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"podtemplates-list": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PodTemplateInterface.List", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.PodTemplates("demo")
		res, err := c2.List(ctx, v13.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PodTemplateInterface.List", nil, err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"podtemplates-patch": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PodTemplateInterface.Patch", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.PodTemplates("demo")
		res, err := c2.Patch(ctx, "fixture-item", types.PatchType("application/merge-patch+json"), []byte("{}"), v13.PatchOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PodTemplateInterface.Patch", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"podtemplates-update": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.PodTemplateInterface.Update", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.PodTemplates("demo")
		res, err := c2.Update(ctx, &v14.PodTemplate{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}}, v13.UpdateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.PodTemplateInterface.Update", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"replicationcontrollers-apply": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ReplicationControllerInterface.Apply", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ReplicationControllers("demo")
		res, err := c2.Apply(ctx, &v1.ReplicationControllerApplyConfiguration{ObjectMetaApplyConfiguration: &v12.ObjectMetaApplyConfiguration{Name: rcStrPtr("fixture-item"), Namespace: rcStrPtr("demo")}}, v13.ApplyOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ReplicationControllerInterface.Apply", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"replicationcontrollers-applystatus": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ReplicationControllerInterface.ApplyStatus", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ReplicationControllers("demo")
		res, err := c2.ApplyStatus(ctx, &v1.ReplicationControllerApplyConfiguration{ObjectMetaApplyConfiguration: &v12.ObjectMetaApplyConfiguration{Name: rcStrPtr("fixture-item"), Namespace: rcStrPtr("demo")}}, v13.ApplyOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ReplicationControllerInterface.ApplyStatus", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"replicationcontrollers-create": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ReplicationControllerInterface.Create", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ReplicationControllers("demo")
		res, err := c2.Create(ctx, &v14.ReplicationController{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}}, v13.CreateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ReplicationControllerInterface.Create", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"replicationcontrollers-delete": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ReplicationControllerInterface.Delete", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ReplicationControllers("demo")
		err = c2.Delete(ctx, "fixture-item", v13.DeleteOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ReplicationControllerInterface.Delete", nil, err == nil, err
	},
	"replicationcontrollers-deletecollection": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ReplicationControllerInterface.DeleteCollection", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ReplicationControllers("demo")
		err = c2.DeleteCollection(ctx, v13.DeleteOptions{}, v13.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ReplicationControllerInterface.DeleteCollection", nil, err == nil, err
	},
	"replicationcontrollers-get": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ReplicationControllerInterface.Get", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ReplicationControllers("demo")
		res, err := c2.Get(ctx, "fixture-item", v13.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ReplicationControllerInterface.Get", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"replicationcontrollers-getscale": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ReplicationControllerInterface.GetScale", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ReplicationControllers("demo")
		res, err := c2.GetScale(ctx, "fixture-item", v13.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ReplicationControllerInterface.GetScale", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"replicationcontrollers-list": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ReplicationControllerInterface.List", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ReplicationControllers("demo")
		res, err := c2.List(ctx, v13.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ReplicationControllerInterface.List", nil, err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"replicationcontrollers-patch": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ReplicationControllerInterface.Patch", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ReplicationControllers("demo")
		res, err := c2.Patch(ctx, "fixture-item", types.PatchType("application/merge-patch+json"), []byte("{}"), v13.PatchOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ReplicationControllerInterface.Patch", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"replicationcontrollers-update": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ReplicationControllerInterface.Update", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ReplicationControllers("demo")
		res, err := c2.Update(ctx, &v14.ReplicationController{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}}, v13.UpdateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ReplicationControllerInterface.Update", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"replicationcontrollers-updatescale": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ReplicationControllerInterface.UpdateScale", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ReplicationControllers("demo")
		res, err := c2.UpdateScale(ctx, "fixture-item", &v16.Scale{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}}, v13.UpdateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ReplicationControllerInterface.UpdateScale", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"replicationcontrollers-updatestatus": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ReplicationControllerInterface.UpdateStatus", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ReplicationControllers("demo")
		res, err := c2.UpdateStatus(ctx, &v14.ReplicationController{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}}, v13.UpdateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ReplicationControllerInterface.UpdateStatus", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"resourcequotas-apply": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ResourceQuotaInterface.Apply", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ResourceQuotas("demo")
		res, err := c2.Apply(ctx, &v1.ResourceQuotaApplyConfiguration{ObjectMetaApplyConfiguration: &v12.ObjectMetaApplyConfiguration{Name: rcStrPtr("fixture-item"), Namespace: rcStrPtr("demo")}}, v13.ApplyOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ResourceQuotaInterface.Apply", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"resourcequotas-applystatus": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ResourceQuotaInterface.ApplyStatus", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ResourceQuotas("demo")
		res, err := c2.ApplyStatus(ctx, &v1.ResourceQuotaApplyConfiguration{ObjectMetaApplyConfiguration: &v12.ObjectMetaApplyConfiguration{Name: rcStrPtr("fixture-item"), Namespace: rcStrPtr("demo")}}, v13.ApplyOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ResourceQuotaInterface.ApplyStatus", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"resourcequotas-create": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ResourceQuotaInterface.Create", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ResourceQuotas("demo")
		res, err := c2.Create(ctx, &v14.ResourceQuota{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}}, v13.CreateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ResourceQuotaInterface.Create", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"resourcequotas-delete": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ResourceQuotaInterface.Delete", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ResourceQuotas("demo")
		err = c2.Delete(ctx, "fixture-item", v13.DeleteOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ResourceQuotaInterface.Delete", nil, err == nil, err
	},
	"resourcequotas-deletecollection": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ResourceQuotaInterface.DeleteCollection", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ResourceQuotas("demo")
		err = c2.DeleteCollection(ctx, v13.DeleteOptions{}, v13.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ResourceQuotaInterface.DeleteCollection", nil, err == nil, err
	},
	"resourcequotas-get": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ResourceQuotaInterface.Get", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ResourceQuotas("demo")
		res, err := c2.Get(ctx, "fixture-item", v13.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ResourceQuotaInterface.Get", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"resourcequotas-list": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ResourceQuotaInterface.List", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ResourceQuotas("demo")
		res, err := c2.List(ctx, v13.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ResourceQuotaInterface.List", nil, err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"resourcequotas-patch": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ResourceQuotaInterface.Patch", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ResourceQuotas("demo")
		res, err := c2.Patch(ctx, "fixture-item", types.PatchType("application/merge-patch+json"), []byte("{}"), v13.PatchOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ResourceQuotaInterface.Patch", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"resourcequotas-update": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ResourceQuotaInterface.Update", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ResourceQuotas("demo")
		res, err := c2.Update(ctx, &v14.ResourceQuota{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}}, v13.UpdateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ResourceQuotaInterface.Update", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"resourcequotas-updatestatus": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ResourceQuotaInterface.UpdateStatus", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ResourceQuotas("demo")
		res, err := c2.UpdateStatus(ctx, &v14.ResourceQuota{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}}, v13.UpdateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ResourceQuotaInterface.UpdateStatus", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"secrets-apply": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.SecretInterface.Apply", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Secrets("demo")
		res, err := c2.Apply(ctx, &v1.SecretApplyConfiguration{ObjectMetaApplyConfiguration: &v12.ObjectMetaApplyConfiguration{Name: rcStrPtr("fixture-item"), Namespace: rcStrPtr("demo")}}, v13.ApplyOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.SecretInterface.Apply", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"secrets-create": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.SecretInterface.Create", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Secrets("demo")
		res, err := c2.Create(ctx, &v14.Secret{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}}, v13.CreateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.SecretInterface.Create", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"secrets-delete": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.SecretInterface.Delete", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Secrets("demo")
		err = c2.Delete(ctx, "fixture-item", v13.DeleteOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.SecretInterface.Delete", nil, err == nil, err
	},
	"secrets-deletecollection": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.SecretInterface.DeleteCollection", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Secrets("demo")
		err = c2.DeleteCollection(ctx, v13.DeleteOptions{}, v13.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.SecretInterface.DeleteCollection", nil, err == nil, err
	},
	"secrets-get": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.SecretInterface.Get", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Secrets("demo")
		res, err := c2.Get(ctx, "fixture-item", v13.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.SecretInterface.Get", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"secrets-list": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.SecretInterface.List", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Secrets("demo")
		res, err := c2.List(ctx, v13.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.SecretInterface.List", nil, err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"secrets-patch": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.SecretInterface.Patch", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Secrets("demo")
		res, err := c2.Patch(ctx, "fixture-item", types.PatchType("application/merge-patch+json"), []byte("{}"), v13.PatchOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.SecretInterface.Patch", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"secrets-update": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.SecretInterface.Update", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Secrets("demo")
		res, err := c2.Update(ctx, &v14.Secret{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}}, v13.UpdateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.SecretInterface.Update", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"serviceaccounts-apply": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceAccountInterface.Apply", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ServiceAccounts("demo")
		res, err := c2.Apply(ctx, &v1.ServiceAccountApplyConfiguration{ObjectMetaApplyConfiguration: &v12.ObjectMetaApplyConfiguration{Name: rcStrPtr("fixture-item"), Namespace: rcStrPtr("demo")}}, v13.ApplyOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceAccountInterface.Apply", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"serviceaccounts-create": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceAccountInterface.Create", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ServiceAccounts("demo")
		res, err := c2.Create(ctx, &v14.ServiceAccount{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}}, v13.CreateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceAccountInterface.Create", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"serviceaccounts-createtoken": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceAccountInterface.CreateToken", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ServiceAccounts("demo")
		res, err := c2.CreateToken(ctx, "fixture-item", &v17.TokenRequest{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}}, v13.CreateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceAccountInterface.CreateToken", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"serviceaccounts-delete": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceAccountInterface.Delete", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ServiceAccounts("demo")
		err = c2.Delete(ctx, "fixture-item", v13.DeleteOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceAccountInterface.Delete", nil, err == nil, err
	},
	"serviceaccounts-deletecollection": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceAccountInterface.DeleteCollection", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ServiceAccounts("demo")
		err = c2.DeleteCollection(ctx, v13.DeleteOptions{}, v13.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceAccountInterface.DeleteCollection", nil, err == nil, err
	},
	"serviceaccounts-get": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceAccountInterface.Get", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ServiceAccounts("demo")
		res, err := c2.Get(ctx, "fixture-item", v13.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceAccountInterface.Get", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"serviceaccounts-list": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceAccountInterface.List", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ServiceAccounts("demo")
		res, err := c2.List(ctx, v13.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceAccountInterface.List", nil, err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"serviceaccounts-patch": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceAccountInterface.Patch", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ServiceAccounts("demo")
		res, err := c2.Patch(ctx, "fixture-item", types.PatchType("application/merge-patch+json"), []byte("{}"), v13.PatchOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceAccountInterface.Patch", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"serviceaccounts-update": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceAccountInterface.Update", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.ServiceAccounts("demo")
		res, err := c2.Update(ctx, &v14.ServiceAccount{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}}, v13.UpdateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceAccountInterface.Update", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"services-apply": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceInterface.Apply", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Services("demo")
		res, err := c2.Apply(ctx, &v1.ServiceApplyConfiguration{ObjectMetaApplyConfiguration: &v12.ObjectMetaApplyConfiguration{Name: rcStrPtr("fixture-item"), Namespace: rcStrPtr("demo")}}, v13.ApplyOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceInterface.Apply", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"services-applystatus": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceInterface.ApplyStatus", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Services("demo")
		res, err := c2.ApplyStatus(ctx, &v1.ServiceApplyConfiguration{ObjectMetaApplyConfiguration: &v12.ObjectMetaApplyConfiguration{Name: rcStrPtr("fixture-item"), Namespace: rcStrPtr("demo")}}, v13.ApplyOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceInterface.ApplyStatus", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"services-create": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceInterface.Create", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Services("demo")
		res, err := c2.Create(ctx, &v14.Service{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}}, v13.CreateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceInterface.Create", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"services-delete": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceInterface.Delete", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Services("demo")
		err = c2.Delete(ctx, "fixture-item", v13.DeleteOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceInterface.Delete", nil, err == nil, err
	},
	"services-get": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceInterface.Get", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Services("demo")
		res, err := c2.Get(ctx, "fixture-item", v13.GetOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceInterface.Get", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"services-list": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceInterface.List", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Services("demo")
		res, err := c2.List(ctx, v13.ListOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceInterface.List", nil, err == nil && res != nil && res.Items != nil && len(res.Items) == 0, err
	},
	"services-patch": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceInterface.Patch", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Services("demo")
		res, err := c2.Patch(ctx, "fixture-item", types.PatchType("application/merge-patch+json"), []byte("{}"), v13.PatchOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceInterface.Patch", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"services-update": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceInterface.Update", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Services("demo")
		res, err := c2.Update(ctx, &v14.Service{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}}, v13.UpdateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceInterface.Update", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
	"services-updatestatus": func(ctx context.Context, config *rest.Config) (string, error, bool, error) {
		c0, err := kubernetes.NewForConfig(config)
		if err != nil {
			return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceInterface.UpdateStatus", err, false, nil
		}
		c1 := c0.CoreV1()
		c2 := c1.Services("demo")
		res, err := c2.UpdateStatus(ctx, &v14.Service{ObjectMeta: v13.ObjectMeta{Name: "fixture-item", Namespace: "demo"}}, v13.UpdateOptions{})
		return "k8s.io/client-go/kubernetes/typed/core/v1.ServiceInterface.UpdateStatus", nil, err == nil && res != nil && res.Name == "fixture-item" && res.Namespace == "demo", err
	},
}
