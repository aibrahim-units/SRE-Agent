package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

// Executor runs a validated remediation action after human approval.
type Executor interface {
	Mode() string
	Execute(ctx context.Context, cmd string) (string, error)
}

// DryRunExecutor validates the command against guardrails but never executes it.
type DryRunExecutor struct{}

func (d DryRunExecutor) Mode() string { return "dry-run" }

func (d DryRunExecutor) Execute(_ context.Context, cmd string) (string, error) {
	args, err := ValidateCommand(cmd)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("[DRY-RUN] would execute: %s", strings.Join(args, " ")), nil
}

// ClientGoExecutor runs validated remediation actions directly against the
// Kubernetes API via client-go (no kubectl binary or shell needed in distroless).
type ClientGoExecutor struct {
	clientset kubernetes.Interface
}

func NewClientGoExecutorFromEnv() (*ClientGoExecutor, error) {
	cfg, err := rest.InClusterConfig()
	if err != nil {
		if !errors.Is(err, rest.ErrNotInCluster) {
			return nil, fmt.Errorf("build in-cluster config: %w", err)
		}
		kubeconfig := strings.TrimSpace(os.Getenv("KUBECONFIG"))
		if kubeconfig == "" {
			return nil, fmt.Errorf("not running in-cluster and KUBECONFIG is not set")
		}
		cfg, err = clientcmd.BuildConfigFromFlags("", kubeconfig)
		if err != nil {
			return nil, fmt.Errorf("build kubeconfig client: %w", err)
		}
	}
	cs, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return nil, fmt.Errorf("create kubernetes clientset: %w", err)
	}
	return &ClientGoExecutor{clientset: cs}, nil
}

func (c *ClientGoExecutor) Mode() string { return "live" }

func (c *ClientGoExecutor) Execute(ctx context.Context, cmd string) (string, error) {
	args, err := ValidateCommand(cmd)
	if err != nil {
		return "", err
	}

	namespace, restArgs := parseNamespaceAndArgs(args[1:])
	if len(restArgs) == 0 {
		return "", fmt.Errorf("empty action after namespace flags")
	}

	switch strings.ToLower(restArgs[0]) {
	case "rollout":
		return c.execRollout(ctx, namespace, restArgs[1:])
	case "scale":
		return c.execScale(ctx, namespace, restArgs[1:])
	case "set":
		return c.execSet(ctx, namespace, restArgs[1:])
	case "get":
		return c.execGet(ctx, namespace, restArgs[1:])
	default:
		return "", fmt.Errorf("unsupported live action via client-go: %q", strings.Join(restArgs, " "))
	}
}

func parseNamespaceAndArgs(args []string) (string, []string) {
	ns := "default"
	var out []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if (arg == "-n" || arg == "--namespace") && i+1 < len(args) {
			ns = args[i+1]
			i++
			continue
		}
		if strings.HasPrefix(arg, "--namespace=") {
			ns = strings.TrimPrefix(arg, "--namespace=")
			continue
		}
		out = append(out, arg)
	}
	return ns, out
}

func parseDeploymentTarget(target string) (string, error) {
	lower := strings.ToLower(target)
	switch {
	case strings.HasPrefix(lower, "deploy/"):
		return target[len("deploy/"):], nil
	case strings.HasPrefix(lower, "deployment/"):
		return target[len("deployment/"):], nil
	case strings.HasPrefix(lower, "deployments/"):
		return target[len("deployments/"):], nil
	default:
		return "", fmt.Errorf("expected deployment target (deploy/<name>), got %q", target)
	}
}

func (c *ClientGoExecutor) execRollout(ctx context.Context, ns string, args []string) (string, error) {
	if len(args) < 2 {
		return "", fmt.Errorf("rollout requires action and target")
	}
	action := strings.ToLower(args[0])
	name, err := parseDeploymentTarget(args[1])
	if err != nil {
		return "", err
	}

	switch action {
	case "restart":
		patch := map[string]any{
			"spec": map[string]any{
				"template": map[string]any{
					"metadata": map[string]any{
						"annotations": map[string]string{
							"kubectl.kubernetes.io/restartedAt": time.Now().UTC().Format(time.RFC3339),
						},
					},
				},
			},
		}
		payload, err := json.Marshal(patch)
		if err != nil {
			return "", fmt.Errorf("marshal restart patch: %w", err)
		}
		if _, err := c.clientset.AppsV1().Deployments(ns).Patch(
			ctx, name, types.StrategicMergePatchType, payload, metav1.PatchOptions{},
		); err != nil {
			return "", fmt.Errorf("rollout restart %s/%s failed: %w", ns, name, err)
		}
		return fmt.Sprintf("deployment.apps/%s restarted (namespace=%s)", name, ns), nil

	case "status":
		dep, err := c.clientset.AppsV1().Deployments(ns).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return "", fmt.Errorf("get deployment %s/%s failed: %w", ns, name, err)
		}
		var desired int32 = 1
		if dep.Spec.Replicas != nil {
			desired = *dep.Spec.Replicas
		}
		return fmt.Sprintf(
			"deployment %s/%s status: ready=%d updated=%d desired=%d",
			ns, name, dep.Status.ReadyReplicas, dep.Status.UpdatedReplicas, desired,
		), nil

	default:
		return "", fmt.Errorf("unsupported rollout action %q", action)
	}
}

