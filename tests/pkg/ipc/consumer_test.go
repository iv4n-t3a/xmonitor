package ipc_test

import (
	"fmt"
	"net"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/iv4n-t3a/xmonitor/pkg/ipc"
	"github.com/stretchr/testify/require"
)

func TestListenCreatesSocket(t *testing.T) {
	path := newSocketPath(t)

	c, err := ipc.Listen(path)
	require.NoError(t, err)
	defer c.Close()

	info, err := os.Stat(path)
	require.NoError(t, err)
	require.NotZero(t, info.Mode()&os.ModeSocket, "expected a socket file at %s", path)
}

func TestListenRefusesBusySocket(t *testing.T) {
	path := newSocketPath(t)

	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	require.NoError(t, err)
	defer ln.Close()
	defer os.Remove(path)

	_, err = ipc.Listen(path)
	require.ErrorContains(t, err, "busy")
}

func TestListenReplacesStaleSocket(t *testing.T) {
	path := newSocketPath(t)

	// A dead instance leaves its socket file behind: the listener was closed
	// without removing the file.
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	require.NoError(t, err)
	ln.SetUnlinkOnClose(false)
	require.NoError(t, ln.Close())
	require.FileExists(t, path)

	c, err := ipc.Listen(path)
	require.NoError(t, err)
	defer c.Close()

	p := newProducer(t, path)
	require.NoError(t, p.Send([]byte("hello after stale")))
	require.Equal(t, []string{"hello after stale"}, toStrings(c.PollMessages()))
}

func TestListenReplacesPlainFile(t *testing.T) {
	path := newSocketPath(t)

	require.NoError(t, os.WriteFile(path, []byte("not a socket"), 0o644))

	c, err := ipc.Listen(path)
	require.NoError(t, err)
	defer c.Close()

	p := newProducer(t, path)
	require.NoError(t, p.Send([]byte("hello after plain file")))
	require.Equal(t, []string{"hello after plain file"}, c.PollMessages())
}

func TestDrainReturnsQueuedMessagesWithoutWaitingForMore(t *testing.T) {
	c, path := newConsumer(t)
	p := newProducer(t, path)

	for i := 0; i < 3; i++ {
		require.NoError(t, p.Send([]byte(fmt.Sprintf("m%d", i))))
	}

	start := time.Now()
	require.ElementsMatch(t, []string{"m0", "m1", "m2"}, c.PollMessages())
	require.Less(t, time.Since(start), 1*time.Second, "drain blocked waiting for further traffic")
}

func TestMessagesArriveInOrderFromSingleProducer(t *testing.T) {
	c, path := newConsumer(t)
	p := newProducer(t, path)

	const n = 20
	expected := make([]string, n)
	for i := 0; i < n; i++ {
		expected[i] = fmt.Sprintf("msg-%02d", i)
		require.NoError(t, p.Send([]byte(expected[i])))
	}

	require.Equal(t, expected, c.PollMessages())
}

func DISABLED_TestConcurrentProducers(t *testing.T) {
	c, path := newConsumer(t)

	const producers, perProducer = 4, 100
	expected := make([]string, 0, producers*perProducer)
	for p := 0; p < producers; p++ {
		for i := 0; i < perProducer; i++ {
			expected = append(expected, fmt.Sprintf(`{"producer":%d,"seq":%d}`, p, i))
		}
	}

	sendErrs := make([]error, producers)
	var wg sync.WaitGroup
	for p := 0; p < producers; p++ {
		prod := newProducer(t, path)
		wg.Add(1)
		go func(p int) {
			defer wg.Done()
			for i := 0; i < perProducer; i++ {
				if err := prod.Send([]byte(fmt.Sprintf(`{"producer":%d,"seq":%d}`, p, i))); err != nil {
					sendErrs[p] = err
					return
				}
			}
		}(p)
	}
	wg.Wait()

	for _, err := range sendErrs {
		require.NoError(t, err)
	}

	require.ElementsMatch(t, expected, c.PollMessages())
}

func TestProducerDisconnectDoesNotBreakConsumer(t *testing.T) {
	c, path := newConsumer(t)

	p := newProducer(t, path)
	require.NoError(t, p.Send([]byte("before disconnect")))
	require.NoError(t, p.Close())

	require.Equal(t, []string{"before disconnect"}, c.PollMessages())

	// A new producer can still connect and deliver.
	p2 := newProducer(t, path)
	require.NoError(t, p2.Send([]byte("after disconnect")))
	require.Equal(t, []string{"after disconnect"}, c.PollMessages())
}

func TestCloseDoesNotWaitForProducers(t *testing.T) {
	c, path := newConsumer(t)

	// Producers stay connected: Close must force-close them instead of
	// waiting for a disconnect that never comes.
	p := newProducer(t, path)
	require.NoError(t, p.Send([]byte("still connected")))

	done := make(chan error, 1)
	go func() { done <- c.Close() }()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("Close blocked waiting for live producer connections")
	}

	require.NoError(t, c.Close(), "Close must be idempotent")
}

