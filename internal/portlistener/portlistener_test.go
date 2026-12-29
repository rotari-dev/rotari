package portlistener

import (
	"errors"
	"net"
	"os"
	"reflect"
	"runtime"
	"testing"
)

func listener(ip string, own bool, pid int) Listener {
	return Listener{Port: 8000, IP: net.ParseIP(ip), Own: own, PID: pid}
}

func TestStatusOf(t *testing.T) {
	t.Parallel()
	both, v4, v6 := []string{"127.0.0.1", "::1"}, []string{"127.0.0.1"}, []string{"::1"}
	for name, test := range map[string]struct {
		listeners []Listener
		want      Status
	}{
		"nothing":                     {nil, Status{State: Stopped}},
		"own on IPv4":                 {[]Listener{listener("127.0.0.1", true, 5)}, Status{State: Running, Addresses: v4, PID: 5}},
		"own on IPv6":                 {[]Listener{listener("::1", true, 5)}, Status{State: Running, Addresses: v6, PID: 5}},
		"own on every IPv4":           {[]Listener{listener("0.0.0.0", true, 5)}, Status{State: Running, Addresses: v4, PID: 5}},
		"own on every address":        {[]Listener{listener("::", true, 5)}, Status{State: Running, Addresses: both, PID: 5}},
		"another's":                   {[]Listener{listener("0.0.0.0", false, 0)}, Status{State: Unavailable}},
		"another's beside own":        {[]Listener{listener("127.0.0.1", true, 5), listener("0.0.0.0", false, 0)}, Status{State: Unavailable}},
		"another's on IPv4 only":      {[]Listener{listener("127.0.0.1", false, 0), listener("::1", true, 5)}, Status{State: Running, Addresses: v6, PID: 5}},
		"own of another port":         {[]Listener{{Port: 8001, IP: net.IPv4zero, Own: true}}, Status{State: Stopped}},
		"own, whose holder is hidden": {[]Listener{listener("127.0.0.1", true, 0)}, Status{State: Running, Addresses: v4}},
	} {
		if got := statusOf(test.listeners, 8000); !reflect.DeepEqual(got, test.want) {
			t.Errorf("%s: %+v, want %+v", name, got, test.want)
		}
	}
}

func TestLookupFindsThisProcess(t *testing.T) {
	t.Parallel()
	open, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer open.Close()
	closed, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port, free := open.Addr().(*net.TCPAddr).Port, closed.Addr().(*net.TCPAddr).Port
	closed.Close()
	statuses, err := Lookup(port, free)
	if err != nil {
		if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	if got := statuses[port]; got.State != Running || got.PID != os.Getpid() || !got.Reaches("127.0.0.1") || got.Reaches("::1") {
		t.Errorf("a port of this process = %+v", got)
	}
	if got := statuses[free]; got.State == Running && got.PID == os.Getpid() {
		t.Errorf("a closed port = %+v", got)
	}
}

func TestParseLsof(t *testing.T) {
	t.Parallel()
	output := "p100\nf5\nn127.0.0.1:8000\np200\nf6\nn*:8000\nf7\nn[::1]:8000\np300\nf8\nn127.0.0.1:9000\nf9\nn10.0.0.1:8000\np400\n"
	groups := map[int]int{100: 100, 200: 7}
	groupOf := func(pid int) (int, error) {
		if pgid, ok := groups[pid]; ok {
			return pgid, nil
		}
		return 0, errors.New("no such process")
	}
	got, err := parseLsof([]byte(output), []int{8000}, groupOf)
	if err != nil {
		t.Fatal(err)
	}
	want := []Listener{
		{Port: 8000, IP: net.ParseIP("127.0.0.1"), Own: true, PID: 100, PGID: 100},
		{Port: 8000, IP: net.IPv4zero, Own: true, PID: 200, PGID: 7},
		{Port: 8000, IP: net.ParseIP("::1"), Own: true, PID: 200, PGID: 7},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseLsof() = %+v, want %+v", got, want)
	}
}

func TestNetstatShowsOthersSockets(t *testing.T) {
	t.Parallel()
	output := `Active Internet connections (including servers)
Proto Recv-Q Send-Q  Local Address          Foreign Address        (state)
tcp4       0      0  127.0.0.1.8000         *.*                    LISTEN
tcp4       0      0  127.0.0.1.8000         127.0.0.1.50000        ESTABLISHED
tcp46      0      0  *.8001                 *.*                    LISTEN
tcp6       0      0  ::1.8002               *.*                    LISTEN
tcp4       0      0  10.0.0.1.8002          *.*                    LISTEN
tcp4       0      0  *.9000                 *.*                    LISTEN
`
	all := parseNetstat([]byte(output), []int{8000, 8001, 8002})
	want := []Listener{
		{Port: 8000, IP: net.ParseIP("127.0.0.1")},
		{Port: 8001, IP: net.IPv6unspecified},
		{Port: 8002, IP: net.ParseIP("::1")},
	}
	if !reflect.DeepEqual(all, want) {
		t.Fatalf("parseNetstat() = %+v, want %+v", all, want)
	}
	own := []Listener{
		{Port: 8000, IP: net.ParseIP("127.0.0.1"), Own: true, PID: 5},
		{Port: 8001, IP: net.IPv4zero, Own: true, PID: 6},
	}
	joined := addForeign(own, all)
	for port, state := range map[int]State{8000: Running, 8001: Running, 8002: Unavailable} {
		if got := statusOf(joined, port); got.State != state {
			t.Errorf("port %d = %+v, want %s", port, got, state)
		}
	}
}
