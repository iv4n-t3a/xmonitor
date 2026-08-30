//go:build !linux

package tcp_connections

import (
	"errors"
	"io"
)

func Scan() ([]TCPConnInfo, error) {
	return nil, errors.New("passive tcp monitoring: unsupported platform, requires linux /proc")
}

func ParseProcTCP(io.Reader) ([]TCPConnInfo, error) {
	return nil, errors.New("passive tcp monitoring: unsupported platform, requires linux /proc")
}
