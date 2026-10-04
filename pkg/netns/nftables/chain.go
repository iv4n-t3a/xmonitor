//go:build linux

package nftables

type Chain struct {
	name string

	table *Table
}

func (c *Chain) Cancel() error {
	return c.table.removeChain(c.name)
}
