//go:build linux

package xray

import (
	"context"
	"errors"
	"net"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vishvananda/netlink"

	xrayproto "github.com/lilendian0x00/xray-knife/v11/pkg/core/protocol"

	"github.com/iv4n-t3a/xmonitor/pkg/proxy/client/xray/route"
)

func TestConnect_InvalidLink(t *testing.T) {
	cl := newTestClient(nil, nil)

	cl.link = "invalid_link"
	require.ErrorContains(t, cl.Connect(), "invalid config: protocol create:")

	cl.link = "vless://example.com" // no port
	require.ErrorContains(t, cl.Connect(), "invalid config: parse:")
}

func TestDisconnect_NonConnected(t *testing.T) {
	cl := newTestClient(nil, nil)
	require.NoError(t, cl.Disconnect(context.Background()))
}

func TestDisconnect_CloseError(t *testing.T) {
	inst := &fakeRunnable{closeErr: errors.New("instance close err")}
	cl := newTestClient(inst, &fakeIPTable{})

	require.ErrorContains(t, cl.Disconnect(context.Background()), "instance close err")
}

func TestDisconnect_RouteDeleteError(t *testing.T) {
	inst := &fakeRunnable{}
	ip := &fakeIPTable{deleteErr: errors.New("route delete err")}
	cl := newTestClient(inst, ip)

	require.ErrorContains(t, cl.Disconnect(context.Background()), "route delete err")
}

func TestDisconnect_ErrorFromEverything(t *testing.T) {
	inst := &fakeRunnable{closeErr: errors.New("instance close err")}
	ip := &fakeIPTable{deleteErr: errors.New("route delete err")}
	cl := newTestClient(inst, ip)

	err := cl.Disconnect(context.Background())
	require.ErrorContains(t, err, "instance close err")
	require.ErrorContains(t, err, "route delete err")
}

func TestDisconnect_DeletesServerExceptionRoute(t *testing.T) {
	inst := &fakeRunnable{}
	ip := &fakeIPTable{}
	cl := newTestClient(inst, ip)

	require.NoError(t, cl.Disconnect(context.Background()))

	require.Len(t, ip.deleted, 1)
	opts := ip.deleted[0]
	require.Empty(t, opts.IfName)
	require.Equal(t, cl.gatewayIP, opts.Gateway)
	require.Contains(t, opts.Routes, route.MustParseAddr(cl.xCfg.Address+"/32"))
	require.Len(t, opts.Routes, 1)
}

func newTestClient(xInst runnable, routes ipTable) *Client {
	return &Client{
		gatewayIP: net.IP{127, 0, 0, 2},
		xInst:     xInst,
		routes:    routes,
		xCfg:      &xrayproto.GeneralConfig{Address: "127.0.0.3"},
		xSrvIP:    &net.IPAddr{IP: net.ParseIP("127.0.0.3")},
	}
}

type fakeRunnable struct {
	closeErr error
}

func (f *fakeRunnable) Start() error { return nil }
func (f *fakeRunnable) Close() error { return f.closeErr }

type fakeIPTable struct {
	addErr    error
	deleteErr error
	deleted   []route.Opts
}

func (f *fakeIPTable) Add(o route.Opts) error { return f.addErr }
func (f *fakeIPTable) Delete(o route.Opts) error {
	f.deleted = append(f.deleted, o)
	return f.deleteErr
}

func TestDefaultGateway(t *testing.T) {
	t.Run("default route with nil Dst", func(t *testing.T) {
		gw := net.IPv4(10, 0, 0, 1)
		got, err := defaultGateway([]netlink.Route{{Dst: nil, Gw: gw}})
		require.NoError(t, err)
		require.Equal(t, gw, got)
	})

	t.Run("default route with zero prefix Dst", func(t *testing.T) {
		gw := net.IPv4(10, 201, 150, 1)
		_, dst, err := net.ParseCIDR("0.0.0.0/0")
		require.NoError(t, err)
		got, err := defaultGateway([]netlink.Route{{Dst: dst, Gw: gw}})
		require.NoError(t, err)
		require.Equal(t, gw, got)
	})

	t.Run("no default route", func(t *testing.T) {
		_, dst, err := net.ParseCIDR("10.0.0.0/24")
		require.NoError(t, err)
		_, err = defaultGateway([]netlink.Route{{Dst: dst}})
		require.ErrorContains(t, err, "no default gateway found")
	})
}
