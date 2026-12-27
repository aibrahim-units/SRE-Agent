package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func int32Ptr(v int32) *int32 { return &v }

func TestClientGoExecutor(t *testing.T) {
	ctx := context.Background()
	cs := fake.NewSimpleClientset(
		&appsv1.Deployment{
			ObjectMeta: metav1.ObjectMeta{Name: "payments-api", Namespace: "payments"},
			Spec: appsv1.DeploymentSpec{
				Replicas: int32Ptr(2),
				Template: corev1.PodTemplateSpec{
					Spec: corev1.PodSpec{
						Containers: []corev1.Container{
							{Name: "api", Image: "payments-api:latest"},
						},
					},
				},
			},
			Status: appsv1.DeploymentStatus{ReadyReplicas: 2, UpdatedReplicas: 2},
		},
		&corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: "payments-api-abc", Namespace: "payments"},
			Status:     corev1.PodStatus{Phase: corev1.PodRunning},
		},
	)
	exec := &ClientGoExecutor{clientset: cs}

	if exec.Mode() != "live" {
		t.Fatalf("expected Mode()=live, got %q", exec.Mode())
	}

	// 1. rollout restart adds restartedAt annotation.
	out, err := exec.Execute(ctx, "kubectl -n payments rollout restart deploy/payments-api")
	if err != nil {
		t.Fatalf("rollout restart failed: %v", err)
	}
	if !strings.Contains(out, "restarted") {
		t.Fatalf("unexpected restart output: %q", out)
	}
	dep, _ := cs.AppsV1().Deployments("payments").Get(ctx, "payments-api", metav1.GetOptions{})
	if dep.Spec.Template.Annotations["kubectl.kubernetes.io/restartedAt"] == "" {
		t.Fatalf("expected restartedAt annotation to be set")
	}

	// 2. rollout status returns replica counts.
	out, err = exec.Execute(ctx, "kubectl -n payments rollout status deploy/payments-api")
	if err != nil || !strings.Contains(out, "ready=2") {
		t.Fatalf("unexpected rollout status: out=%q err=%v", out, err)
	}

	// 3. set resources updates memory limit.
	if _, err := exec.Execute(ctx, "kubectl -n payments set resources deploy/payments-api --limits=memory=1Gi"); err != nil {
		t.Fatalf("set resources failed: %v", err)
	}
	dep, _ = cs.AppsV1().Deployments("payments").Get(ctx, "payments-api", metav1.GetOptions{})
	gotMem := dep.Spec.Template.Spec.Containers[0].Resources.Limits[corev1.ResourceMemory]
	wantMem := resource.MustParse("1Gi")
	if gotMem.Cmp(wantMem) != 0 {
		t.Fatalf("expected memory limit 1Gi, got %s", gotMem.String())
	}

	// 4. scale updates replicas.
	if _, err := exec.Execute(ctx, "kubectl -n payments scale deploy/payments-api --replicas=4"); err != nil {
		t.Fatalf("scale failed: %v", err)
	}
	dep, _ = cs.AppsV1().Deployments("payments").Get(ctx, "payments-api", metav1.GetOptions{})
	if dep.Spec.Replicas == nil || *dep.Spec.Replicas != 4 {
		t.Fatalf("expected 4 replicas, got %v", dep.Spec.Replicas)
	}

	// 5. get pods lists running pod.
	out, err = exec.Execute(ctx, "kubectl -n payments get pods")
	if err != nil || !strings.Contains(out, "payments-api-abc (Running)") {
		t.Fatalf("unexpected get pods output: out=%q err=%v", out, err)
	}

	// 6. Guardrails still block unsafe commands before API calls.
	if _, err := exec.Execute(ctx, "kubectl -n payments delete pod payments-api-abc"); !errors.Is(err, ErrCommandBlocked) {
		t.Fatalf("expected ErrCommandBlocked, got %v", err)
	}

	// 7. Unsupported actions fail cleanly without shelling out.
	if _, err := exec.Execute(ctx, "kubectl -n payments describe pod payments-api-abc"); err == nil {
		t.Fatalf("expected error for unsupported describe action")
	}
}
