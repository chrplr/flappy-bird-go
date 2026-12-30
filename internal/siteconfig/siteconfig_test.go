package siteconfig

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/chrplr/goxpyriment/config"
)

func TestRootDir(t *testing.T) {
	cwd := filepath.FromSlash("/home/u")
	r := filepath.FromSlash("/r")
	for _, tc := range []struct{ flagDir, exe, want string }{
		{"", filepath.Join(r, "bin", "MEG-left-right"), r},
		{"", filepath.Join(r, "bin", "MEG-left-right.exe"), r},
		// macOS bundle downloaded by dbp-meg-download
		{"", filepath.Join(r, "bin", "MEG-left-right.app", "Contents", "MacOS", "MEG-left-right"), r},
		// a bundle outside bin/
		{"", filepath.Join(r, "MEG-left-right.app", "Contents", "MacOS", "MEG-left-right"), cwd},
		// go run
		{"", filepath.FromSlash("/tmp/go-build123/b001/exe/MEG-left-right"), cwd},
		{"", "", cwd},
		// -dir wins
		{"repo", filepath.Join(r, "bin", "MEG-left-right"), filepath.Join(cwd, "repo")},
		{r + string(filepath.Separator), "", r},
	} {
		if got := RootDir(tc.flagDir, tc.exe, cwd); got != tc.want {
			t.Errorf("RootDir(%q, %q, %q) = %q; want %q", tc.flagDir, tc.exe, cwd, got, tc.want)
		}
	}
}

func TestPath(t *testing.T) {
	root := t.TempDir()
	site := filepath.Join(root, FileName)
	other := filepath.FromSlash("/elsewhere/lab.toml")

	// t.Setenv restores the variable at the end; unset it for the cases
	// without it
	t.Setenv(EnvVar, "")
	os.Unsetenv(EnvVar)
	if got := Path(root); got != "" {
		t.Errorf("no site file: Path = %q, want \"\"", got)
	}
	if err := os.WriteFile(site, []byte("d = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := Path(root); got != site {
		t.Errorf("site file: Path = %q, want %q", got, site)
	}

	// the environment variable wins, even if the file is missing or the
	// variable empty
	os.Setenv(EnvVar, other)
	if got := Path(root); got != other {
		t.Errorf("%s=%s: Path = %q, want %q", EnvVar, other, got, other)
	}
	os.Setenv(EnvVar, "")
	if got := Path(root); got != "" {
		t.Errorf("%s=\"\": Path = %q, want \"\"", EnvVar, got)
	}
}

// site.example.toml, with every setting uncommented, is a valid site file.
func TestExample(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "site.example.toml"))
	if err != nil {
		t.Fatal(err)
	}
	setting := regexp.MustCompile(`^# (\[[\w-]+\]|[\w-]+ = .+)$`)
	var lines []string
	for _, line := range strings.Split(string(b), "\n") {
		if m := setting.FindStringSubmatch(line); m != nil {
			lines = append(lines, m[1])
		}
	}
	path := filepath.Join(t.TempDir(), FileName)
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, prog := range []string{"", "flappy-bird"} {
		settings, err := config.Load(path, prog)
		if err != nil {
			t.Fatalf("%s: %v", prog, err)
		}
		if len(settings) < 10 {
			t.Errorf("%s: only %d settings: %v", prog, len(settings), settings)
		}
	}
}
