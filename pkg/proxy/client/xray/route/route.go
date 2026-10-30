//go:build linux

// Package route implements a minimal API to interact with system IP tables.
//
// Add and Delete operations are implemented for gateway/interface addresses.
//
// Ported from github.com/goxray/core/network/route
// (https://github.com/goxray/core), Copyright (c) 2025 GoXray, MIT License.
package route

import (
	"fmt"
	"net"

	"github.com/vishvananda/netlink"
)

type opType int

const (
	typeUnknown opType = iota // Not expected.
	typeIF                    // Operation is performed on network interface.
	typeGW                    // Operation is performed on network gateway IP address.
)

// Opts represent route action options. You must specify either IfName or Gateway,
// specifying both will trigger Validate error.
type Opts struct {
	IfName  string
	Gateway net.IP
	Routes  []*Addr
}

// Route is used to add or delete system routes.
type Route struct{}

func New() (*Route, error) {
	return &Route{}, nil
}

// Add adds routes to the IP table.
func (r *Route) Add(options Opts) error {
	return addDeleteRoutes(options, false)
}

// Delete deletes routes from the IP table.
func (r *Route) Delete(options Opts) error {
	return addDeleteRoutes(options, true)
}

func addDeleteRoutes(options Opts, delete bool) error {
	for _, route := range options.Routes {
		if err := addDeleteRoute(options.IfName, &options.Gateway, route, delete); err != nil {
			return fmt.Errorf("add route: %w", err)
		}
	}

	return nil
}

func addDeleteRoute(ifname string, gw *net.IP, dst *Addr, delete bool) error {
	route := netlink.Route{
		Dst:      (*net.IPNet)(dst),
		Priority: 1,
	}
	if ifname == "" {
		route.Gw = *gw
	} else {
		ifc, err := net.InterfaceByName(ifname)
		if err != nil {
			return err
		}
		route.LinkIndex = ifc.Index
	}

	operation := netlink.RouteAdd
	if delete {
		operation = netlink.RouteDel
	}

	if err := operation(&route); err != nil {
		return fmt.Errorf("failed to update %s route to (%d)-%s: %s", dst, route.LinkIndex, gw, err)
	}
	return nil
}

// Addr represents IP and Port.
type Addr net.IPNet

func (a *Addr) String() string {
	if a.Mask == nil {
		return a.IP.String()
	}

	return (*net.IPNet)(a).String()
}

// ParseAddr parses the given addr and transforms it into Addr.
//
// First it tries to parse it as plain net.IP addr if no mask present.
func ParseAddr(addr string) (*Addr, error) {
	ip, _ := net.ResolveIPAddr("ip", addr)
	if ip != nil {
		return &Addr{
			IP: ip.IP,
		}, nil
	}

	_, ipNet, err := net.ParseCIDR(addr)
	if err != nil {
		return nil, fmt.Errorf("parse cidr: %w", err)
	}

	return (*Addr)(ipNet), nil
}

// MustParseAddr is the same as ParseAddr but panics on errors.
func MustParseAddr(addr string) *Addr {
	a, err := ParseAddr(addr)
	if err != nil {
		panic(err)
	}

	return a
}
