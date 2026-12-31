package media

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/net/idna"

	"leafen.org/leafen/internal/outbound"
	"leafen.org/leafen/leafen-messenger/messenger/guard"
)

// The two settings of a server's start by which a call's sound and pictures
// come straight to it from other networks: the one port of UDP they come by,
// which a firewall or a cluster can then let through, and the address people
// find it at there. Neither is needed. With neither its media come by a port
// that is free as they start and by the addresses this computer knows of
// itself, and whoever those don't reach comes by the server's own door
// (openDoor); with either that door stays, for whoever these don't reach.
const (
	PortSetting    = "LEAFEN_CALLS_UDP_PORT"
	AddressSetting = "LEAFEN_CALLS_PUBLIC_ADDRESS"
)

// Outside is what those two settings say.
type Outside struct {
	port int
	// addresses and names are the ones written, in their order.
	addresses []netip.Addr
	names     []string
	wrong     []Trouble
}

// A Trouble is what of the settings the server can't go by, for whoever
// administers it: Setting is whose, Value what is written there.
type Trouble struct{ Setting, Problem, Value string }

// What a Trouble may be.
const (
	// PortUnread is no number of a port.
	PortUnread = "portUnread"
	// PortTaken is a port another program has open.
	PortTaken = "portTaken"
	// PortClosed is one this server may not open, or can't.
	PortClosed = "portClosed"
	// AddressUnread is no address or name others can come by.
	AddressUnread = "addressUnread"
	// AddressSpare is one more than the one of IPv4 and the one of IPv6.
	AddressSpare = "addressSpare"
	// AddressUnfound is a name with no such address now.
	AddressUnfound = "addressUnfound"
	// AddressAlone is an address without a port, which then changes.
	AddressAlone = "addressAlone"
)

// String says a trouble in the server's log.
func (trouble Trouble) String() string {
	goes := " Calls go on by the server's own address meanwhile."
	switch trouble.Problem {
	case PortUnread:
		return fmt.Sprintf("%s is %q, which is no port from 1 to 65535, so calls don't use it."+goes, trouble.Setting, trouble.Value)
	case PortTaken:
		return fmt.Sprintf("Another program has UDP port %s open, so calls can't use it (%s)."+goes+" They use it from the next call on once it is free.", trouble.Value, trouble.Setting)
	case PortClosed:
		return fmt.Sprintf("This server couldn't open UDP port %s, so calls can't use it (%s)."+goes, trouble.Value, trouble.Setting)
	case AddressUnread:
		return fmt.Sprintf("%s has %q, which is no IP address or host name others can come by, so calls don't tell it.", trouble.Setting, trouble.Value)
	case AddressSpare:
		return fmt.Sprintf("%s takes one IPv4 and one IPv6 address; %q is one more, so calls don't tell it.", trouble.Setting, trouble.Value)
	case AddressUnfound:
		return fmt.Sprintf("%q in %s has no address others can come by now, so calls don't tell it.", trouble.Value, trouble.Setting)
	}
	return fmt.Sprintf("%s is set without %s: the port calls come by then changes as they start, and no firewall knows it. Set both.", AddressSetting, PortSetting)
}

