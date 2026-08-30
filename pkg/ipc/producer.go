package ipc

import (
	"bufio"
	"encoding/json"
	"errors"
	"net"
	"sync"
)

type Producer struct {
	conn   net.Conn
	buf    *bufio.Writer
	mu     sync.Mutex
	closed bool
}

func Dial(path string) (*Producer, error) {
	conn, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}

	return &Producer{
		conn: conn,
		buf:  bufio.NewWriter(conn),
	}, nil
}

func (p *Producer) Send(v any) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.closed {
		return errors.New("Producer closed")
	}

  data, err := json.Marshal(v)

  if err != nil {
    return err
  }
	if _, err := p.buf.Write(data); err != nil {
		return err
	}
	if err := p.buf.WriteByte('\n'); err != nil {
		return err
	}
  return nil
}

func (p *Producer) Flush() error {
  p.mu.Lock()
  defer p.mu.Unlock()
  return p.buf.Flush()
}

func (p *Producer) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.closed {
		return nil
	}

	if err := p.buf.Flush(); err != nil {
		return err
	}
	if err := p.conn.Close(); err != nil {
		return err
	}

	p.closed = true
	return nil
}
