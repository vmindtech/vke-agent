package utils

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// useInstallScript replaces the installer download with a stand-in for the duration of a test.
func useInstallScript(t *testing.T, script string) {
	t.Helper()
	prev := rke2InstallScript
	rke2InstallScript = script
	t.Cleanup(func() { rke2InstallScript = prev })
}

func envValue(env []string, name string) (string, bool) {
	value, found := "", false
	for _, entry := range env {
		if strings.HasPrefix(entry, name+"=") {
			value, found = strings.TrimPrefix(entry, name+"="), true // the last one wins, as it does for exec
		}
	}
	return value, found
}

// The shell's command line is the same for every node. The version and the node type come from the
// node's user data and travel in the environment.
func TestRKE2InstallCommand_ValuesTravelInTheEnvironment(t *testing.T) {
	cmd := rke2InstallCommand("v1.37.1+rke2r1", "agent")

	if got, want := strings.Join(cmd.Args, "\x00"), "sh\x00-c\x00curl -sfL https://get.rke2.io | sh -"; got != want {
		t.Fatalf("command line = %q, want %q", got, want)
	}
	if got, ok := envValue(cmd.Env, "INSTALL_RKE2_VERSION"); !ok || got != "v1.37.1+rke2r1" {
		t.Fatalf("INSTALL_RKE2_VERSION = %q (set: %v)", got, ok)
	}
	if got, ok := envValue(cmd.Env, "INSTALL_RKE2_TYPE"); !ok || got != "agent" {
		t.Fatalf("INSTALL_RKE2_TYPE = %q (set: %v)", got, ok)
	}
}

// Whatever the version holds, the shell reads it as the value of a variable and never as a command.
func TestRKE2InstallCommand_AHostileVersionIsOnlyAValue(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "injected")
	useInstallScript(t, `printf '%s|%s' "$INSTALL_RKE2_VERSION" "$INSTALL_RKE2_TYPE"`)

	for _, version := range []string{
		"v1.37.1+rke2r1;touch " + marker + ";:",
		"$(touch " + marker + ")",
		"`touch " + marker + "`",
		"v1 && touch " + marker,
		"v1 | touch " + marker,
		"v1\ntouch " + marker,
		"v1' ; touch " + marker + " ; '",
	} {
		cmd := rke2InstallCommand(version, "server")
		cmd.Dir = t.TempDir() // if this ever breaks, nothing is written into the repository
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("version %q: %v", version, err)
		}
		if got, want := string(out), version+"|server"; got != want {
			t.Fatalf("installer saw %q, want %q", got, want)
		}
		if _, err := os.Stat(marker); !os.IsNotExist(err) {
			t.Fatalf("version %q ran as a command", version)
		}
	}
}

// A version that is not shaped like one is refused before the installer is started.
func TestRKE2Install_RefusesAVersionThatIsNotAVersion(t *testing.T) {
	started := filepath.Join(t.TempDir(), "installer-started")
	useInstallScript(t, "touch "+started)

	for _, version := range []string{
		"v1.37.1+rke2r1;id",
		"v1.37.1+rke2r1 INSTALL_RKE2_CHANNEL=x",
		"$(id)",
		"`id`",
		"v1.37.1\nid",
		"v1.37.1'",
		"-v1.37.1",
		"v1.37.1/..",
		strings.Repeat("1", maxRKE2VersionLen+1),
	} {
		if err := RKE2Install(version, "server"); !errors.Is(err, ErrInvalidRKE2Version) {
			t.Fatalf("version %q: error = %v, want ErrInvalidRKE2Version", version, err)
		}
	}
	if _, err := os.Stat(started); !os.IsNotExist(err) {
		t.Fatal("the installer was started for a refused version")
	}

	for _, version := range []string{"", "v1.37.1+rke2r1", "v1.30.0-rc1+rke2r1", "1.28.3"} {
		if err := os.Remove(started); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if err := RKE2Install(version, "agent"); err != nil {
			t.Fatalf("version %q: %v", version, err)
		}
		if _, err := os.Stat(started); err != nil {
			t.Fatalf("version %q: the installer was not started", version)
		}
	}
}
