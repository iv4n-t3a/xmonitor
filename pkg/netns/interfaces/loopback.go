//go:build linux

package interfaces

import (
	"fmt"
	"log/slog"
	"net"

	"github.com/vishvananda/netlink"
)

func SetupLoopback() error {
	link, err := netlink.LinkByName("lo")
	if err != nil {
		return fmt.Errorf("get loopback interface: %w", err)
	}

	if link.Attrs().Flags&net.FlagUp != 0 {
		slog.Info("Loopback interface is already up")
		return nil
	}

	if err := netlink.LinkSetUp(link); err != nil {
		return fmt.Errorf("bring loopback interface up: %w", err)
	}

	slog.Info("Loopback interface brought up")
	return nil
}
