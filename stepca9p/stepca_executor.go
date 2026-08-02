package stepca9p

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// StepcaExecutor runs step certificate commands via exec.
type StepcaExecutor struct {
	stepPath string
}

// NewStepcaExecutor creates an executor that runs the step binary.
func NewStepcaExecutor(stepPath string) *StepcaExecutor {
	if stepPath == "" {
		stepPath = "step"
	}
	return &StepcaExecutor{stepPath: stepPath}
}

// Execute runs a command via the step CLI and returns stdout.
func (e *StepcaExecutor) Execute(ctx context.Context, command string) (string, error) {
	command = strings.TrimSpace(command)
	if command == "" {
		return "", fmt.Errorf("empty command")
	}

	// Parse: "step certificate sign foo.csr ca.crt ca.key --not-after=8760h"
	// We pass the full command string to sh -c for shell parsing
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", command)
	cmd.Env = append(cmd.Env, "STEPPATH="+expandPath("~/.step"))

	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("step: %w\n%s", err, string(out))
	}
	return string(out), nil
}

func expandPath(p string) string {
	if strings.HasPrefix(p, "~/") {
		return "/home/scott" + p[1:]
	}
	return p
}
