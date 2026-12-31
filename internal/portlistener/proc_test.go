package portlistener

import (
	"fmt"
	"net"
	"reflect"
	"strings"
	"testing"
)

func TestParseProcIP(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"0100007F":                         "127.0.0.1",
		"00000000":                         "0.0.0.0",
		"0000000000000000FFFF00000100007F": "::ffff:127.0.0.1",
		"00000000000000000000000001000000": "::1",
	} {
		ip, err := parseProcIP(text)
		if err != nil || !ip.Equal(net.ParseIP(want)) {
			t.Errorf("parseProcIP(%q) = %v, %v; want %s", text, ip, err, want)
		}
	}
}

// procTable is a /proc/net/tcp with one line for each "IP:PORT STATE USER".
func procTable(sockets ...string) string {
	table := "  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode\n"
	for index, socket := range sockets {
		fields := strings.Fields(socket)
		table += fmt.Sprintf("%4d: %s 00000000:0000 %s 00000000:00000000 00:00000000 00000000 %5s        0 %d 1 0000000000000000 100 0 0 10 0\n", index, fields[0], fields[1], fields[2], 1000+index)
	}
	return table
}

// Another host's tables are judged as this one's: every socket that could answer must be
// this user's, and what cannot be read whole says nothing.
func TestStatusFromProc(t *testing.T) {
	t.Parallel()
	const (
		own, other = " 0A 1234", " 0A 5678"
		loopback   = "0100007F:22B8"
		any4       = "00000000:22B8"
		loopback6  = "00000000000000000000000001000000:22B8"
		any6       = "00000000000000000000000000000000:22B8"
	)
	both := []string{"127.0.0.1", "::1"}
	for name, test := range map[string]struct {
		tcp, tcp6 string
		want      Status
	}{
		"own":                              {procTable(loopback+own, "0100007F:22B9"+other), procTable(), Status{State: Running, Addresses: both[:1]}},
		"own, no tcp6":                     {procTable(any4 + own), "", Status{State: Running, Addresses: both[:1]}},
		"another user's":                   {procTable(loopback + other), procTable(), Status{State: Unavailable}},
		"both on one number":               {procTable(loopback+own, any4+other), procTable(), Status{State: Unavailable}},
		"own, and another's on every IPv6": {procTable(loopback + own), procTable(any6 + other), Status{State: Unavailable}},
		"own beside another's":             {procTable(loopback + other), procTable(loopback6 + own), Status{State: Running, Addresses: both[1:]}},
		"IPv6 only":                        {procTable(), procTable(loopback6 + own), Status{State: Running, Addresses: both[1:]}},
		"every IPv6 address":               {procTable(), procTable(any6 + own), Status{State: Running, Addresses: []string{"::1", "127.0.0.1"}}},
		"none":                             {procTable("0100007F:22B9" + own), procTable(), Status{State: Stopped}},
		"a connection, not a listener":     {procTable(loopback + " 01 1234"), procTable(), Status{State: Stopped}},
		"another address of the host":      {procTable("0500000A:22B8" + own), procTable(), Status{State: Stopped}},
	} {
		if got, err := StatusFromProc(test.tcp, test.tcp6, 1234, 8888); err != nil || !reflect.DeepEqual(got, test.want) {
			t.Errorf("%s = %+v, %v; want %+v", name, got, err, test.want)
		}
	}
	whole := procTable(loopback+own, any4+other)
	for name, test := range map[string][2]string{
		"nothing":        {"", procTable()},
		"no header":      {"cat: /proc/net/tcp: No such file or directory\n", ""},
		"cut off":        {whole[:len(whole)-70], ""},
		"cut off tcp6":   {procTable(), whole[:len(whole)-70]},
		"a bad address":  {procTable("01007F:22B8" + own), ""},
		"a bad port":     {procTable("0100007F:XY" + own), ""},
		"a line too few": {procTable() + "x\n", ""},
	} {
		if got, err := StatusFromProc(test[0], test[1], 1234, 8888); err == nil {
			t.Errorf("%s = %+v, want an error", name, got)
		}
	}
}
