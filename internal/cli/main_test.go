package cli

import (
	"runtime"
	"strings"
	"testing"
)

func TestRootCommandAndVersion(t *testing.T) {
	prepareCommandTest(t)
	stdout, stderr, err := executeForecastCommand(t, "version")
	if err != nil {
		t.Fatalf("version command error = %v; stderr=%q", err, stderr)
	}
	for _, want := range []string{"Version: dev", "Commit: none", "Build Time: unknown", "Go Version: " + runtime.Version(), "Platform: " + runtime.GOOS + "/" + runtime.GOARCH} {
		if !strings.Contains(stdout, want) {
			t.Errorf("version output %q does not contain %q", stdout, want)
		}
	}

	cmd := newRootCommand()
	for _, name := range []string{"version", "config", "scan", "watch", "render"} {
		found, _, err := cmd.Find([]string{name})
		if err != nil || found == nil {
			t.Errorf("root command does not register %q", name)
		}
	}
}

func TestRunExitStatusAndErrorOutput(t *testing.T) {
	prepareCommandTest(t)
	oldVersion, oldCommit, oldBuildTime := version, commit, buildTime
	version, commit, buildTime = "test-version", "abc123", "built-at-test"
	t.Cleanup(func() { version, commit, buildTime = oldVersion, oldCommit, oldBuildTime })

	code, stdout, stderr := runWithOSArgs(t, "version")
	if code != 0 {
		t.Fatalf("run(version) code = %d, want 0; stderr=%q", code, stderr)
	}
	if !strings.Contains(stdout, "Version: test-version") || stderr != "" {
		t.Errorf("run(version) output = (%q, %q), want version output and empty stderr", stdout, stderr)
	}

	code, stdout, stderr = runWithOSArgs(t, "unknown-command")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "unknown command") {
		t.Errorf("run(unknown command) = (%d, %q, %q), want (1, empty stdout, unknown-command error)", code, stdout, stderr)
	}
}
