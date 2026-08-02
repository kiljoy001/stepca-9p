package stepca9p

import (
	"context"
	"os"
	"strings"
	"testing"
)

// fakeStepBinary creates a temporary step binary for testing.
func fakeStepBinary(t *testing.T, script string) string {
	t.Helper()
	f, err := os.CreateTemp("", "step-test-*")
	if err != nil {
		t.Fatalf("create temp: %v", err)
	}
	f.WriteString("#!/bin/sh\n")
	f.WriteString(script)
	f.Chmod(0755)
	f.Close()
	return f.Name()
}

func TestStepcaExecutorEcho(t *testing.T) {
	stepBin := fakeStepBinary(t, `echo "hello world"`)
	defer os.Remove(stepBin)

	e := NewStepcaExecutor(stepBin)
	result, err := e.Execute(context.Background(), stepBin)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if strings.TrimSpace(result) != "hello world" {
		t.Errorf("got %q, want %q", result, "hello world")
	}
}

func TestStepcaExecutorEmptyCommand(t *testing.T) {
	e := NewStepcaExecutor("/bin/echo")
	_, err := e.Execute(context.Background(), "")
	if err == nil {
		t.Fatal("expected error for empty command")
	}
}

func TestStepcaExecutorCommandFails(t *testing.T) {
	stepBin := fakeStepBinary(t, `echo "error message" >&2; exit 1`)
	defer os.Remove(stepBin)

	e := NewStepcaExecutor(stepBin)
	result, err := e.Execute(context.Background(), stepBin)
	if err == nil {
		t.Fatal("expected error for failing command")
	}
	if !strings.Contains(result, "error message") {
		t.Errorf("result should contain stderr: %q", result)
	}
}

func TestStepcaExecutorTimeout(t *testing.T) {
	stepBin := fakeStepBinary(t, `sleep 10`)
	defer os.Remove(stepBin)

	e := NewStepcaExecutor(stepBin)
	ctx, cancel := context.WithTimeout(context.Background(), 0)
	defer cancel()

	_, err := e.Execute(ctx, stepBin)
	if err == nil {
		t.Fatal("expected timeout error")
	}
}

func TestStepcaExecutorEnvSet(t *testing.T) {
	stepBin := fakeStepBinary(t, `echo "STEPPATH=$STEPPATH"`)
	defer os.Remove(stepBin)

	e := NewStepcaExecutor(stepBin)
	result, err := e.Execute(context.Background(), stepBin)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !strings.Contains(result, "/home/scott/.step") {
		t.Errorf("expected STEPPATH in output: %q", result)
	}
}

func TestNewStepcaExecutorDefault(t *testing.T) {
	e := NewStepcaExecutor("")
	if e.stepPath != "step" {
		t.Errorf("default stepPath should be 'step', got %q", e.stepPath)
	}
}

func TestExpandPath(t *testing.T) {
	tests := []struct {
		input, want string
	}{
		{"~/foo", "/home/scott/foo"},
		{"/abs/path", "/abs/path"},
		{"rel/path", "rel/path"},
	}
	for _, tt := range tests {
		got := expandPath(tt.input)
		if got != tt.want {
			t.Errorf("expandPath(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}
