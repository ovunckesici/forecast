package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func prepareCommandTest(t *testing.T) string {
	t.Helper()
	previous := make(map[string]string)
	for _, entry := range os.Environ() {
		key, _, ok := strings.Cut(entry, "=")
		if ok && strings.HasPrefix(key, "FORECAST_") {
			value, _ := os.LookupEnv(key)
			previous[key] = value
			if err := os.Unsetenv(key); err != nil {
				t.Fatalf("Unsetenv(%q) error = %v", key, err)
			}
		}
	}
	t.Cleanup(func() {
		for key, value := range previous {
			_ = os.Setenv(key, value)
		}
	})
	dir := t.TempDir()
	t.Chdir(dir)
	return dir
}

func executeForecastCommand(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	cmd := newRootCommand()
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return stdout.String(), stderr.String(), err
}

func commandFixturePath(t *testing.T, name string) string {
	t.Helper()
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller() could not locate command test helper")
	}
	return filepath.Join(filepath.Dir(source), "..", "..", "internal", "decoder", "netcdf", "testdata", name)
}

type testErrorWriter struct {
	err error
}

func (w testErrorWriter) Write([]byte) (int, error) {
	return 0, w.err
}

func newWatchOptionsCommand(opts *watchOptions) *cobra.Command {
	cmd := &cobra.Command{}
	flags := cmd.Flags()
	flags.StringVarP(&opts.Directory, "directory", "d", "", "")
	flags.DurationVarP(&opts.Interval, "interval", "i", 0, "")
	flags.DurationVar(&opts.StabilityInterval, "stability-interval", 0, "")
	flags.IntVar(&opts.StableChecks, "stable-checks", 0, "")
	flags.BoolVarP(&opts.Recursive, "recursive", "r", true, "")
	return cmd
}

func useWatchFlags(t *testing.T, opts *watchOptions, args ...string) *cobra.Command {
	t.Helper()
	cmd := newWatchOptionsCommand(opts)
	if err := cmd.Flags().Parse(args); err != nil {
		t.Fatalf("parse watch flags: %v", err)
	}
	return cmd
}

func runWithOSArgs(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	oldArgs, oldStdout, oldStderr := os.Args, os.Stdout, os.Stderr
	stdoutReader, stdoutWriter, err := os.Pipe()
	if err != nil {
		t.Fatalf("create stdout pipe: %v", err)
	}
	stderrReader, stderrWriter, err := os.Pipe()
	if err != nil {
		stdoutReader.Close()
		stdoutWriter.Close()
		t.Fatalf("create stderr pipe: %v", err)
	}
	os.Args = append([]string{"forecastctl"}, args...)
	os.Stdout, os.Stderr = stdoutWriter, stderrWriter
	code := Run()
	_ = stdoutWriter.Close()
	_ = stderrWriter.Close()
	os.Args, os.Stdout, os.Stderr = oldArgs, oldStdout, oldStderr
	stdout, readErr := readPipe(stdoutReader)
	if readErr != nil {
		t.Fatalf("read captured stdout: %v", readErr)
	}
	stderr, readErr := readPipe(stderrReader)
	if readErr != nil {
		t.Fatalf("read captured stderr: %v", readErr)
	}
	return code, stdout, stderr
}

func readPipe(file *os.File) (string, error) {
	defer file.Close()
	var output bytes.Buffer
	_, err := output.ReadFrom(file)
	return output.String(), err
}
