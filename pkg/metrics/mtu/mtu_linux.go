//go:build linux

package mtu

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"syscall"
	"time"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
	"golang.org/x/sys/unix"

	"github.com/iv4n-t3a/xmonitor/pkg/utils"
)

const (
	ipv4HeaderLen      = 20
	icmpEchoLen        = 8
	icmpPacketOverhead = ipv4HeaderLen + icmpEchoLen

	ianaProtocolICMP = 1

	echoFieldMask = 0xffff

	replyBufferSize = 2048

	defaultEchoTimeout = 2 * time.Second
)

func findMTU(ctx context.Context, target string, min, max, attempts int, timeout time.Duration) (int, error) {
	if attempts < 1 {
		attempts = 1
	}

	dst := net.ParseIP(target)
	if dst == nil {
		return 0, fmt.Errorf("mtu probe: target %q is not an IP address", target)
	}

	conn, err := createIcmpSocketWithDisabledFragmentation()
	if err != nil {
		return 0, err
	}
	defer conn.Close()

	probe := func(size int) bool {
		for attempt := range attempts {
			attemptCtx, cancel := context.WithTimeout(ctx, timeout)
			err := pingOnce(conn, attemptCtx, dst, size)
			cancel()
			if err == nil {
				return true
			}

			slog.Info("Mtu test failed", "mtu", size, "attempt", attempt, "error", err)
		}

		return false
	}

	return utils.Binsearch(probe, min, max), nil
}

func createIcmpSocketWithDisabledFragmentation() (net.PacketConn, error) {
	lc := net.ListenConfig{
		Control: func(_, _ string, c syscall.RawConn) error {
			var opErr error
			if err := c.Control(func(fd uintptr) {
				// Forbid fragmentation.
				opErr = unix.SetsockoptInt(int(fd), unix.IPPROTO_IP, unix.IP_MTU_DISCOVER, unix.IP_PMTUDISC_DO)
			}); err != nil {
				return err
			}

			return opErr
		},
	}

	conn, err := lc.ListenPacket(context.Background(), "ip4:icmp", "0.0.0.0")
	if err != nil {
		return nil, fmt.Errorf("open icmp socket: %w", err)
	}

	return conn, nil
}

// pingOnce sends a single ICMP echo of the given full IP packet size and waits
// for the matching echo reply until ctx expires. An oversized packet with DF
// either fails to send (EMSGSIZE) or gets dropped with an ICMP fragmentation-
// needed reply, both of which surface as an error here.
func pingOnce(conn net.PacketConn, ctx context.Context, dst net.IP, size int) error {
	payload := make([]byte, size-icmpPacketOverhead)
	echo := &icmp.Echo{
		ID:   os.Getpid() & echoFieldMask,
		Seq:  int(time.Now().UnixNano()) & echoFieldMask,
		Data: payload,
	}
	msg := icmp.Message{Type: ipv4.ICMPTypeEcho, Code: 0, Body: echo}

	wire, err := msg.Marshal(nil)
	if err != nil {
		return fmt.Errorf("marshal echo: %w", err)
	}

	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(defaultEchoTimeout)
	}
	if err := conn.SetReadDeadline(deadline); err != nil {
		return fmt.Errorf("set read deadline: %w", err)
	}
	if err := conn.SetWriteDeadline(deadline); err != nil {
		return fmt.Errorf("set write deadline: %w", err)
	}

	// The kernel prepends the IP header (IP_HDRINCL is off), so writing the
	// ICMP message sends an IP packet of exactly `size` bytes.
	if _, err := conn.WriteTo(wire, &net.IPAddr{IP: dst}); err != nil {
		return fmt.Errorf("send echo: %w", err)
	}

	buf := make([]byte, replyBufferSize)
	for {
		n, _, err := conn.ReadFrom(buf)
		if err != nil {
			return err
		}

		// On Linux, a SOCK_RAW socket bound to IPPROTO_ICMP delivers ICMP
		// messages without the IPv4 header (the kernel strips it before raw
		// delivery). Accept both shapes: strip the header when one is
		// present, parse the ICMP message directly otherwise.
		payload := buf[:n]
		if payload[0]>>4 == 4 {
			hdr, err := ipv4.ParseHeader(payload)
			if err != nil || hdr.Len > n {
				continue
			}
			payload = payload[hdr.Len:]
		}
		reply, err := icmp.ParseMessage(ianaProtocolICMP, payload)
		if err != nil {
			continue
		}

		body, ok := reply.Body.(*icmp.Echo)
		if !ok || body.ID != echo.ID || body.Seq != echo.Seq {
			continue
		}

		return nil
	}
}