func (c *ClientGoExecutor) execScale(ctx context.Context, ns string, args []string) (string, error) {
	if len(args) < 2 {
		return "", fmt.Errorf("scale requires target and --replicas=<N>")
	}
	name, err := parseDeploymentTarget(args[0])
	if err != nil {
		return "", err
	}
	replicasStr := ""
	for _, a := range args[1:] {
		if strings.HasPrefix(a, "--replicas=") {
			replicasStr = strings.TrimPrefix(a, "--replicas=")
		}
	}
	replicas, err := strconv.ParseInt(replicasStr, 10, 32)
	if err != nil || replicas < 0 || replicas > 50 {
		return "", fmt.Errorf("invalid --replicas value %q (allowed: 0..50)", replicasStr)
	}

	dep, err := c.clientset.AppsV1().Deployments(ns).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return "", fmt.Errorf("get deployment %s/%s failed: %w", ns, name, err)
	}
	r32 := int32(replicas)
	dep.Spec.Replicas = &r32
	if _, err := c.clientset.AppsV1().Deployments(ns).Update(ctx, dep, metav1.UpdateOptions{}); err != nil {
		return "", fmt.Errorf("scale deployment %s/%s failed: %w", ns, name, err)
	}
	return fmt.Sprintf("deployment.apps/%s scaled to %d replica(s) (namespace=%s)", name, r32, ns), nil
}

func (c *ClientGoExecutor) execSet(ctx context.Context, ns string, args []string) (string, error) {
	if len(args) < 3 || strings.ToLower(args[0]) != "resources" {
		return "", fmt.Errorf("only 'set resources deploy/<name> --limits=...' is supported")
	}
	name, err := parseDeploymentTarget(args[1])
	if err != nil {
		return "", err
	}

	limitsRaw := ""
	for _, a := range args[2:] {
		if strings.HasPrefix(a, "--limits=") {
			limitsRaw = strings.TrimPrefix(a, "--limits=")
		}
	}
	if limitsRaw == "" {
		return "", fmt.Errorf("set resources requires --limits=key=value[,key=value]")
	}

	parsedLimits := corev1.ResourceList{}
	for _, pair := range strings.Split(limitsRaw, ",") {
		kv := strings.SplitN(strings.TrimSpace(pair), "=", 2)
		if len(kv) != 2 {
			return "", fmt.Errorf("invalid resource limit %q", pair)
		}
		qty, err := resource.ParseQuantity(kv[1])
		if err != nil {
			return "", fmt.Errorf("invalid quantity for %s (%q): %w", kv[0], kv[1], err)
		}
		switch strings.ToLower(kv[0]) {
		case "memory":
			parsedLimits[corev1.ResourceMemory] = qty
		case "cpu":
			parsedLimits[corev1.ResourceCPU] = qty
		default:
			return "", fmt.Errorf("unsupported resource limit key %q (allowed: memory, cpu)", kv[0])
		}
	}

	dep, err := c.clientset.AppsV1().Deployments(ns).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return "", fmt.Errorf("get deployment %s/%s failed: %w", ns, name, err)
	}
	if len(dep.Spec.Template.Spec.Containers) == 0 {
		return "", fmt.Errorf("deployment %s/%s has no containers", ns, name)
	}
	if dep.Spec.Template.Spec.Containers[0].Resources.Limits == nil {
		dep.Spec.Template.Spec.Containers[0].Resources.Limits = corev1.ResourceList{}
	}
	for k, v := range parsedLimits {
		dep.Spec.Template.Spec.Containers[0].Resources.Limits[k] = v
	}
	if _, err := c.clientset.AppsV1().Deployments(ns).Update(ctx, dep, metav1.UpdateOptions{}); err != nil {
		return "", fmt.Errorf("update resources on %s/%s failed: %w", ns, name, err)
	}
	return fmt.Sprintf("deployment.apps/%s limits updated (%s) in namespace %s", name, limitsRaw, ns), nil
}

func (c *ClientGoExecutor) execGet(ctx context.Context, ns string, args []string) (string, error) {
	if len(args) == 0 {
		return "", fmt.Errorf("get requires resource type")
	}
	switch strings.ToLower(args[0]) {
	case "pod", "pods":
		list, err := c.clientset.CoreV1().Pods(ns).List(ctx, metav1.ListOptions{})
		if err != nil {
			return "", fmt.Errorf("list pods in %s failed: %w", ns, err)
		}
		var lines []string
		for _, p := range list.Items {
			lines = append(lines, fmt.Sprintf("%s (%s)", p.Name, p.Status.Phase))
		}
		return strings.Join(lines, "\n"), nil
	case "deploy", "deployment", "deployments":
		list, err := c.clientset.AppsV1().Deployments(ns).List(ctx, metav1.ListOptions{})
		if err != nil {
			return "", fmt.Errorf("list deployments in %s failed: %w", ns, err)
		}
		var lines []string
		for _, d := range list.Items {
			lines = append(lines, fmt.Sprintf("%s (ready=%d)", d.Name, d.Status.ReadyReplicas))
		}
		return strings.Join(lines, "\n"), nil
	case "svc", "service", "services":
		list, err := c.clientset.CoreV1().Services(ns).List(ctx, metav1.ListOptions{})
		if err != nil {
			return "", fmt.Errorf("list services in %s failed: %w", ns, err)
		}
		var lines []string
		for _, s := range list.Items {
			lines = append(lines, fmt.Sprintf("%s (%s)", s.Name, s.Spec.Type))
		}
		return strings.Join(lines, "\n"), nil
	default:
		return "", fmt.Errorf("unsupported get resource %q", args[0])
	}
}

// NewExecutorFromEnv selects DryRunExecutor by default for safety.
// Set EXECUTE_MODE=live only when running inside an authorized cluster (or with KUBECONFIG).
func NewExecutorFromEnv(mode string) (Executor, error) {
	if strings.EqualFold(strings.TrimSpace(mode), "live") {
		return NewClientGoExecutorFromEnv()
	}
	return DryRunExecutor{}, nil
}
