//go:build linux

// Package xray implements a full-tunnel VPN client built around xray-knife:
// it starts an xray-core instance with a TUN inbound created from the given
// subscription link and routes all system traffic through it.
//
// The client flow is ported from github.com/goxray/tun
// (https://github.com/goxray/tun), Copyright (c) 2025 GoXray, MIT License.
package xray

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"time"

	xrayproto "github.com/lilendian0x00/xray-knife/v11/pkg/core/protocol"
	xrayknife "github.com/lilendian0x00/xray-knife/v11/pkg/core/xray"
	"github.com/vishvananda/netlink"

	"github.com/iv4n-t3a/xmonitor/config"
	"github.com/iv4n-t3a/xmonitor/pkg/proxy/client/xray/route"

	xapplog "github.com/xtls/xray-core/app/log"
	xcommlog "github.com/xtls/xray-core/common/log"
	// Registers the TUN inbound handler in xray-core.
	_ "github.com/xtls/xray-core/proxy/tun"
)

// startGracePeriod gives the xray TUN inbound a moment to bring the
// interface up before we start touching routes.
const startGracePeriod = 100 * time.Millisecond

var (
	// tunCaptureRoutes route all system traffic through the TUN device.
	tunCaptureRoutes = []*route.Addr{
		route.MustParseAddr("0.0.0.0/1"),
		route.MustParseAddr("128.0.0.0/1"),
	}

	// tunName is the name of the TUN interface created by the xray TUN
	// inbound (default from xray.NewTun()).
	tunName = xrayknife.NewTun().Name
)

// Client manages the xray connection, routing and tunneling of the requests.
// It is safe to make a Client connection as it does not change the default
// system routing and just adds on existing infrastructure.
type Client struct {
	link string

	gatewayIP net.IP

	xInst  runnable
	xCfg   *xrayproto.GeneralConfig
	xSrvIP *net.IPAddr
	routes ipTable
}

// New initializes a Client for the given xray subscription link.
func New(link string) (*Client, error) {
	gatewayIP, err := discoverGateway()
	if err != nil {
		return nil, fmt.Errorf("discover gateway: %w", err)
	}

	r, err := route.New()
	if err != nil {
		return nil, fmt.Errorf("route new: %w", err)
	}

	return &Client{
		link:      link,
		gatewayIP: gatewayIP,
		routes:    r,
	}, nil
}

// Connect starts the xray instance with a TUN inbound and routes all system
// traffic through the newly created TUN device.
func (c *Client) Connect() (err error) {
	slog.Debug("Connecting to tunnel")

	c.xInst, c.xCfg, err = c.createXrayInstance(c.link)
	if err != nil {
		slog.Error("xray core creation failed", "error", err, "xray_config", c.xCfg)

		return fmt.Errorf("create xray core instance: %w", err)
	}
	slog.Debug("xray core instance created", "xray_config", c.xCfg)

	// On any failure below, tear down whatever has already been set up.
	defer func() {
		if err != nil {
			c.cleanup()
		}
	}()

	slog.Debug("starting xray core instance")
	if err = c.xInst.Start(); err != nil {
		slog.Error("xray core instance startup failed", "error", err)

		return fmt.Errorf("start xray core instance: %w", err)
	}
	time.Sleep(startGracePeriod)
	slog.Debug("xray core instance started")

	slog.Debug("adding routes for TUN device")
	// Set XRay remote address to be routed through the default gateway, so
	// that we don't get a loop.
	_ = c.routes.Delete(c.xrayToGatewayRoute()) // In case previous run failed.
	err = c.routes.Add(c.xrayToGatewayRoute())
	if err != nil {
		slog.Error("routing xray server IP to default route failed", "error", err, "route", c.xrayToGatewayRoute())

		return fmt.Errorf("add xray server route exception: %w", err)
	}
	// Route all remaining traffic to the TUN device.
	if err = c.routes.Add(route.Opts{IfName: tunName, Routes: tunCaptureRoutes}); err != nil {
		slog.Error("routing traffic to TUN device failed", "error", err)

		return fmt.Errorf("add TUN capture routes: %w", err)
	}
	if err = assignTunAddress(tunName); err != nil {
		slog.Error("assigning TUN address failed", "error", err)

		return fmt.Errorf("assign TUN address: %w", err)
	}
	slog.Debug("client connected")

	return nil
}

// cleanup tears down whatever a partially failed Connect managed to set up.
func (c *Client) cleanup() {
	if c.xInst != nil {
		if err := c.xInst.Close(); err != nil {
			slog.Error("close xray instance after failed connect", "error", err)
		}
		c.xInst = nil
	}
	if c.xSrvIP != nil {
		_ = c.routes.Delete(c.xrayToGatewayRoute())
	}
}

