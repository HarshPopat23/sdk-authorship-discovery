//go:build integration

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
)

func TestPodListWatchRBAC(t *testing.T) {
	assets := os.Getenv("KUBEBUILDER_ASSETS")
	if assets == "" {
		t.Fatal("KUBEBUILDER_ASSETS must be set (run setup_envtest.py); no fake-client fallback")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	no := false
	env := &envtest.Environment{
		BinaryAssetsDirectory:    assets,
		AttachControlPlaneOutput: os.Getenv("ENVTEST_DEBUG") == "1",
		UseExistingCluster:       &no,
		DownloadBinaryAssets:     false,
		ControlPlaneStartTimeout: 60 * time.Second,
		ControlPlaneStopTimeout:  30 * time.Second,
	}
	env.ControlPlane.GetAPIServer().Configure().Set("advertise-address", "127.0.0.1").Set("bind-address", "127.0.0.1")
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
		t.Fatal(err)
	}

	const testNS = "rbac-list-watch"
	if _, err := adminClient.CoreV1().Namespaces().Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: testNS}}, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}

	outDir := t.TempDir()
	genCmd := exec.Command(
		"go", "run", ".",
		"--project", "list_watch_fixture",
		"--mapping", "../kubernetes-go-verification-runner/results/discovered-list-watch-compact-sdk-mapping.yaml",
		"--out", outDir,
	)
	genCmd.Dir = "../kubernetes-go-demo"
	if out, err := genCmd.CombinedOutput(); err != nil {
		t.Fatalf("generate list/watch profile: %v\n%s", err, string(out))
	}
	conds, err := loadProfileConditions(filepath.Join(outDir, "profile.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(conds) < 2 {
		t.Fatalf("expected at least 2 generated conditions, got %d", len(conds))
	}

	listRule, err := deriveRBACPolicyRule(conds[0])
	if err != nil {
		t.Fatal(err)
	}
	watchRule, err := deriveRBACPolicyRule(conds[1])
	if err != nil {
		t.Fatal(err)
	}

	createRestrictedClient := func(userName, roleName string, rule rbacv1.PolicyRule) *kubernetes.Clientset {
		if _, err := adminClient.RbacV1().Roles(testNS).Create(ctx, &rbacv1.Role{
			ObjectMeta: metav1.ObjectMeta{Name: roleName, Namespace: testNS},
			Rules:      []rbacv1.PolicyRule{rule},
		}, metav1.CreateOptions{}); err != nil {
			t.Fatal(err)
		}
		if _, err := adminClient.RbacV1().RoleBindings(testNS).Create(ctx, &rbacv1.RoleBinding{
			ObjectMeta: metav1.ObjectMeta{Name: roleName + "-binding", Namespace: testNS},
			Subjects:   []rbacv1.Subject{{Kind: "User", Name: userName, APIGroup: rbacv1.GroupName}},
			RoleRef:    rbacv1.RoleRef{Kind: "Role", Name: roleName, APIGroup: rbacv1.GroupName},
		}, metav1.CreateOptions{}); err != nil {
			t.Fatal(err)
		}
		user, err := env.AddUser(envtest.User{Name: userName}, nil)
		if err != nil {
			t.Fatal(err)
		}
		cs, err := kubernetes.NewForConfig(user.Config())
		if err != nil {
			t.Fatal(err)
		}
		return cs
	}

	listOnlyClient := createRestrictedClient("list-only-user", "pod-list-only", listRule)
	watchOnlyClient := createRestrictedClient("watch-only-user", "pod-watch-only", watchRule)

	// Bounded readiness polling until RBAC authorizer reflects the new RoleBindings.
	pollUntil := func(check func() error) error {
		deadline := time.Now().Add(15 * time.Second)
		var lastErr error
		for time.Now().Before(deadline) {
			if lastErr = check(); lastErr == nil {
				return nil
			}
			time.Sleep(150 * time.Millisecond)
		}
		return lastErr
	}

	if err := pollUntil(func() error {
		_, err := listOnlyClient.CoreV1().Pods(testNS).List(ctx, metav1.ListOptions{})
		return err
	}); err != nil {
		t.Fatalf("list-only identity List failed: %v", err)
	}
	if w, err := listOnlyClient.CoreV1().Pods(testNS).Watch(ctx, metav1.ListOptions{}); err == nil {
		w.Stop()
		t.Fatal("list-only identity Watch unexpectedly allowed")
	} else if !apierrors.IsForbidden(err) {
		t.Fatalf("list-only identity Watch expected Forbidden, got: %v", err)
	}

	if _, err := watchOnlyClient.CoreV1().Pods(testNS).List(ctx, metav1.ListOptions{}); err == nil {
		t.Fatal("watch-only identity List unexpectedly allowed")
	} else if !apierrors.IsForbidden(err) {
		t.Fatalf("watch-only identity List expected Forbidden, got: %v", err)
	}
	if err := pollUntil(func() error {
		w, err := watchOnlyClient.CoreV1().Pods(testNS).Watch(ctx, metav1.ListOptions{})
		if err != nil {
			return fmt.Errorf("watch-only Watch: %w", err)
		}
		w.Stop()
		return nil
	}); err != nil {
		t.Fatalf("watch-only identity Watch failed: %v", err)
	}
	t.Log("RBAC MATRIX VERIFIED: list-only(List=200, Watch=403) | watch-only(List=403, Watch=200)")
}
