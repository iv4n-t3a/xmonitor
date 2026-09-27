//go:build linux

package netns

import (
	"errors"
	"log/slog"
	"slices"
	"sync"
)

// NetNSTracker tracks the network namespaces a process has created so they
// can all be released at once on shutdown.
type NetNSTracker struct {
	slavesMu sync.Mutex
	slavesNs []*NetNS
}

// NewNetNSTracker returns a tracker for namespaces created with
// NewTrackedNetNS.
func NewNetNSTracker() *NetNSTracker {
	return &NetNSTracker{}
}

// NewTrackedNetNS creates a network namespace and starts tracking it; it is
// released by Close or CloseAll.
func (t *NetNSTracker) NewTrackedNetNS() (*NetNS, error) {
	ns, err := newNS()

	if err != nil {
		return nil, err
	}

	t.trackNetNS(ns)
	return ns, nil
}

// Close untracks the namespace and releases its resources. It is a no-op if
// the namespace was already closed.
func (t *NetNSTracker) Close(ns *NetNS) error {
	t.untrackNetNS(ns)
	return ns.Close()
}

// CloseAll releases every tracked namespace.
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
