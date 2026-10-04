//go:build linux

package interfaces

import (
	"crypto/rand"
	"fmt"
	"net"

	"github.com/vishvananda/netlink"
	vnetns "github.com/vishvananda/netns"
)

const vethMTU = 1500

func ConfigureVethPair(hostNs vnetns.NsHandle, subnet *net.IPNet, hostIP, guestIP net.IP) (hostVethName, guestVethName string, err error) {
	hostVethName, guestVethName = newVethPairNames()

	if err := createVethPair(hostVethName, guestVethName); err != nil {
		return hostVethName, guestVethName, err
	}
	if err := configureGuestEnd(guestVethName, subnet, hostIP, guestIP); err != nil {
		return hostVethName, guestVethName, err
	}
	if err := moveToHostNamespace(hostNs, hostVethName); err != nil {
		return hostVethName, guestVethName, err
	}

	guestNs, err := vnetns.Get()
	if err != nil {
		return hostVethName, guestVethName, fmt.Errorf("get host network namespace: %w", err)
	}

	if err := vnetns.Set(hostNs); err != nil {
		return hostVethName, guestVethName, fmt.Errorf("return to the host network namespace: %w", err)
	}
	if err := configureHostEnd(hostVethName, subnet, hostIP); err != nil {
		return hostVethName, guestVethName, err
	}
	if err := vnetns.Set(guestNs); err != nil {
		return hostVethName, guestVethName, fmt.Errorf("return to the host network namespace: %w", err)
	}

	return hostVethName, guestVethName, nil
}

func createVethPair(hostVethName, guestVethName string) error {
	veth := &netlink.Veth{
		LinkAttrs: netlink.LinkAttrs{Name: guestVethName, MTU: vethMTU},
		PeerName:  hostVethName,
	}
	if err := netlink.LinkAdd(veth); err != nil {
		return fmt.Errorf("create veth pair: %w", err)
	}
	return nil
}

func configureGuestEnd(guestVethName string, subnet *net.IPNet, hostIP, guestIP net.IP) error {
	guest, err := netlink.LinkByName(guestVethName)
	if err != nil {
		return fmt.Errorf("get veth %s: %w", guestVethName, err)
	}

	if err := netlink.AddrAdd(guest, &netlink.Addr{IPNet: &net.IPNet{IP: guestIP, Mask: subnet.Mask}}); err != nil {
		return fmt.Errorf("assign address to %s: %w", guestVethName, err)
	}
	if err := netlink.LinkSetUp(guest); err != nil {
		return fmt.Errorf("bring %s up: %w", guestVethName, err)
	}
	if err := netlink.RouteAdd(&netlink.Route{Dst: nil, Gw: hostIP, LinkIndex: guest.Attrs().Index}); err != nil {
		return fmt.Errorf("add default route via %s: %w", hostIP, err)
	}
	return nil
}

func configureHostEnd(hostVethName string, subnet *net.IPNet, hostIP net.IP) error {
	host, err := netlink.LinkByName(hostVethName)
	if err != nil {
		return fmt.Errorf("get veth %s in the host network namespace: %w", hostVethName, err)
	}
	if err := netlink.AddrAdd(host, &netlink.Addr{IPNet: &net.IPNet{IP: hostIP, Mask: subnet.Mask}}); err != nil {
		netlink.LinkDel(host)
		return fmt.Errorf("assign address to %s: %w", hostVethName, err)
	}
	if err := netlink.LinkSetUp(host); err != nil {
		netlink.LinkDel(host)
		return fmt.Errorf("bring %s up: %w", hostVethName, err)
	}
	return nil
}

func moveToHostNamespace(hostNs vnetns.NsHandle, hostVethName string) error {
	host, err := netlink.LinkByName(hostVethName)
	if err != nil {
		return fmt.Errorf("get veth %s: %w", hostVethName, err)
	}
	if err := netlink.LinkSetNsFd(host, int(hostNs)); err != nil {
		return fmt.Errorf("move %s to the host network namespace: %w", hostVethName, err)
	}
	return nil
}

func newVethPairNames() (host, guest string) {
	suffix := rand.Text()[:5]
	return "vxm-" + suffix + "-m", "vxm-" + suffix + "-s"
}
