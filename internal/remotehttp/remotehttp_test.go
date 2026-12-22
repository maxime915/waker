package remotehttp

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestBuildUrl(t *testing.T) {
	cases := []struct{ host, target, want string }{
		{"localhost:9009", "", "http://localhost:9009/wake"},
		{"http://localhost:9009", "", "http://localhost:9009/wake"},
		{"https://example.com", "", "https://example.com/wake"},
		{"localhost:9009", "00:a0:c9:14:c8:29", "http://localhost:9009/wake/00:a0:c9:14:c8:29"},
		{"localhost:9009", "00-A0-C9-14-C8-29", "http://localhost:9009/wake/00:a0:c9:14:c8:29"},
	}
	for _, c := range cases {
		got, err := buildUrl(c.host, c.target)
		assert.NoError(t, err)
		assert.Equal(t, c.want, got)
	}

	_, err := buildUrl("localhost:9009", "not-a-mac")
	assert.Error(t, err)
}
