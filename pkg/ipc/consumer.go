package ipc

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"sync"
	"syscall"
	"time"

	"github.com/iv4n-t3a/xmonitor/config"
)

type Consumer struct {
	path     string
	listener *net.UnixListener
	msgs     chan []byte

	cancel    context.CancelFunc
	closeOnce sync.Once
	wg        sync.WaitGroup

	connsMu sync.Mutex
	conns   map[*net.UnixConn]struct{}
}

func Listen(path string) (*Consumer, error) {
	if err := freeSocketIfStale(path); err != nil {
		return nil, err
	}

	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}

	slog.Info("IPC socket created", "path", path)

	ctx, cancel := context.WithCancel(context.Background())

	c := &Consumer{
		path:     path,
		listener: ln,
		msgs:     make(chan []byte, config.IpcMsgQueueSize),
		cancel:   cancel,
		conns:    make(map[*net.UnixConn]struct{}),
	}

	c.wg.Add(1)
	go c.acceptLoop(ctx)

	return c, nil
}

func (c *Consumer) PollMessages() [][]byte {
	msgs := [][]byte{}

	for {
		select {
		case msg := <-c.msgs:
			msgs = append(msgs, msg)
		default:
			return msgs
		}
	}
}

func (c *Consumer) PollNextMessage(v any, ctx context.Context) error {
	for {
		select {
		case msg, ok := <-c.msgs:
			if !ok {
				return errors.New("Consumer closed")
			}
			if err := json.Unmarshal(msg, v); err != nil {
				return err
			}
			return nil
    case <-ctx.Done():
      return ctx.Err()
		}
	}
}

func (c *Consumer) Close() error {
	var err error
	c.closeOnce.Do(func() {
		c.cancel()
		err = c.listener.Close()

		c.connsMu.Lock()
		for conn := range c.conns {
			conn.Close()
		}
		c.connsMu.Unlock()

		c.wg.Wait()

		if rmErr := os.Remove(c.path); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
			slog.Error("Failed to remove IPC socket", "path", c.path, "error", rmErr)
		}
	})
	return err
}

func (c *Consumer) acceptLoop(ctx context.Context) {
	defer c.wg.Done()

	for {
		conn, err := c.listener.AcceptUnix()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}

			slog.Error("IPC accept failed", "error", err)
			time.Sleep(100 * time.Millisecond)
			continue
		}

		c.wg.Add(1)
		go c.readConnLoop(conn, ctx)
	}
}

func (c *Consumer) readConnLoop(conn *net.UnixConn, ctx context.Context) {
	defer c.wg.Done()

	c.addConnection(conn)
	defer c.cleanupConnection(conn)

	sc := bufio.NewScanner(conn)
	sc.Buffer([]byte{}, config.IpcMaxMsgSize)

	for sc.Scan() {
		msg := make([]byte, len(sc.Bytes()))
		copy(msg, sc.Bytes())

		select {
		case c.msgs <- msg:
		case <-ctx.Done():
			return
		}
	}
}

func (c *Consumer) addConnection(conn *net.UnixConn) {
	c.connsMu.Lock()
	c.conns[conn] = struct{}{}
	c.connsMu.Unlock()

	slog.Info("IPC producer connected", "addr", conn.RemoteAddr())
}

func (c *Consumer) cleanupConnection(conn *net.UnixConn) {
	c.connsMu.Lock()
	delete(c.conns, conn)
	c.connsMu.Unlock()

	conn.Close()
	slog.Info("IPC producer disconnected", "addr", conn.RemoteAddr())
}

func freeSocketIfStale(path string) error {
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}

	conn, err := net.DialTimeout("unix", path, config.IpcDialProbeTimeout)
	if err == nil {
		conn.Close()
		return fmt.Errorf("socket %s is busy, looks like xmonitor already running", path)
	}

	if !isStaleSocketError(err) {
		return fmt.Errorf("socket %s already exists, but can't be accessed: %w", path, err)
	}

	slog.Info("Found stale IPC socket, removing it", "path", path)
	return os.Remove(path)
}

func isStaleSocketError(err error) bool {
	if err == nil {
		return false
	}
	if opErr, ok := err.(*net.OpError); ok {
		if sysErr, ok := opErr.Err.(*os.SyscallError); ok {
			return sysErr.Err == syscall.ECONNREFUSED || sysErr.Err == syscall.ENOENT
		}
	}
	return false
}
