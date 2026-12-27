package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestMain runs waker itself in the processes started by TestCommandLine
func TestMain(m *testing.M) {
	if len(os.Getenv("RUN_WAKER")) > 0 {
		main()
		return
	}
	os.Exit(m.Run())
}

func TestCommandLine(t *testing.T) {
	// answers with the requested path, which waker prints
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, r.URL.Path)
	}))
	defer server.Close()

	writeConfig := func(path, mac string) {
		content := fmt.Sprintf(`{"server": %q, "targets": {"dtop3": %q}}`, server.URL, mac)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	}
	home := t.TempDir()
	// user config directory on Linux and Windows, and on macOS
	for _, dir := range []string{home, filepath.Join(home, "Library", "Application Support")} {
		writeConfig(filepath.Join(dir, "waker", "config.json"), "00:a0:c9:14:c8:29")
	}
	other := filepath.Join(home, "other.json")
	writeConfig(other, "00:a0:c9:14:c8:30")

	cases := []struct {
		args []string
		want string // first line of the output
	}{
		{[]string{"-t", "dtop3"}, "/wake/00:a0:c9:14:c8:29"},
		{[]string{"remote-http", "-t", "dtop3"}, "/wake/00:a0:c9:14:c8:29"},
		{[]string{"--config", other, "-t", "dtop3"}, "/wake/00:a0:c9:14:c8:30"},
		{[]string{"--config", other, "remote-http", "-t", "dtop3"}, "/wake/00:a0:c9:14:c8:30"},
		{[]string{"remote-http"}, "/wake"},
		{[]string{"remote-http", "-n", server.URL, "-t", ""}, "/wake"},
		{[]string{"-t", "dtop3", "remote-http"}, "--target must be given after remote-http."},

		// an empty value is not a missing option
		{[]string{"remote-http", "-n", ""}, "empty --hostname given"},
		{[]string{"remote-http", "-n", "", "-t", "dtop3"}, "empty --hostname given"},
		{[]string{"remote-http", "-t", ""}, "empty --target given"},
		{[]string{"--config", "", "-t", "dtop3"}, "empty --config given"},
		{[]string{"-t", ""}, "empty --target given"},
		{[]string{"-t", "", "remote-http"}, "empty --target given"},
		{[]string{"-t", "", "remote-http", "-n", server.URL}, "empty --target given"},
	}
	for _, c := range cases {
		cmd := exec.Command(os.Args[0], c.args...)
		cmd.Env = append(os.Environ(), "RUN_WAKER=1", "HOME="+home, "XDG_CONFIG_HOME="+home, "AppData="+home,
			"GORACE=atexit_sleep_ms=0") // the race detector sleeps for 1 s otherwise
		output, err := cmd.CombinedOutput()
		assert.Equal(t, c.want, strings.SplitN(string(output), "\n", 2)[0], "%q", c.args)
		assert.Equal(t, strings.HasPrefix(c.want, "/wake"), err == nil, "%q", c.args)
	}
}