// Named reads the two settings as they are written. What it can't read is
// left out and said (Troubles); it never keeps the server from starting.
func Named(port, address string) Outside {
	outside := Outside{}
	if port = strings.TrimSpace(port); port != "" {
		// Written as a number is: a launcher that publishes the port reads "07882" as none (scripts/run-self-hosted.sh).
		if number, err := strconv.Atoi(port); err == nil && number > 0 && number < 1<<16 && strconv.Itoa(number) == port {
			outside.port = number
		} else {
			outside.wrong = append(outside.wrong, Trouble{PortSetting, PortUnread, port})
		}
	}
	for _, one := range strings.FieldsFunc(address, func(r rune) bool { return r == ',' || r == ';' || r == ' ' || r == '\t' || r == '\n' }) {
		if at, err := netip.ParseAddr(strings.Trim(one, "[]")); err == nil {
			at = at.Unmap()
			switch {
			case !reachable(at):
				outside.wrong = append(outside.wrong, Trouble{AddressSetting, AddressUnread, one})
			case slices.ContainsFunc(outside.addresses, func(other netip.Addr) bool { return other.Is4() == at.Is4() }):
				outside.wrong = append(outside.wrong, Trouble{AddressSetting, AddressSpare, one})
			default:
				outside.addresses = append(outside.addresses, at)
			}
			continue
		}
		name, err := idna.Lookup.ToASCII(strings.TrimSuffix(one, "."))
		last := name[strings.LastIndexByte(name, '.')+1:]
		if _, number := strconv.Atoi(last); err != nil || last == "" || number == nil {
			outside.wrong = append(outside.wrong, Trouble{AddressSetting, AddressUnread, one})
			continue
		}
		outside.names = append(outside.names, name)
	}
	if outside.port == 0 && len(outside.wrong) == 0 && len(outside.addresses)+len(outside.names) > 0 {
		outside.wrong = append(outside.wrong, Trouble{AddressSetting, AddressAlone, ""})
	}
	return outside
}

// reachable says whether others can come by an address at all: a private one
// is its network's people's to come by.
func reachable(at netip.Addr) bool {
	return at.IsValid() && at.Zone() == "" && !at.IsUnspecified() && !at.IsLoopback() && !at.IsMulticast() && !at.IsLinkLocalUnicast() &&
		at != netip.AddrFrom4([4]byte{255, 255, 255, 255})
}

// naming is how long asking what a name's address is may take, and named how
// long what was found holds.
const (
	naming = 3 * time.Second
	named  = time.Minute
)

// found is what the settings' addresses are now: at most one of IPv4 and one
// of IPv6, and the names that have none.
type found struct {
	addresses []netip.Addr
	unfound   []string
	at        time.Time
}

// find asks for the names' addresses. Nobody but the resolver this computer
// uses is asked.
func (outside Outside) find(ctx context.Context) found {
	now := found{addresses: slices.Clone(outside.addresses), at: time.Now()}
	ctx, cancel := context.WithTimeout(ctx, naming)
	defer cancel()
	for _, name := range outside.names {
		// dropped read: a name that couldn't be asked for has no address now, which is said
		has, _ := net.DefaultResolver.LookupNetIP(ctx, "ip", name)
		has = slices.DeleteFunc(has, func(at netip.Addr) bool { return !reachable(at.Unmap()) })
		if len(has) == 0 {
			now.unfound = append(now.unfound, name)
		}
		for _, at := range has {
			at = at.Unmap()
			if !slices.ContainsFunc(now.addresses, func(other netip.Addr) bool { return other.Is4() == at.Is4() }) {
				now.addresses = append(now.addresses, at)
			}
		}
	}
	return now
}

// nodeIP is what LiveKit is told its address is (start): those found, and of
// a family with none this computer's own.
func nodeIP(told []netip.Addr) string {
	// One of this computer's is told as it is, by the port that answers at it.
	// Told here too, it could be said of another of its ports, whichever came
	// first by chance, and the real one would answer nobody.
	own := map[netip.Addr]bool{}
	// dropped read: its own addresses unread, those named are told as they are
	addresses, _ := net.InterfaceAddrs()
	for _, one := range addresses {
		if prefix, err := netip.ParsePrefix(one.String()); err == nil {
			own[prefix.Addr().Unmap()] = true
		}
	}
	four, six := "", "::1"
	for _, at := range told {
		switch {
		case own[at]:
		case at.Is4():
			four = at.String() + ","
		default:
			six = at.String()
		}
	}
	return four + six
}

// opens says why the port the settings name can't be opened on this
// computer's network now; nil where it can, or they name none.
func (outside Outside) opens() error {
	if outside.port == 0 {
		return nil
	}
	for _, network := range []string{"udp4", "udp6"} {
		conn, err := net.ListenPacket(network, net.JoinHostPort("", strconv.Itoa(outside.port)))
		if err == nil {
			_ = conn.Close()
		} else if network == "udp4" || taken(err) {
			return err
		}
	}
	return nil
}

