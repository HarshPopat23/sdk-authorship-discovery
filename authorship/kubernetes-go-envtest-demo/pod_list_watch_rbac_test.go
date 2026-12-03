//go:build integration

package main

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	authv1 "k8s.io/api/authentication/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
)

func TestPodListWatchRBAC(t *testing.T) {
	assets := os.Getenv("KUBEBUILDER_ASSETS")
	if assets == "" {
		t.Fatal("KUBEBUILDER_ASSETS must point to checksum-verified envtest v1.36.2 binaries")
	}

	no := false
	env := &envtest.Environment{
		BinaryAssetsDirectory:    assets,
		UseExistingCluster:       &no,
		DownloadBinaryAssets:     false,
		ControlPlaneStartTimeout: 60 * time.Second,
		ControlPlaneStopTimeout:  30 * time.Second,
	}
	adminCfg, err := env.Start()
	if err != nil {
		t.Fatalf("start envtest: %v", err)
	}
	defer func() {
		if stopErr := env.Stop(); stopErr != nil {
			t.Errorf("stop envtest: %v", stopErr)
		}
	}()

	adminClient, err := kubernetes.NewForConfig(adminCfg)
	if err != nil {
		t.Fatalf("admin client: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	ver, err := adminClient.Discovery().ServerVersion()
	if err != nil {
		t.Fatalf("server version: %v", err)
	}
	t.Logf("envtest apiserver version: %s", ver.GitVersion)

	const ns = "perm-rbac-test"
	if _, err := adminClient.CoreV1().Namespaces().Create(ctx, &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{Name: ns},
	}, metav1.CreateOptions{}); err != nil {
		t.Fatalf("create namespace: %v", err)
	}
	defer func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanCancel()
		_ = adminClient.CoreV1().Namespaces().Delete(cleanCtx, ns, metav1.DeleteOptions{})
	}()

	makeRestrictedClient := func(saName, roleName, verb string) *kubernetes.Clientset {
		if _, err := adminClient.CoreV1().ServiceAccounts(ns).Create(ctx, &corev1.ServiceAccount{
			ObjectMeta: metav1.ObjectMeta{Name: saName, Namespace: ns},
		}, metav1.CreateOptions{}); err != nil {
			t.Fatalf("create sa %s: %v", saName, err)
		}
		if _, err := adminClient.RbacV1().Roles(ns).Create(ctx, &rbacv1.Role{
			ObjectMeta: metav1.ObjectMeta{Name: roleName, Namespace: ns},
			Rules: []rbacv1.PolicyRule{{
				APIGroups: []string{""},
				Resources: []string{"pods"},
				Verbs:     []string{verb},
			}},
		}, metav1.CreateOptions{}); err != nil {
			t.Fatalf("create role %s: %v", roleName, err)
		}
		if _, err := adminClient.RbacV1().RoleBindings(ns).Create(ctx, &rbacv1.RoleBinding{
			ObjectMeta: metav1.ObjectMeta{Name: roleName + "-binding", Namespace: ns},
			Subjects: []rbacv1.Subject{{
				Kind:      rbacv1.ServiceAccountKind,
				Name:      saName,
				Namespace: ns,
			}},
			RoleRef: rbacv1.RoleRef{
				APIGroup: rbacv1.GroupName,
				Kind:     "Role",
				Name:     roleName,
			},
		}, metav1.CreateOptions{}); err != nil {
			t.Fatalf("create rolebinding %s: %v", roleName, err)
		}

		exp := int64(600)
		tok, err := adminClient.CoreV1().ServiceAccounts(ns).CreateToken(ctx, saName, &authv1.TokenRequest{
			Spec: authv1.TokenRequestSpec{ExpirationSeconds: &exp},
		}, metav1.CreateOptions{})
		if err != nil {
			t.Fatalf("create token %s: %v", saName, err)
		}
		restrictedCfg := rest.AnonymousClientConfig(adminCfg)
		restrictedCfg.BearerToken = tok.Status.Token
		client, err := kubernetes.NewForConfig(restrictedCfg)
		if err != nil {
			t.Fatalf("restricted client %s: %v", saName, err)
		}
		return client
	}

	listOnlyClient := makeRestrictedClient("list-only-sa", "pod-list-only", "list")
	watchOnlyClient := makeRestrictedClient("watch-only-sa", "pod-watch-only", "watch")

	// Bounded readiness polling for RBAC propagation (no arbitrary sleep).
	if err := wait.PollUntilContextTimeout(ctx, 100*time.Millisecond, 10*time.Second, true, func(ctx context.Context) (bool, error) {
		if _, err := listOnlyClient.CoreV1().Pods(ns).List(ctx, metav1.ListOptions{}); err != nil {
			if apierrors.IsForbidden(err) {
				return false, nil
			}
			return false, err
		}
		w, err := watchOnlyClient.CoreV1().Pods(ns).Watch(ctx, metav1.ListOptions{})
		if err != nil {
			if apierrors.IsForbidden(err) {
				return false, nil
			}
			return false, err
		}
		w.Stop()
		return true, nil
	}); err != nil {
		t.Fatalf("RBAC readiness polling failed: %v", err)
	}

	// 1. list-only identity: List allowed, Watch forbidden.
	if _, err := listOnlyClient.CoreV1().Pods(ns).List(ctx, metav1.ListOptions{}); err != nil {
		t.Fatalf("list-only Pod List expected allowed, got: %v", err)
	}
	wForbidden, err := listOnlyClient.CoreV1().Pods(ns).Watch(ctx, metav1.ListOptions{})
	if err == nil {
		wForbidden.Stop()
		t.Fatal("list-only Pod Watch expected Forbidden, got allowed")
	}
	if !apierrors.IsForbidden(err) {
		t.Fatalf("list-only Pod Watch expected Forbidden, got: %v", err)
	}
	t.Logf("list-only: List=allowed (200), Watch=forbidden (%v)", err)

	// 2. watch-only identity: List forbidden, Watch allowed.
	if _, err := watchOnlyClient.CoreV1().Pods(ns).List(ctx, metav1.ListOptions{}); err == nil {
		t.Fatal("watch-only Pod List expected Forbidden, got allowed")
	} else if !apierrors.IsForbidden(err) {
		t.Fatalf("watch-only Pod List expected Forbidden, got: %v", err)
	} else {
		t.Logf("watch-only: List=forbidden (%v)", err)
	}
	wAllowed, err := watchOnlyClient.CoreV1().Pods(ns).Watch(ctx, metav1.ListOptions{})
	if err != nil {
		t.Fatalf("watch-only Pod Watch expected allowed, got: %v", err)
	}
	wAllowed.Stop()
	fmt.Println("ENVTEST_RBAC_MATRIX: list-only=(List:allowed,Watch:forbidden) watch-only=(List:forbidden,Watch:allowed)")
}
