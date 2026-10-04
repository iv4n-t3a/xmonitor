//go:build linux

package nftables

import (
	"crypto/rand"
	"fmt"
	"net"
	"sync"

	kernel "github.com/sagernet/nftables"
	"github.com/sagernet/nftables/expr"
)

const tableName = "xmonitor"

func GetTable() (*Table, error) {
	return getTable()
}

var getTable = sync.OnceValues(func() (*Table, error) {
	t := &Table{}

	conn, err := kernel.New()
	if err != nil {
		return nil, fmt.Errorf("dial netfilter: %w", err)
	}

	// Reuse the table a previous run may have left behind; create it
	// otherwise.
	tables, err := conn.ListTables()
	if err != nil {
		return nil, fmt.Errorf("list nftables tables: %w", err)
	}
	var kernelTable *kernel.Table
	for _, existing := range tables {
		if existing.Name == tableName && existing.Family == kernel.TableFamilyIPv4 {
			kernelTable = existing
			break
		}
	}
	if kernelTable == nil {
		kernelTable = conn.AddTable(&kernel.Table{
			Name:   tableName,
			Family: kernel.TableFamilyIPv4,
		})
	}

	// ListTables found it: nothing queued, Flush is a no-op. AddTable
	// queued it: Flush applies the create.
	if err := conn.Flush(); err != nil {
		return nil, fmt.Errorf("create nftables table: %w", err)
	}

	t.kernelTable = kernelTable
	return t, nil
})

type Table struct {
	mu sync.Mutex

	kernelTable *kernel.Table
}

// InstallMasqChain adds a nat chain with an "ip saddr <subnet> masquerade"
// rule to the table.
func (t *Table) InstallMasqChain(subnet *net.IPNet, hostVethName string) (*Chain, error) {
	chain := &Chain{
		name:  "ns_" + rand.Text()[:8],
		table: t,
	}

	if err := t.addChain(chain.name, subnet, hostVethName); err != nil {
		chain.Cancel()
		return nil, err
	}

	return chain, nil
}

func (t *Table) addChain(name string, subnet *net.IPNet, hostVethName string) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	conn, err := kernel.New()
	if err != nil {
		return fmt.Errorf("dial netfilter: %w", err)
	}

	kernelChain := conn.AddChain(&kernel.Chain{
		Name:     name,
		Table:    t.kernelTable,
		Type:     kernel.ChainTypeNAT,
		Hooknum:  kernel.ChainHookPostrouting,
		Priority: kernel.ChainPriorityNATSource,
	})

	conn.AddRule(&kernel.Rule{
		Table: t.kernelTable,
		Chain: kernelChain,
		Exprs: []expr.Any{
			// Skip packets leaving through the namespace's own veth so
			// guest-to-guest traffic is not masqueraded.
			&expr.Meta{Key: expr.MetaKeyOIFNAME, Register: 1},
			&expr.Cmp{Op: expr.CmpOpNeq, Register: 1, Data: ifname(hostVethName)},
			// Load the IPv4 source address into register 1.
			&expr.Payload{
				OperationType: expr.PayloadLoad,
				DestRegister:  1,
				Base:          expr.PayloadBaseNetworkHeader,
				Offset:        12, // source address offset within the IPv4 header
				Len:           4,
			},
			// Apply the subnet mask.
			&expr.Bitwise{
				SourceRegister: 1,
				DestRegister:   1,
				Len:            4,
				Mask:           subnet.Mask,
				Xor:            []byte{0, 0, 0, 0},
			},
			// Match the subnet address.
			&expr.Cmp{Op: expr.CmpOpEq, Register: 1, Data: subnet.IP.To4()},
			&expr.Masq{},
		},
	})

	if err := conn.Flush(); err != nil {
		return fmt.Errorf("install masquerade rule: %w", err)
	}
	return nil
}

func (t *Table) removeChain(name string) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	conn, err := kernel.New()
	if err != nil {
		return fmt.Errorf("dial netfilter: %w", err)
	}

	chains, err := conn.ListChains()
	if err != nil {
		return fmt.Errorf("list nftables chains: %w", err)
	}
	for _, chain := range chains {
		if chain.Name != name {
			continue
		}
		conn.DelChain(&kernel.Chain{
			Name:  name,
			Table: t.kernelTable,
		})
		if err := conn.Flush(); err != nil {
			return fmt.Errorf("delete masquerade chain: %w", err)
		}
		return nil
	}
	return nil
}

// ifname pads an interface name to the IFNAMSIZ-wide string nftables meta
// expressions compare against.
func ifname(name string) []byte {
	b := make([]byte, 16)
	copy(b, name+"\x00")
	return b
}