// Disconnect stops the xray instance and cleans up routes.
func (c *Client) Disconnect(ctx context.Context) error {
	if c.xInst == nil {
		return nil // not connected
	}

	// Capture routes disappear together with the TUN device once the
	// instance is closed, but the xray server route exception must be
	// removed explicitly.
	err := errors.Join(c.xInst.Close(), c.routes.Delete(c.xrayToGatewayRoute()))
	c.xInst = nil

	if err != nil {
		slog.Error("client disconnect encountered failures", "error", err)

		return err
	}

	slog.Debug("client disconnected")

	return nil
}

// xrayToGatewayRoute is a setup to route VPN requests to gateway.
// Used as exception to not interfere with traffic going to remote XRay instance.
func (c *Client) xrayToGatewayRoute() route.Opts {
	// Append "/32" to match only the XRay server route.
	return route.Opts{Gateway: c.gatewayIP, Routes: []*route.Addr{route.MustParseAddr(c.xSrvIP.String() + "/32")}}
}

// createXrayInstance creates an XRay instance from the connection link with
// a TUN inbound used to redirect all traffic to the VPN server.
func (c *Client) createXrayInstance(link string) (xrayproto.Instance, *xrayproto.GeneralConfig, error) {
	svc := xrayknife.NewXrayService(true, false,
		xrayknife.WithCustomLogLevel(xapplog.LogType_None, xRayLogLevel(slog.Default().Handler())),
		xrayknife.WithInbound(xrayknife.NewTun()),
	)

	link = strings.TrimSpace(link)
	protocol, err := svc.CreateProtocol(link)
	if err != nil {
		return nil, nil, fmt.Errorf("invalid config: protocol create: %w", err)
	}

	if err := protocol.Parse(); err != nil {
		return nil, nil, fmt.Errorf("invalid config: parse: %w", err)
	}

	cfg := protocol.ConvertToGeneralConfig()

	inst, err := svc.MakeInstance(context.Background(), protocol)
	if err != nil {
		return nil, nil, fmt.Errorf("make instance: %w", err)
	}

	// Validate xray proto addr.
	ip, err := net.ResolveIPAddr("ip", cfg.Address)
	if err != nil {
		return nil, nil, fmt.Errorf("xray address not resolvable: %w", err)
	}
	c.xSrvIP = ip

	return inst, &cfg, nil
}

// xRayLogLevel maps slog.Level to xray core log level (xcommlog.Severity)
// by checking the default logger level.
func xRayLogLevel(h slog.Handler) xcommlog.Severity {
	ctx := context.Background()
	switch {
	case h.Enabled(ctx, slog.LevelDebug):
		return xcommlog.Severity_Debug
	case h.Enabled(ctx, slog.LevelInfo):
		return xcommlog.Severity_Info
	case h.Enabled(ctx, slog.LevelError):
		return xcommlog.Severity_Error
	case h.Enabled(ctx, slog.LevelWarn):
		return xcommlog.Severity_Warning
	}

	return xcommlog.Severity_Unknown
}

// assignTunAddress gives the TUN device an IP so the kernel can pick a
// source for traffic routed through it.
func assignTunAddress(name string) error {
	link, err := netlink.LinkByName(name)
	if err != nil {
		return fmt.Errorf("get tun %s: %w", name, err)
	}

	addr, err := netlink.ParseAddr(config.TUNAddress)
	if err != nil {
		return fmt.Errorf("parse tun address: %w", err)
	}

	if err := netlink.AddrAdd(link, addr); err != nil {
		return fmt.Errorf("add address to %s: %w", name, err)
	}

	return nil
}

// discoverGateway returns the default gateway IP of the current network
// namespace.
func discoverGateway() (net.IP, error) {
	routes, err := netlink.RouteList(nil, netlink.FAMILY_V4)
	if err != nil {
		return nil, err
	}

	return defaultGateway(routes)
}

// defaultGateway returns the gateway of the first default route in routes.
func defaultGateway(routes []netlink.Route) (net.IP, error) {
	for _, r := range routes {
		if r.Gw != nil && isDefaultRoute(r.Dst) {
			return r.Gw, nil
		}
	}

	return nil, fmt.Errorf("no default gateway found")
}

// isDefaultRoute reports whether dst is the default route (0.0.0.0/0 or
// ::/0). Kernels dump the default route either without RTA_DST (Dst stays
// nil) or with an explicit all-zeros prefix, so accept both shapes.
func isDefaultRoute(dst *net.IPNet) bool {
	if dst == nil {
		return true
	}
	ones, bits := dst.Mask.Size()
	return bits != 0 && ones == 0
}
