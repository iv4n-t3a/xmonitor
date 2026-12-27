//go:build !linux

package mtu

import (
	"context"
	"errors"
	"time"
)

func findMTU(context.Context, string, int, int, int, time.Duration) (int, error) {
	return 0, errors.New("mtu probe: unsupported platform, requires linux raw sockets")
}
