package remote_http

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildUrl(t *testing.T) {
	cases := []struct{ host, target, want string }{
		{"localhost:9009", "", "http://localhost:9009/wake"},
		{"http://localhost:9009", "", "http://localhost:9009/wake"},
		{"https://example.com", "", "https://example.com/wake"},
		{"localhost:9009", "00:a0:c9:14:c8:29", "http://localhost:9009/wake/00:a0:c9:14:c8:29"},
	}
	for _, c := range cases {
		got, err := buildUrl(c.host, c.target)
		assert.NoError(t, err)
		assert.Equal(t, c.want, got)
	}

	_, err := buildUrl("localhost:9009", "not-a-mac")
	assert.Error(t, err)
}

func writeConfig(t *testing.T, path, content string) {
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
}

func TestApplyConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	writeConfig(t, path, `{"server": "localhost:9009", "targets": {"dtop3": "00:a0:c9:14:c8:29"}}`)

	cases := []struct{ given, want VerbArguments }{
		{VerbArguments{"", "dtop3"}, VerbArguments{"localhost:9009", "00:a0:c9:14:c8:29"}},
		{VerbArguments{"", "00:a0:c9:14:c8:30"}, VerbArguments{"localhost:9009", "00:a0:c9:14:c8:30"}},
		{VerbArguments{"", ""}, VerbArguments{"localhost:9009", ""}},
		{VerbArguments{"example.com", "dtop3"}, VerbArguments{"example.com", "00:a0:c9:14:c8:29"}},
	}
	for _, c := range cases {
		va := c.given
		assert.NoError(t, va.applyConfig(path))
		assert.Equal(t, c.want, va)
	}
}

func TestConfigNotNeeded(t *testing.T) {
	for _, target := range []string{"", "00:a0:c9:14:c8:29"} {
		va := VerbArguments{"localhost:9009", target}
		assert.NoError(t, va.applyConfig("missing.json"))
		assert.Equal(t, VerbArguments{"localhost:9009", target}, va)
	}
}

func TestConfigErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")

	// a file given by the user must exist
	va := VerbArguments{Target: "dtop3"}
	assert.ErrorIs(t, va.applyConfig(path), os.ErrNotExist)

	cases := []struct{ content, want string }{
		{`{"targets": {"dtop3": "00:a0:c9:14:c8:29"}}`, "no server address"},
		{`{"server": "localhost:9009", "targets": {"dtop4": "00:a0:c9:14:c8:29"}}`, `unknown target "dtop3"`},
		{`{"server": "localhost:9009", "targets": {"dtop3": ""}}`, `unknown target "dtop3"`},
		{`{"server": "localhost:9009",}`, "invalid character"},
	}
	for _, c := range cases {
		writeConfig(t, path, c.content)
		va := VerbArguments{Target: "dtop3"}
		err := va.applyConfig(path)
		require.Error(t, err)
		assert.Contains(t, err.Error(), c.want)
		assert.Contains(t, err.Error(), path)
	}
}

func TestDefaultConfig(t *testing.T) {
	// use a temporary user config directory on every OS
	home := t.TempDir()
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		defer os.Setenv(name, os.Getenv(name))
		require.NoError(t, os.Setenv(name, home))
	}
	dir, err := os.UserConfigDir()
	require.NoError(t, err)
	path := filepath.Join(dir, "waker", "config.json")

	// the default file may be missing
	va := VerbArguments{Target: "dtop3"}
	err = va.applyConfig("")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no server address")
	assert.Contains(t, err.Error(), path)

	writeConfig(t, path, `{"server": "localhost:9009", "targets": {"dtop3": "00:a0:c9:14:c8:29"}}`)
	require.NoError(t, va.applyConfig(""))
	assert.Equal(t, VerbArguments{"localhost:9009", "00:a0:c9:14:c8:29"}, va)
}
