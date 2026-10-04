//go:build linux

package netns

import (
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"slices"
	"sync"
	"sync/atomic"
)

type NetNSTracker struct {
	subnetSeq atomic.Uint32

	slavesMu sync.Mutex
	slavesNs []*NetNS
}

func NewNetNSTracker() *NetNSTracker {
	t := &NetNSTracker{}
	seed := make([]byte, 1)
	if _, err := rand.Read(seed); err != nil {
		panic(fmt.Sprintf("netns: seed subnet allocation: %v", err))
	}
	t.subnetSeq.Store(uint32(seed[0]) + 1)
	return t
}

func (t *NetNSTracker) CreateAndConfigureNetNS() (*NetNS, error) {
	hostIP, guestIP, subnet := t.allocSubnet()

	ns, err := createAndConfigureNs(subnet, hostIP, guestIP)

	if err != nil {
		return nil, err
	}

	t.trackNetNS(ns)
	return ns, nil
}

func (t *NetNSTracker) allocSubnet() (hostIP, guestIP net.IP, subnet *net.IPNet) {
	n := t.subnetSeq.Add(1) % 256
	subnet = &net.IPNet{
		IP:   net.IPv4(10, 201, byte(n), 0),
		Mask: net.CIDRMask(24, 32),
	}
	return net.IPv4(10, 201, byte(n), 1), net.IPv4(10, 201, byte(n), 2), subnet
}

func (t *NetNSTracker) Close(ns *NetNS) error {
	t.untrackNetNS(ns)
	return ns.Close()
}

func (t *NetNSTracker) CloseAll() error {
	t.slavesMu.Lock()
	nss := t.slavesNs
	t.slavesNs = nil
	t.slavesMu.Unlock()

	var errs []error

	for _, ns := range nss {
		if err := ns.Close(); err != nil {
			slog.Error("Failed to close network namespace", "error", err)
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

func (t *NetNSTracker) trackNetNS(ns *NetNS) {
	t.slavesMu.Lock()
	defer t.slavesMu.Unlock()
	t.slavesNs = append(t.slavesNs, ns)
}

func (t *NetNSTracker) untrackNetNS(ns *NetNS) {
	t.slavesMu.Lock()
	defer t.slavesMu.Unlock()
	for i, tracked := range t.slavesNs {
		if tracked == ns {
			t.slavesNs = slices.Delete(t.slavesNs, i, i+1)
			return
		}
	}
}
