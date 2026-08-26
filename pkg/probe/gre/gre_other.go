//go:build !linux

package gre

import (
	"context"
	"errors"
	"time"
)

func runGRETest(string, context.Context, string, []int, int, time.Duration) (map[int]bool, error) {
	return nil, errors.New("gre errspan test: unsupported platform, requires linux raw sockets")
}
