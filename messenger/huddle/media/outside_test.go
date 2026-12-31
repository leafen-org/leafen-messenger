package media

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/livekit/protocol/livekit"
	"github.com/pion/turn/v5"

	"leafen.org/leafen/internal/mediadoor"
)

// TestNamed reads what an administrator may write in the two settings, and
// says what of it is none.
func TestNamed(t *testing.T) {
	alone := []Trouble{{AddressSetting, AddressAlone, ""}}
	for _, one := range []struct {
		port, address string
		opens         int
		told          string
		names         []string
		wrong         []Trouble
	}{
		{"", "", 0, "", nil, nil},
		{" 7882 ", "203.0.113.5", 7882, "203.0.113.5", nil, nil},
		{"7882", "", 7882, "", nil, nil},
		{"7882", "203.0.113.5, [2001:db8::5]", 7882, "203.0.113.5 2001:db8::5", nil, nil},
		{"7882", "2001:db8::5 calls.example.test.", 7882, "2001:db8::5", []string{"calls.example.test"}, nil},
		{"7882", "10.0.0.7", 7882, "10.0.0.7", nil, nil},
		{"", "203.0.113.5", 0, "203.0.113.5", nil, alone},
		{"", "calls.example.test", 0, "", []string{"calls.example.test"}, alone},
		{"70000", "", 0, "", nil, []Trouble{{PortSetting, PortUnread, "70000"}}},
		{"07882", "", 0, "", nil, []Trouble{{PortSetting, PortUnread, "07882"}}},
		{"+7882", "", 0, "", nil, []Trouble{{PortSetting, PortUnread, "+7882"}}},
		{"7882-7890", "203.0.113.5", 0, "203.0.113.5", nil, []Trouble{{PortSetting, PortUnread, "7882-7890"}}},
		{"0", "", 0, "", nil, []Trouble{{PortSetting, PortUnread, "0"}}},
		{"7882", "https://calls.example.test", 7882, "", nil, []Trouble{{AddressSetting, AddressUnread, "https://calls.example.test"}}},
		{"7882", "203.0.113.5:7882", 7882, "", nil, []Trouble{{AddressSetting, AddressUnread, "203.0.113.5:7882"}}},
		{"7882", "127.0.0.1,0.0.0.0", 7882, "", nil, []Trouble{{AddressSetting, AddressUnread, "127.0.0.1"}, {AddressSetting, AddressUnread, "0.0.0.0"}}},
		{"7882", "300.1.2.3", 7882, "", nil, []Trouble{{AddressSetting, AddressUnread, "300.1.2.3"}}},
		{"7882", "203.0.113.5,203.0.113.6", 7882, "203.0.113.5", nil, []Trouble{{AddressSetting, AddressSpare, "203.0.113.6"}}},
	} {
		got := Named(one.port, one.address)
		told := []string{}
		for _, at := range got.addresses {
			told = append(told, at.String())
		}
		if got.port != one.opens || strings.Join(told, " ") != one.told || !slices.Equal(got.names, one.names) || !slices.Equal(got.wrong, one.wrong) {
			t.Errorf("%q and %q: %+v", one.port, one.address, got)
		}
		for _, trouble := range got.wrong {
			if !strings.Contains(trouble.String(), trouble.Setting) {
				t.Errorf("said without its setting: %s", trouble)
			}
		}
	}
}

// TestToldNothing: with neither setting LiveKit is told what it always was,
// and one of this computer's own addresses isn't told a second time.
func TestToldNothing(t *testing.T) {
	if got := nodeIP(nil); got != "::1" {
		t.Errorf("told nothing: %q", got)
	}
	if got := nodeIP(Named("7882", "203.0.113.5").addresses); got != "203.0.113.5,::1" {
		t.Errorf("of IPv4: %q", got)
	}
	if got := nodeIP(Named("7882", "203.0.113.5 2001:db8::5").addresses); got != "203.0.113.5,2001:db8::5" {
		t.Errorf("of both: %q", got)
	}
	addresses, err := net.InterfaceAddrs()
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range addresses {
		if at, _, err := net.ParseCIDR(one.String()); err == nil && at.To4() != nil && !at.IsLoopback() {
			if got := nodeIP(Named("7882", at.String()).addresses); got != "::1" {
				t.Errorf("this computer's own %s: %q", at, got)
			}
		}
	}
}

// port is a port of UDP free on every address of this computer's.
func port(t *testing.T) int {
	t.Helper()
	free, err := free("udp", false)
	if err != nil {
		t.Fatal(err)
	}
	return free
}

func begun(t *testing.T, server *Server) *running {
	t.Helper()
	t.Cleanup(server.Stop)
	if _, err := server.Join("R1", "U1", "Ada", "http://127.0.0.1:1"); err != nil {
		t.Fatal(err)
	}
	return server.now()
}

// comes says whether someone comes to a LiveKit's media by the server's own door.
func comes(t *testing.T, server *Server) bool {
	t.Helper()
	page := httptest.NewUnstartedServer(http.NotFoundHandler())
	page.Listener = mediadoor.Split(page.Listener)
	page.Start()
	defer page.Close()
	place, err := server.Join("R1", "U1", "Ada", page.URL)
	if err != nil {
		t.Fatal(err)
	}
	address := strings.TrimPrefix(page.URL, "http://")
	conn, err := net.Dial("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	client, err := turn.NewClient(&turn.ClientConfig{TURNServerAddr: address, Conn: turn.NewSTUNConn(conn), Username: place.Ways[0].Username, Password: place.Ways[0].Credential, Realm: "leafen"})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if err := client.Listen(); err != nil {
		t.Fatal(err)
	}
	relay, err := client.Allocate()
	if err != nil {
		return false
	}
	defer relay.Close()
	_, err = relay.WriteTo([]byte("hello"), &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: server.now().media})
	return err == nil
}

