package ipc_test

import (
	"fmt"
	"sync"
	"testing"

	"github.com/iv4n-t3a/xmonitor/pkg/ipc"
	"github.com/stretchr/testify/require"
)

func TestDialMissingSocket(t *testing.T) {
	_, err := ipc.Dial(newSocketPath(t))
	require.Error(t, err)
}

func TestSendAfterClose(t *testing.T) {
	_, path := newConsumer(t)
	p := newProducer(t, path)

	require.NoError(t, p.Close())
	require.ErrorIs(t, p.Send([]byte("late frame")), ipc.ErrClosed)
	require.NoError(t, p.Close(), "Close must be idempotent")
}

func DISABLED_TestConcurrentSendersShareProducer(t *testing.T) {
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
				if err := prod.Send([]byte(fmt.Sprintf(`{"sender":%d,"seq":%d}`, s, i))); err != nil {
					sendErrs[s] = err
					return
				}
			}
		}(s)
	}
	wg.Wait()

	for _, err := range sendErrs {
		require.NoError(t, err)
	}

	require.ElementsMatch(t, expected, c.PollMessages())
}
