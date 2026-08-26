//go:build linux

package passive_test

import (
	"strings"
	"testing"

	"github.com/iv4n-t3a/xmonitor/pkg/probe/passive"
	"github.com/stretchr/testify/require"
)

const procTCP4Fixture = `  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 0100007F:01BB 0200007F:0035 01 00000000:00000000 00:00000000 00000000  1000        0 424242 1 0000000000000000 100 0 0 10 0
   1: 0100007F:01BC 0100007F:1F90 04 0000000A:00000000 00:00000000 00000000  1000        0 424243 1 0000000000000000 100 0 0 10 0
   2: 0100007F:01BD 0100007F:1F91 0C 00000001:00000002 00:00000000 00000000  1000        0 424244 1 0000000000000000 100 0 0 10 0
`

func TestParseProcTCP_IPv4(t *testing.T) {
	conns, err := passive.ParseProcTCP(strings.NewReader(procTCP4Fixture))
	require.NoError(t, err)
	require.Len(t, conns, 3)

	require.Equal(t, passive.TCPConnInfo{
		Local:  "127.0.0.1:443",
		Remote: "127.0.0.2:53",
		State:  "ESTABLISHED",
		SendQ:  0,
		Inode:  424242,
	}, conns[0])

	require.Equal(t, passive.TCPConnInfo{
		Local:  "127.0.0.1:444",
		Remote: "127.0.0.1:8080",
		State:  "FIN_WAIT1",
		SendQ:  10, // 0x0A
		Inode:  424243,
	}, conns[1])

	require.Equal(t, "0x0C", conns[2].State) // unknown state kept as hex
	require.Equal(t, uint64(1), conns[2].SendQ)
}

const procTCP6Fixture = `  sl  local_address                         remote_address                        st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: B80D0120000000000000000001000000:01BB B80D0120000000000000000002000000:0050 01 00000000:00000000 00:00000000 00000000  1000        0 424245 1 0000000000000000 100 0 0 10 0
`

func TestParseProcTCP_IPv6(t *testing.T) {
	conns, err := passive.ParseProcTCP(strings.NewReader(procTCP6Fixture))
	require.NoError(t, err)
	require.Len(t, conns, 1)

	require.Equal(t, "[2001:db8::1]:443", conns[0].Local)
	require.Equal(t, "[2001:db8::2]:80", conns[0].Remote)
}

func TestParseProcTCP_Garbage(t *testing.T) {
	conns, err := passive.ParseProcTCP(strings.NewReader("not a proc table at all\n"))
	require.NoError(t, err)
	require.Empty(t, conns)
}
