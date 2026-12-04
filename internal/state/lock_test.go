package state

import (
	"bufio"
	"errors"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

const lockHolderEnv = "SQUADRN_TEST_LOCK_HOLDER"

// TestLock_SecondProcessGetsStateLocked is the M1 acceptance check: while another process
// holds the lock, a second one gives up after its wait with state.locked (exit code 1).
func TestLock_SecondProcessGetsStateLocked(t *testing.T) {
	dir := t.TempDir()
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestHelperLockHolder$")
	cmd.Env = append(os.Environ(), lockHolderEnv+"="+dir)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = stdin.Close()
		_ = cmd.Wait()
	})
	if line, err := bufio.NewReader(stdout).ReadString('\n'); err != nil || line != "locked\n" {
		t.Fatalf("lock holder did not report the lock: %q, %v", line, err)
	}

	start := time.Now()
	release, err := Lock(dir, 300*time.Millisecond)

	if err == nil {
		release()
		t.Fatal("Lock succeeded while another process holds it")
	}
	var me *msg.Error
	if !errors.As(err, &me) || me.Code != "state.locked" {
		t.Fatalf("Lock() error = %v, want state.locked", err)
	}
	if msg.ExitCode(me.Code) != 1 {
		t.Fatalf("exit code = %d, want 1", msg.ExitCode(me.Code))
	}
	if waited := time.Since(start); waited < 300*time.Millisecond {
		t.Fatalf("gave up after %v, before the wait elapsed", waited)
	}
}

// TestHelperLockHolder runs only as the child of TestLock_SecondProcessGetsStateLocked.
func TestHelperLockHolder(t *testing.T) {
	dir := os.Getenv(lockHolderEnv)
	if dir == "" {
		t.Skip("helper process")
	}
	release, err := Lock(dir, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if _, err := os.Stdout.WriteString("locked\n"); err != nil {
		t.Fatal(err)
	}
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n') // hold until the parent closes stdin
}

func TestLock_WaitsForRelease(t *testing.T) {
	dir := t.TempDir()
	release, err := Lock(dir, 0)
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(100*time.Millisecond, release)

	again, err := Lock(dir, 5*time.Second)
	if err != nil {
		t.Fatalf("Lock() after release = %v", err)
	}
	again()
}

func TestLock_CreatesPrivateStateDir(t *testing.T) {
	dir := t.TempDir() + "/state"
	release, err := Lock(dir, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if mode := stat(t, dir).Mode().Perm(); mode != 0o700 {
		t.Fatalf("state dir mode = %v, want 0700", mode)
	}
}