// patience is how long a port another has open is waited for: the server
// before this one, or the calls before these, are letting it go.
const patience = 5 * time.Second

// awaitPort is opens, once a port just seen taken had its time to be let go.
// It holds the server's lock.
func (server *Server) awaitPort() error {
	for {
		err := server.Outside.opens()
		if err == nil {
			server.taken = time.Time{}
			return nil
		}
		if server.taken.IsZero() {
			server.taken = time.Now()
		}
		if !taken(err) || time.Since(server.taken) >= patience {
			return err
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// here says whether this computer alone reaches the server.
func (server *Server) here() bool { return server.OnlyHere != nil && server.OnlyHere() }

// stale says whether others would come to LiveKit otherwise, begun now: it
// began for this computer alone, or without the port named, which is free
// now; or a name's address is another, or found since.
func (server *Server) stale(run *running) bool {
	if run.here {
		return time.Since(server.refused) > again && server.Outside.opens() == nil
	}
	now := server.find(context.Background())
	return len(now.unfound) == 0 && nodeIP(now.addresses) != run.told
}

// find is what the settings' addresses are.
func (server *Server) find(ctx context.Context) found {
	server.naming.Lock()
	defer server.naming.Unlock()
	if time.Since(server.found.at) > named {
		server.found = server.Outside.find(ctx)
	}
	return server.found
}

// Troubles are what the server can't go by of its two settings now: none
// where it goes by them, has none, or this computer alone reaches it.
func (server *Server) Troubles(ctx context.Context) []Trouble {
	if server.here() {
		return nil
	}
	troubles := slices.Clone(server.Outside.wrong)
	if server.Outside.port != 0 {
		// Whoever holds the lock starts it or waits for the port: what was seen last is said.
		if server.mu.TryLock() {
			var err error
			if server.started == nil || server.started.here {
				err = server.Outside.opens()
			}
			// One LiveKit wouldn't start by, though it opens, is said as it was then.
			if err != nil || server.started == nil || !server.started.here || server.refused.IsZero() {
				server.shutPort.Store(&err)
			}
			server.mu.Unlock()
		}
		if err := server.shutPort.Load(); err != nil && *err != nil {
			troubles = append(troubles, portTrouble(server.Outside.port, *err))
		}
	}
	for _, name := range server.find(ctx).unfound {
		troubles = append(troubles, Trouble{AddressSetting, AddressUnfound, name})
	}
	return troubles
}

func portTrouble(port int, why error) Trouble {
	problem := PortClosed
	if taken(why) {
		problem = PortTaken
	}
	return Trouble{PortSetting, problem, strconv.Itoa(port)}
}

// Look says in the server's log, as it starts, what it can't go by of its two
// settings: someone who administers it reads it there before anyone calls.
func (server *Server) Look(ctx context.Context) {
	if server.here() || server.Outside.port == 0 && len(server.Outside.wrong)+len(server.Outside.addresses)+len(server.Outside.names) == 0 {
		return
	}
	server.mu.Lock()
	if server.started == nil {
		// dropped read: said below with the rest
		_ = server.awaitPort()
	}
	server.mu.Unlock()
	for _, trouble := range server.Troubles(ctx) {
		guard.Logged().Warn(trouble.String())
	}
	for _, at := range server.find(ctx).addresses {
		if !outbound.Public(at) {
			guard.Logged().Info(fmt.Sprintf("Calls tell people the address %s (%s), which is none of the public internet's: only those whose network reaches it come straight to it.", at, AddressSetting))
		}
	}
}

// taken says whether a port couldn't be opened because another has it open;
// Windows has a number of its own for it.
func taken(err error) bool {
	var why syscall.Errno
	return errors.As(err, &why) && (why == syscall.EADDRINUSE || runtime.GOOS == "windows" && why == 10048)
}
