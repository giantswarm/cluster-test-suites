package suite

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunCrustGather(t *testing.T) {
	const (
		partial     = `echo "WARN Deadline reached. Writing the partial archive."; exit 1`
		writeFailed = `echo "WARN Deadline reached. Writing the partial archive."; echo "ERROR Failed to write the archive" >&2; exit 1`
		broken      = `echo "ERROR no connection" >&2; exit 1`
		success     = `exit 0`
	)

	tests := []struct {
		name     string
		attempts []string
		want     string
		wantRuns int
	}{
		{name: "first attempt succeeds", attempts: []string{success}, want: "ok", wantRuns: 1},
		{name: "full archive after a partial one", attempts: []string{partial, success}, want: "ok", wantRuns: 2},
		{name: "partial archive is kept", attempts: []string{partial, partial, partial}, want: "partial", wantRuns: 3},
		{name: "partial archive is kept when later attempts push nothing", attempts: []string{partial, broken, broken}, want: "partial", wantRuns: 3},
		{name: "nothing pushed, fallback without pod logs", attempts: []string{broken, broken, broken, success}, want: "degraded", wantRuns: 4},
		{name: "partial archive could not be written", attempts: []string{writeFailed, writeFailed, writeFailed, success}, want: "degraded", wantRuns: 4},
		{name: "everything fails", attempts: []string{broken, broken, broken, broken}, want: "failed", wantRuns: 4},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// A fake crust-gather that records its arguments and runs the script of the attempt.
			dir := t.TempDir()
			runs := filepath.Join(dir, "runs")
			script := "#!/bin/sh\necho \"$@\" >> " + runs + "\ncase $(wc -l < " + runs + " | tr -d ' ') in\n"
			for i, attempt := range tc.attempts {
				script += string(rune('1'+i)) + ") " + attempt + " ;;\n"
			}
			script += "esac\nexit 1\n"
			if err := os.WriteFile(filepath.Join(dir, "crust-gather"), []byte(script), 0o700); err != nil { // #nosec G306 -- has to be executable
				t.Fatal(err)
			}
			t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

			if got := runCrustGather("WC", "kubeconfig", "registry/snapshots:tag", "", "", false); got != tc.want {
				t.Errorf("runCrustGather() = %q, want %q", got, tc.want)
			}

			content, err := os.ReadFile(runs) // #nosec G304 -- path inside the test's temp dir
			if err != nil {
				t.Fatal(err)
			}
			lines := strings.Split(strings.TrimSpace(string(content)), "\n")
			if len(lines) != tc.wantRuns {
				t.Fatalf("crust-gather ran %d times, want %d", len(lines), tc.wantRuns)
			}
			for i, line := range lines {
				if got, want := strings.Contains(line, "--skip-logs-collection"), i == 3; got != want {
					t.Errorf("run %d: --skip-logs-collection = %v, want %v", i+1, got, want)
				}
			}
		})
	}
}
