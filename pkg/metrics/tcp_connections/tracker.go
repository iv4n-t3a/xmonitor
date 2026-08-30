package tcp_connections

import (
	"sort"
	"sync"
	"time"

	"github.com/iv4n-t3a/xmonitor/config"
)

type TCPConnInfo struct {
	Local  string
	Remote string
	State  string
	SendQ  uint64
	Inode  uint64
}

type Tracker struct {
	mu                            sync.Mutex
	inodeToFirstSeenInFinWaitTime map[uint64]time.Time
}

func NewTracker() *Tracker {
	return &Tracker{inodeToFirstSeenInFinWaitTime: make(map[uint64]time.Time)}
}

func (t *Tracker) Update(round time.Time, conns []TCPConnInfo) map[uint64]time.Duration {
	t.mu.Lock()
	defer t.mu.Unlock()

	current := make(map[uint64]bool, len(conns))
	for _, c := range conns {
		current[c.Inode] = true

		if c.State == "FIN_WAIT1" {
			if _, ok := t.inodeToFirstSeenInFinWaitTime[c.Inode]; !ok {
				t.inodeToFirstSeenInFinWaitTime[c.Inode] = round
			}
		} else {
			delete(t.inodeToFirstSeenInFinWaitTime, c.Inode)
		}
	}

	for inode := range t.inodeToFirstSeenInFinWaitTime {
		if !current[inode] {
			delete(t.inodeToFirstSeenInFinWaitTime, inode)
		}
	}

	t.dropOldestHalfOfTrackedConnections()

	ages := make(map[uint64]time.Duration, len(t.inodeToFirstSeenInFinWaitTime))
	for inode, seen := range t.inodeToFirstSeenInFinWaitTime {
		ages[inode] = round.Sub(seen)
	}

	return ages
}

func (t *Tracker) dropOldestHalfOfTrackedConnections() {
	if len(t.inodeToFirstSeenInFinWaitTime) <= config.TCPMaxSeenConns {
		return
	}

	type entry struct {
		inode uint64
		seen  time.Time
	}
	entries := make([]entry, 0, len(t.inodeToFirstSeenInFinWaitTime))
	for inode, seen := range t.inodeToFirstSeenInFinWaitTime {
		entries = append(entries, entry{inode, seen})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].seen.Before(entries[j].seen) })

	for _, e := range entries[:len(entries)/2] {
		delete(t.inodeToFirstSeenInFinWaitTime, e.inode)
	}
}
