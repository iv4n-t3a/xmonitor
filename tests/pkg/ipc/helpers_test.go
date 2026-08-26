package ipc_test

import (
	"path/filepath"
	"testing"

	"github.com/iv4n-t3a/xmonitor/pkg/ipc"
	"github.com/stretchr/testify/require"
)

func newSocketPath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "xmonitor_test.sock")
}

// newConsumer starts a consumer on a fresh socket and registers its cleanup.
func newConsumer(t *testing.T) (*ipc.Consumer, string) {
	t.Helper()
	path := newSocketPath(t)

	c, err := ipc.Listen(path)
	require.NoError(t, err)
	t.Cleanup(func() { c.Close() })

	return c, path
}

// newProducer connects a producer to the consumer's socket and registers its
// cleanup.
func newProducer(t *testing.T, path string) *ipc.Producer {
	t.Helper()

	p, err := ipc.Dial(path)
	require.NoError(t, err)
	t.Cleanup(func() { p.Close() })

	return p
}

// toStrings converts drained byte frames to strings.
func toStrings(msgs [][]byte) []string {
	out := make([]string, len(msgs))
	for i, m := range msgs {
		out[i] = string(m)
	}
	return out
}
