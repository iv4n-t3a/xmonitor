//go:build linux

package nat

import (
	"fmt"
	"net"
	"os"
	"strings"

	"github.com/iv4n-t3a/xmonitor/pkg/netns/nftables"
)

const ipForwardPath = "/proc/sys/net/ipv4/ip_forward"

// SetupNat installs a masquerade chain for the subnet and enables IPv4
// forwarding so the namespace can reach the internet through the host.
func SetupNat(subnet *net.IPNet, hostVethName string) (*nftables.Chain, error) {
	table, err := nftables.GetTable()
	if err != nil {
		return nil, err
	}

	chain, err := table.InstallMasqChain(subnet, hostVethName)
	if err != nil {
		return nil, err
	}

	if err := enableIPForward(); err != nil {
		chain.Cancel()
		return nil, err
	}

	return chain, nil
}

// enableIPForward turns IPv4 forwarding on. The previous value is never
// restored: forwarding is a host-wide requirement for NATed namespaces, and
// restoring it would race with other trackers and with other programs
// (docker included) that enable it too.
func enableIPForward() error {
	cur, err := os.ReadFile(ipForwardPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", ipForwardPath, err)
	}
	if strings.TrimSpace(string(cur)) == "1" {
		return nil
	}
	if err := os.WriteFile(ipForwardPath, []byte("1\n"), 0o644); err != nil {
		return fmt.Errorf("enable ip forwarding: %w", err)
	}
	return nil
}
