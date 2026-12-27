package main

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// Executor runs a validated kubectl command after human approval.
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

// LiveKubectlExecutor runs validated kubectl commands directly (never via sh -c).
type LiveKubectlExecutor struct{}

func (l LiveKubectlExecutor) Mode() string { return "live" }

func (l LiveKubectlExecutor) Execute(ctx context.Context, cmd string) (string, error) {
	args, err := ValidateCommand(cmd)
	if err != nil {
		return "", err
	}
	out, err := exec.CommandContext(ctx, args[0], args[1:]...).CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("kubectl failed: %w", err)
	}
	return string(out), nil
}

// NewExecutorFromEnv selects DryRunExecutor by default for safety.
// Set EXECUTE_MODE=live only when running inside an authorized cluster.
func NewExecutorFromEnv(mode string) Executor {
	if strings.EqualFold(strings.TrimSpace(mode), "live") {
		return LiveKubectlExecutor{}
	}
	return DryRunExecutor{}
}
