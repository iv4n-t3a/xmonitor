package ipc_test

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/iv4n-t3a/xmonitor/pkg/ipc"
	"github.com/stretchr/testify/require"
)

type TestMessage struct {
	Message string
}

func newSocketPath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "xmonitor_test.sock")
}

func newConsumer(t *testing.T) (*ipc.Consumer, string) {
	t.Helper()
	path := newSocketPath(t)

	c, err := ipc.Listen(path)
	require.NoError(t, err)
	t.Cleanup(func() { c.Close() })

	return c, path
}

func newProducer(t *testing.T, path string) *ipc.Producer {
	t.Helper()

	p, err := ipc.Dial(path)
	require.NoError(t, err)
	t.Cleanup(func() { p.Close() })

	return p
}

func newProducerAndConsumer(t *testing.T) (*ipc.Producer, *ipc.Consumer) {
	c, path := newConsumer(t)
	p := newProducer(t, path)
	return p, c
}

func sendTestMessage(t *testing.T, producer *ipc.Producer, message string) {
	require.NoError(t, producer.Send(TestMessage{Message: message}))
	require.NoError(t, producer.Flush())
}

func pollTestMessage(t *testing.T, consumer *ipc.Consumer) string {
	var message TestMessage
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	require.NoError(t, consumer.PollNextMessage(&message, ctx))
	return message.Message
}

func pollTestMessages(t *testing.T, consumer *ipc.Consumer, count int) []string {
	res := make([]string, 0, count)

	for _ = range count {
		res = append(res, pollTestMessage(t, consumer))
	}

	return res
}

func TestSendMessage(t *testing.T) {
	p, c := newProducerAndConsumer(t)
	sendTestMessage(t, p, "hello")
	require.Equal(t, "hello", pollTestMessage(t, c))
}

func TestMultipleMessagesSingleProducer(t *testing.T) {
	p, c := newProducerAndConsumer(t)

	const n = 20
	expected := make([]string, n)
	for i := 0; i < n; i++ {
		expected[i] = fmt.Sprintf("msg-%02d", i)
		sendTestMessage(t, p, expected[i])
	}

	require.Equal(t, expected, pollTestMessages(t, c, n))
}

func TestSendAfterClose(t *testing.T) {
	p, _ := newProducerAndConsumer(t)

	require.NoError(t, p.Close())
	require.Error(t, p.Send(TestMessage{Message: "late frame"}))
	require.NoError(t, p.Close(), "Close must be idempotent")
}

func TestProducerDisconnectDoesNotBreakConsumer(t *testing.T) {
	c, path := newConsumer(t)

	p := newProducer(t, path)
	sendTestMessage(t, p, "before disconnect")
	require.NoError(t, p.Close())

	require.Equal(t, "before disconnect", pollTestMessage(t, c))

	p2 := newProducer(t, path)
	sendTestMessage(t, p2, "after disconnect")
	require.Equal(t, "after disconnect", pollTestMessage(t, c))
}

func TestCloseDoesNotWaitForProducers(t *testing.T) {
	p, c := newProducerAndConsumer(t)

	sendTestMessage(t, p, "still connected")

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

func TestConcurrentProducers(t *testing.T) {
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
				if err := prod.Send(TestMessage{fmt.Sprintf(`{"producer":%d,"seq":%d}`, p, i)}); err != nil {
					sendErrs[p] = err
					return
				}
			}
			if err := prod.Flush(); err != nil {
				sendErrs[p] = err
			}
		}(p)
	}
	wg.Wait()

	for _, err := range sendErrs {
		require.NoError(t, err)
	}

	require.ElementsMatch(t, expected, pollTestMessages(t, c, producers*perProducer))
}

func TestConcurrentSendersShareProducer(t *testing.T) {
	c, path := newConsumer(t)
	prod := newProducer(t, path)

	const senders, perSender = 8, 50
	expected := make([]string, 0, senders*perSender)
	for s := 0; s < senders; s++ {
		for i := 0; i < perSender; i++ {
			expected = append(expected, fmt.Sprintf(`{"sender":%d,"seq":%d}`, s, i))
		}
	}

	sendErrs := make([]error, senders)
	var wg sync.WaitGroup
	for s := 0; s < senders; s++ {
		wg.Add(1)
		go func(s int) {
			defer wg.Done()
			for i := 0; i < perSender; i++ {
				if err := prod.Send(TestMessage{fmt.Sprintf(`{"sender":%d,"seq":%d}`, s, i)}); err != nil {
					sendErrs[s] = err
					return
				}
			}
			if err := prod.Flush(); err != nil {
				sendErrs[s] = err
			}
		}(s)
	}
	wg.Wait()

	for _, err := range sendErrs {
		require.NoError(t, err)
	}

	require.ElementsMatch(t, expected, pollTestMessages(t, c, senders*perSender))
}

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

	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	require.NoError(t, err)
	ln.SetUnlinkOnClose(false)
	require.NoError(t, ln.Close())
	require.FileExists(t, path)

	c, err := ipc.Listen(path)
	require.NoError(t, err)
	defer c.Close()

	p := newProducer(t, path)
	sendTestMessage(t, p, "hello after stale")
	require.Equal(t, "hello after stale", pollTestMessage(t, c))
}

func TestListenReplacesPlainFile(t *testing.T) {
	path := newSocketPath(t)

	require.NoError(t, os.WriteFile(path, []byte("not a socket"), 0o644))

	c, err := ipc.Listen(path)
	require.NoError(t, err)
	defer c.Close()

	p := newProducer(t, path)
	sendTestMessage(t, p, "hello after plain file")
	require.Equal(t, "hello after plain file", pollTestMessage(t, c))
}

func TestDialMissingSocket(t *testing.T) {
	_, err := ipc.Dial(newSocketPath(t))
	require.Error(t, err)
}
