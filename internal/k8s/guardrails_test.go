package k8s

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestValidateCommand_AllowsSafeCommands(t *testing.T) {
	valid := []string{
		"kubectl -n payments set resources deploy/payments-api --limits=memory=1Gi",
		"kubectl -n orders rollout restart deploy/orders-worker",
		"kubectl -n ingress rollout status deploy/nginx-ingress",
		"kubectl --namespace=default get pods",
		"kubectl -n default logs deploy/web",
	}

	for _, cmd := range valid {
		if _, err := ValidateCommand(cmd); err != nil {
			t.Errorf("expected valid command %q to pass, got error: %v", cmd, err)
		}
	}
}

func TestValidateCommand_BlocksUnsafeCommands(t *testing.T) {
	blocked := []string{
		"",
		"rm -rf /",
		"kubectl delete pod foo -n default",
		"kubectl -n kube-system rollout restart deploy/coredns",
		"kubectl -n default get secrets",
		"kubectl -n default exec -it pod/web -- sh",
		"kubectl -n default get pods; rm -rf /",
		"kubectl -n default get pods && whoami",
		"kubectl -n default get pods | grep foo",
		"kubectl -n default get $(cat /etc/passwd)",
		"kubectl -n default apply -f evil.yaml",
		"kubectl --namespace=kube-system get pods",
		"kubectl -n backend get configmap app-config",
		"kubectl -n backend get cm/app-config",
		"kubectl -n backend get secret/db-creds",
		"kubectl -n backend get serviceaccount",
		"kubectl -n backend get pods -o yaml",
		"kubectl -n backend get pods --output=json",
		"kubectl -n backend get pods --token=abc123",
		"kubectl -n backend get pods --as=system:admin",
		"kubectl -n backend get pods --kubeconfig=/tmp/kc",
		"kubectl -n backend get pods\u200b",
		"kubectl -n backend get pods " + strings.Repeat("a", 300),
		"kubectl -n sre-agent get sre-agent-secrets",
	}

	for _, cmd := range blocked {
		_, err := ValidateCommand(cmd)
		if !errors.Is(err, ErrCommandBlocked) {
			t.Errorf("expected command %q to be blocked with ErrCommandBlocked, got: %v", cmd, err)
		}
	}
}

func TestDryRunExecutor(t *testing.T) {
	exec := DryRunExecutor{}
	out, err := exec.Execute(context.Background(), "kubectl -n orders rollout restart deploy/orders-worker")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.HasPrefix(out, "[DRY-RUN] would execute:") {
		t.Fatalf("unexpected output: %q", out)
	}
	if _, err := exec.Execute(context.Background(), "kubectl delete ns payments"); !errors.Is(err, ErrCommandBlocked) {
		t.Fatalf("expected ErrCommandBlocked, got: %v", err)
	}
}
