package instancelock

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestOwnershipAcrossProcesses(t *testing.T) {
	root := t.TempDir()
	held, err := Acquire(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestLockChild$")
	cmd.Env = append(os.Environ(), "KB_LOCK_TEST_DIR="+root)
	if raw, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(string(raw), err)
	}
	if err := held.Close(); err != nil {
		t.Fatal(err)
	}
	again, err := Acquire(t.Context(), root)
	if err != nil {
		t.Fatal("closed lock remained owned", err)
	}
	if err := again.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestLockChild(t *testing.T) {
	root := os.Getenv("KB_LOCK_TEST_DIR")
	if root == "" {
		return
	}
	if os.Getenv("KB_LOCK_TEST_HOLD") == "1" {
		held, err := Acquire(t.Context(), root)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = held.Close() }()
		if _, err := fmt.Fprintln(os.Stdout, "owned"); err != nil {
			t.Fatal(err)
		}
		<-t.Context().Done()
		return
	}
	lock, err := Acquire(t.Context(), root)
	if lock != nil {
		_ = lock.Close()
	}
	if !errors.Is(err, ErrBusy) {
		t.Fatal("second process acquired ownership", err)
	}
}

func TestCanceledOwnershipDoesNotCreateDirectory(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	root := t.TempDir() + "/absent"
	if _, err := Acquire(ctx, root); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := os.Lstat(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("canceled acquisition created files")
	}
}

func TestOwnershipReleasedAfterProcessDeath(t *testing.T) {
	root := t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestLockChild$")
	cmd.Env = append(os.Environ(), "KB_LOCK_TEST_DIR="+root, "KB_LOCK_TEST_HOLD=1")
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill() }()
	if line, err := bufio.NewReader(output).ReadString('\n'); err != nil || line != "owned\n" {
		t.Fatal("child failed ownership", err)
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
	held, err := Acquire(t.Context(), root)
	if err != nil {
		t.Fatal("dead process retained ownership", err)
	}
	if err := held.Close(); err != nil {
		t.Fatal(err)
	}
}
