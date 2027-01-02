package main

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// testBin is the ttouch binary built once for the whole test run.
var testBin string

func TestMain(m *testing.M) {
	tmp, err := os.MkdirTemp("", "ttouch-test-*")
	if err != nil {
		panic(err)
	}

	testBin = filepath.Join(tmp, "ttouch")
	if runtime.GOOS == "windows" {
		testBin += ".exe"
	}

	build := exec.Command("go", "build", "-o", testBin, ".")
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		os.RemoveAll(tmp)
		panic("failed to build ttouch: " + err.Error())
	}

	code := m.Run()
	os.RemoveAll(tmp)
	os.Exit(code)
}

type runResult struct {
	stdout string
	stderr string
	code   int
}

func runTTouch(t *testing.T, dir string, args ...string) runResult {
	t.Helper()

	cmd := exec.Command(testBin, args...)
	cmd.Dir = dir

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	code := 0
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("running ttouch %v: %v", args, err)
		}
		code = exitErr.ExitCode()
	}

	return runResult{
		stdout: stdout.String(),
		stderr: stderr.String(),
		code:   code,
	}
}

// The built-in shell template is static, which makes it handy for
// asserting on exact output.
const shTemplate = "#!/bin/sh\n\nset -e\n\n"

func TestStdoutFlag(t *testing.T) {
	t.Run("writes the template to stdout without creating the file", func(t *testing.T) {
		dir := t.TempDir()

		res := runTTouch(t, dir, "-c", "script.sh")
		if res.code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr: %q)", res.code, res.stderr)
		}
		if res.stdout != shTemplate {
			t.Errorf("stdout = %q, want %q", res.stdout, shTemplate)
		}
		if res.stderr != "" {
			t.Errorf("stderr = %q, want empty", res.stderr)
		}

		if _, err := os.Stat(filepath.Join(dir, "script.sh")); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("script.sh should not have been created (stat err: %v)", err)
		}
	})

	t.Run("ignores an existing file and leaves it untouched", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "script.sh")

		const existing = "original contents\n"
		if err := os.WriteFile(target, []byte(existing), 0644); err != nil {
			t.Fatal(err)
		}

		// Neither -f nor a missing file is required: -c never writes.
		res := runTTouch(t, dir, "-c", "script.sh")
		if res.code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr: %q)", res.code, res.stderr)
		}
		if res.stdout != shTemplate {
			t.Errorf("stdout = %q, want %q", res.stdout, shTemplate)
		}
		if res.stderr != "" {
			t.Errorf("stderr = %q, want empty", res.stderr)
		}

		got, err := os.ReadFile(target)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != existing {
			t.Errorf("script.sh = %q, want %q", string(got), existing)
		}
	})

	t.Run("prints nothing and creates nothing when no template matches", func(t *testing.T) {
		dir := t.TempDir()

		res := runTTouch(t, dir, "-c", "data.unknownext")
		if res.code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr: %q)", res.code, res.stderr)
		}
		if res.stdout != "" {
			t.Errorf("stdout = %q, want empty", res.stdout)
		}
		if res.stderr != "" {
			t.Errorf("stderr = %q, want empty", res.stderr)
		}

		if _, err := os.Stat(filepath.Join(dir, "data.unknownext")); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("data.unknownext should not have been created (stat err: %v)", err)
		}
	})

	t.Run("rejects multiple files", func(t *testing.T) {
		dir := t.TempDir()

		res := runTTouch(t, dir, "-c", "one.sh", "two.go")
		if res.code != 1 {
			t.Fatalf("exit code = %d, want 1", res.code)
		}
		if res.stdout != "" {
			t.Errorf("stdout = %q, want empty", res.stdout)
		}
		if !strings.Contains(res.stderr, "-c") {
			t.Errorf("stderr = %q, want it to mention the -c flag", res.stderr)
		}

		for _, name := range []string{"one.sh", "two.go"} {
			if _, err := os.Stat(filepath.Join(dir, name)); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("%s should not have been created (stat err: %v)", name, err)
			}
		}
	})

	t.Run("exposes Stdout to templates", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("project-local .ttouch templates are not discovered on Windows")
		}

		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, ".ttouch"), 0755); err != nil {
			t.Fatal(err)
		}
		tpl := `VM.Flags.Stdout ? "stdout-mode\n" : "file-mode\n";`
		if err := os.WriteFile(filepath.Join(dir, ".ttouch", "txt.js"), []byte(tpl), 0644); err != nil {
			t.Fatal(err)
		}

		res := runTTouch(t, dir, "-c", "note.txt")
		if res.code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr: %q)", res.code, res.stderr)
		}
		if res.stdout != "stdout-mode\n" {
			t.Errorf("stdout = %q, want %q", res.stdout, "stdout-mode\n")
		}
	})
}

func TestFileModeUnchanged(t *testing.T) {
	dir := t.TempDir()

	res := runTTouch(t, dir, "script.sh")
	if res.code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %q)", res.code, res.stderr)
	}
	if res.stdout != "" {
		t.Errorf("stdout = %q, want empty", res.stdout)
	}

	got, err := os.ReadFile(filepath.Join(dir, "script.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != shTemplate {
		t.Errorf("script.sh = %q, want %q", string(got), shTemplate)
	}
}
