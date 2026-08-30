//go:build linux

package tcp_connections

import (
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
)

// Column indices in /proc/net/tcp{,6} lines (0-based after splitting on
// whitespace). Line format:
//
//	sl  local_address rem_address   st  tx_queue:rx_queue  ...  inode
const (
	colLocalAddr  = 1
	colRemoteAddr = 2
	colState      = 3
	colQueues     = 4
	colInode      = 9
)

// Such is codestyle ¯\_(ツ)_/¯
const (
	hexBase = 16
	decBase = 10

	uint8Bits  = 8
	uint16Bits = 16
	uint64Bits = 64
)

// Address decoding
const (
	hexCharsPerByte = 2

	ipv4ByteLen = 4
	ipv4HexLen  = ipv4ByteLen * hexCharsPerByte

	ipv6ByteLen = 16
	ipv6HexLen  = ipv6ByteLen * hexCharsPerByte
	ipv6Words   = ipv6ByteLen / ipv4ByteLen
)

var tcpStates = map[string]string{
	"01": "ESTABLISHED",
	"02": "SYN_SENT",
	"03": "SYN_RECV",
	"04": "FIN_WAIT1",
	"05": "FIN_WAIT2",
	"06": "TIME_WAIT",
	"07": "CLOSE",
	"08": "CLOSE_WAIT",
	"09": "LAST_ACK",
	"0A": "LISTEN",
	"0B": "CLOSING",
}

// The Go equivalent of `ss -tn`
func Scan() ([]TCPConnInfo, error) {
	var all []TCPConnInfo
	for _, path := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		f, err := os.Open(path)
		if err != nil {
			return nil, fmt.Errorf("open %s: %w", path, err)
		}
		conns, parseErr := ParseProcTCP(f)
		_ = f.Close()
		if parseErr != nil {
			return nil, fmt.Errorf("parse %s: %w", path, parseErr)
		}
		all = append(all, conns...)
	}

	return all, nil
}

func ParseProcTCP(r io.Reader) ([]TCPConnInfo, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("read socket table: %w", err)
	}

	lines := strings.Split(string(data), "\n")
	conns := make([]TCPConnInfo, 0, len(lines))
	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) <= colInode || fields[0] == "sl" {
			continue
		}

		local, err := decodeProcAddr(fields[colLocalAddr])
		if err != nil {
			continue
		}
		remote, err := decodeProcAddr(fields[colRemoteAddr])
		if err != nil {
			continue
		}

		sendQ, _ := strconv.ParseUint(strings.SplitN(fields[colQueues], ":", 2)[0], hexBase, uint64Bits)
		inode, _ := strconv.ParseUint(fields[colInode], decBase, uint64Bits)

		conns = append(conns, TCPConnInfo{
			Local:  local,
			Remote: remote,
			State:  tcpStateName(fields[colState]),
			SendQ:  sendQ,
			Inode:  inode,
		})
	}

	return conns, nil
}

func tcpStateName(code string) string {
	if name, ok := tcpStates[strings.ToUpper(code)]; ok {
		return name
	}

	return "0x" + strings.ToUpper(code)
}

func decodeProcAddr(field string) (string, error) {
	colon := strings.LastIndex(field, ":")
	if colon == -1 {
		return "", fmt.Errorf("invalid proc address %q", field)
	}
	addrHex, portHex := field[:colon], field[colon+1:]

	port, err := strconv.ParseUint(portHex, hexBase, uint16Bits)
	if err != nil {
		return "", fmt.Errorf("invalid port %q: %w", portHex, err)
	}

	var ip net.IP
	switch len(addrHex) {
	case ipv4HexLen:
		ip, err = decodeHexChunkLE(addrHex)
	case ipv6HexLen:
		ip, err = decodeIPv6HexLE(addrHex)
	default:
		return "", fmt.Errorf("invalid proc ip %q", addrHex)
	}
	if err != nil {
		return "", err
	}

	return net.JoinHostPort(ip.String(), strconv.Itoa(int(port))), nil
}

func decodeHexChunkLE(chunk string) (net.IP, error) {
	ip := make(net.IP, len(chunk)/hexCharsPerByte)
	for i := range ip {
		end := len(chunk) - i*hexCharsPerByte
		b, err := hexByte(chunk[end-hexCharsPerByte : end])
		if err != nil {
			return nil, err
		}
		ip[i] = b
	}

	return ip, nil
}

func decodeIPv6HexLE(hexAddr string) (net.IP, error) {
	ip := make(net.IP, 0, ipv6ByteLen)
	for w := 0; w < ipv6Words; w++ {
		chunk, err := decodeHexChunkLE(hexAddr[w*ipv4HexLen : (w+1)*ipv4HexLen])
		if err != nil {
			return nil, err
		}
		ip = append(ip, chunk...)
	}

	return ip, nil
}

func hexByte(s string) (byte, error) {
	v, err := strconv.ParseUint(s, hexBase, uint8Bits)
	if err != nil {
		return 0, fmt.Errorf("invalid hex byte %q: %w", s, err)
	}

	return byte(v), nil
}
