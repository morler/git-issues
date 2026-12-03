package cmd

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestVersionCmdDefaultsToDev(t *testing.T) {
	r := newCLIRepo(t)

	stdout, stderr, err := r.run(t, "version")
	if err != nil {
		t.Fatalf("version: %v (stderr: %q)", err, stderr)
	}
	wantContains(t, "stdout", stdout, "issues dev")
	wantContains(t, "stdout", stdout, "Go:       go")
	if stderr != "" {
		t.Errorf("unexpected stderr: %s", stderr)
	}
}

func TestVersionCmdJSONFieldsAreStable(t *testing.T) {
	r := newCLIRepo(t)

	stdout, stderr, err := r.run(t, "version", "--format", "json")
	if err != nil {
		t.Fatalf("version --format json: %v (stderr: %q)", err, stderr)
	}

	var info buildInfo
	if err := json.Unmarshal([]byte(stdout), &info); err != nil {
		t.Fatalf("decode version json: %v: %s", err, stdout)
	}
	if info.Version == "" || info.GoVersion == "" {
		t.Errorf("info = %+v, want version and go_version set", info)
	}
	for _, field := range []string{"\"version\"", "\"commit\"", "\"go_version\"", "\"modified\""} {
		wantContains(t, "stdout", stdout, field)
	}
	if strings.Contains(stdout, "null") {
		t.Errorf("stdout = %q, want no null values", stdout)
	}
}

func TestVersionCmdInvalidFormat(t *testing.T) {
	r := newCLIRepo(t)

	_, _, err := r.run(t, "version", "--format", "yaml")
	if err == nil {
		t.Fatal("version --format yaml returned nil, want error")
	}
	wantContains(t, "error", err.Error(), "invalid format")
}

func TestVersionCmdRejectsArgs(t *testing.T) {
	r := newCLIRepo(t)

	if _, _, err := r.run(t, "version", "extra"); err == nil {
		t.Fatal("version with a positional argument returned nil, want error")
	}
}

func TestVersionCmdInjectedByLdflags(t *testing.T) {
	// The Makefile injects cmd.version/cmd.commit with -X. Tests cannot relink
	// the running binary, so they assert the variables are reachable and unused
	// defaults stay non-empty, which is what a silent -X miss would break.
	if version == "" || commit == "" {
		t.Fatalf("version = %q, commit = %q, want both set", version, commit)
	}
}

func TestVersionCmdRootVersionFlagIsWired(t *testing.T) {
	// Cobra only registers --version when rootCmd.Version is non-empty. Without
	// this the flag is rejected as unknown even though the subcommand works.
	if rootCmd.Version == "" {
		t.Fatal("rootCmd.Version is empty, want the linked version")
	}
	if !strings.Contains(rootCmd.Version, version) {
		t.Errorf("rootCmd.Version = %q, want it to carry %q", rootCmd.Version, version)
	}
}

func TestVersionCmdRootVersionFlag(t *testing.T) {
	r := newCLIRepo(t)

	stdout, stderr, err := r.run(t, "--version")
	if err != nil {
		t.Fatalf("--version: %v (stderr: %q)", err, stderr)
	}
	wantContains(t, "stdout", stdout, version)

	stdout, _, err = r.run(t, "-v")
	if err != nil {
		t.Fatalf("-v: %v", err)
	}
	wantContains(t, "stdout", stdout, version)
}

func TestVersionCmdCommitIsOnlyAppendedWhenInjected(t *testing.T) {
	// A plain build keeps version=dev and commit=none, so --version must not
	// sprout a "(none)" suffix that looks like a real commit.
	if commit == "none" && strings.Contains(rootCmd.Version, "(none)") {
		t.Errorf("rootCmd.Version = %q, want no (none) suffix", rootCmd.Version)
	}
	if commit != "none" && !strings.Contains(rootCmd.Version, commit) {
		t.Errorf("rootCmd.Version = %q, want it to carry %q", rootCmd.Version, commit)
	}
}