// TestPortNamed: calls come by the port an administrator named each time
// LiveKit starts, on this computer's network; on a server this computer alone
// reaches they don't, until others do.
func TestPortNamed(t *testing.T) {
	server, alone := New(), true
	server.OnlyHere = func() bool { return alone }
	number := port(t)
	server.Outside = Named(strconv.Itoa(number), "203.0.113.5")
	if run := begun(t, server); !run.here || run.media == number {
		t.Fatalf("on a server this computer alone reaches: %d, here %v", run.media, run.here)
	}
	if got := server.Troubles(t.Context()); len(got) != 0 {
		t.Errorf("said there: %v", got)
	}
	alone = false
	for turn := range 3 {
		if run := begun(t, server); run.here || run.media != number {
			t.Fatalf("turn %d: %d, not %d", turn, run.media, number)
		}
		if conn, err := net.ListenPacket("udp4", ":"+strconv.Itoa(number)); err == nil {
			_ = conn.Close()
			t.Fatal("nothing listens at it")
		}
		if got := server.Troubles(t.Context()); len(got) != 0 {
			t.Errorf("turn %d says %v", turn, got)
		}
		// The next one starts as the last lets it go.
		server.Stop()
	}
}

// TestPortTaken: a port another program has open is said and no other is
// opened on the network in its place: people come by the door, and by the
// port once it is free. A port let go of a moment later is waited for.
func TestPortTaken(t *testing.T) {
	other, err := net.ListenPacket("udp4", ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	number := other.LocalAddr().(*net.UDPAddr).Port
	server := New()
	server.Outside = Named(strconv.Itoa(number), "203.0.113.5")
	server.taken = time.Now().Add(-patience)
	run := begun(t, server)
	if !run.here || run.media == number {
		t.Fatalf("it goes by %d, here %v", run.media, run.here)
	}
	if conn, err := net.ListenPacket("udp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(run.media))); err == nil {
		_ = conn.Close()
		t.Fatal("its own isn't open")
	}
	if !comes(t, server) {
		t.Error("nobody comes by the door")
	}
	want := []Trouble{{PortSetting, PortTaken, strconv.Itoa(number)}}
	if got := server.Troubles(t.Context()); !slices.Equal(got, want) {
		t.Errorf("said: %v", got)
	}
	_ = other.Close()
	if got := server.Troubles(t.Context()); len(got) != 0 {
		t.Errorf("said once it is free: %v", got)
	}
	if run := begun(t, server); run.here || run.media != number {
		t.Fatalf("once it is free: %d", run.media)
	}
	server.Stop()

	// The server before this one lets it go a little later.
	before, err := net.ListenPacket("udp4", ":"+strconv.Itoa(number))
	for ; err != nil; before, err = net.ListenPacket("udp4", ":"+strconv.Itoa(number)) {
		time.Sleep(20 * time.Millisecond)
	}
	time.AfterFunc(700*time.Millisecond, func() { _ = before.Close() })
	next := New()
	next.Outside = Named(strconv.Itoa(number), "")
	next.Look(t.Context())
	if run := begun(t, next); run.media != number {
		t.Fatalf("after the one before: %d", run.media)
	}
}

// TestPortTakenInACall: a call that began without the port goes on as it is
// while the port comes free.
func TestPortTakenInACall(t *testing.T) {
	other, err := net.ListenPacket("udp4", ":0")
	if err != nil {
		t.Fatal(err)
	}
	server := New()
	server.Outside = Named(strconv.Itoa(other.LocalAddr().(*net.UDPAddr).Port), "")
	server.taken = time.Now().Add(-patience)
	run := begun(t, server)
	ctx, err := run.asAdministrator(t.Context(), "R1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := run.rooms.CreateRoom(ctx, &livekit.CreateRoomRequest{Name: "R1"}); err != nil {
		t.Fatal(err)
	}
	_ = other.Close()
	if begun(t, server) != run {
		t.Fatal("a call going on was cut")
	}
	server.End(context.Background(), "R1")
}

// TestAddressFound: a name's address that is another now, or found since, is
// told from the next call on, not in one that goes on.
func TestAddressFound(t *testing.T) {
	server := New()
	server.Outside = Named(strconv.Itoa(port(t)), "calls.invalid")
	is := func(address string, unfound ...string) {
		server.naming.Lock()
		defer server.naming.Unlock()
		server.found = found{addresses: Named("1", address).addresses, unfound: unfound, at: time.Now()}
	}
	is("", "calls.invalid")
	first := begun(t, server)
	if first.told != "::1" || begun(t, server) != first {
		t.Fatalf("unfound: %q", first.told)
	}
	is("203.0.113.5")
	second := begun(t, server)
	if second.told != "203.0.113.5,::1" || second.media != server.Outside.port || begun(t, server) != second {
		t.Fatalf("found since: %q by %d", second.told, second.media)
	}
	// Not found for a moment: it goes on by the one it has.
	if is("", "calls.invalid"); begun(t, server) != second {
		t.Fatal("begun anew for a name that couldn't be asked for")
	}
}

// TestNameUnfound: a name with no address now is said, and keeps no call
// from starting.
func TestNameUnfound(t *testing.T) {
	server := New()
	server.Outside = Named(strconv.Itoa(port(t)), "calls.invalid")
	if run := begun(t, server); run.media != server.Outside.port {
		t.Fatalf("it goes by %d", run.media)
	}
	if got := server.Troubles(t.Context()); !slices.Equal(got, []Trouble{{AddressSetting, AddressUnfound, "calls.invalid"}}) {
		t.Errorf("said: %v", got)
	}
}
