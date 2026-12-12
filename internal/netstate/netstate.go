// Package netstate reports whether the machine is online and whether the
// connection looks like Wi-Fi, cellular or ethernet — needed for the clone
// policy (Wi-Fi => full clone, cellular => --depth 1) and for deciding when
// network-only actions (fetch/pull/push) are available.
//
// Design notes:
//   - Interface classification is heuristic (adapter names differ per OS)
//     and can be overridden in settings later; it never blocks.
//   - "Online" is confirmed with a short TCP dial to a probe address
//     (default: github.com:443 — the host RepoHub actually talks to).
//   - Everything is cacheable: the UI shows lastCheckedAt and treats stale
//     values as stale, never as errors (offline is not an error).
package netstate

import (
	"context"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"
)

// ConnectionKind classifies the active connection.
type ConnectionKind string

const (
	KindNone     ConnectionKind = "none"
	KindWifi     ConnectionKind = "wifi"
	KindCellular ConnectionKind = "cellular"
	KindEthernet ConnectionKind = "ethernet"
	KindUnknown  ConnectionKind = "unknown"
)

// Status is a point-in-time connectivity snapshot.
type Status struct {
	Online    bool           `json:"online"`
	Kind      ConnectionKind `json:"kind"`
	CheckedAt time.Time      `json:"checkedAt"`
	ProbeAddr string         `json:"probeAddr"`
	// InterfaceName is the adapter the classification came from.
	InterfaceName string `json:"interfaceName"`
	// Error is set when the probe failed (not a failure of the app — just
	// "offline"); kept for diagnostics.
	Error string `json:"error,omitempty"`
}

// Prober checks reachability of an address; swap in tests.
type Prober interface {
	Probe(ctx context.Context, addr string) error
}

// TCPProber dials TCP with the context deadline as timeout.
type TCPProber struct{}

// Probe dials addr (host:port).
func (TCPProber) Probe(ctx context.Context, addr string) error {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	return conn.Close()
}

// Monitor caches connectivity status and serves it without blocking the
// caller (Check runs the probe, Last returns whatever is known).
type Monitor struct {
	ProbeAddr string
	Timeout   time.Duration
	Prober    Prober

	mu   sync.Mutex
	last Status
}

// NewMonitor returns a monitor with defaults (github.com:443, 2s probe).
func NewMonitor() *Monitor {
	return &Monitor{
		ProbeAddr: "github.com:443",
		Timeout:   2 * time.Second,
		Prober:    TCPProber{},
	}
}

// Last returns the last known status (zero value when never checked).
func (m *Monitor) Last() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.last
}

// Check classifies interfaces and probes reachability. It respects ctx and
// never hangs longer than Timeout.
func (m *Monitor) Check(ctx context.Context) Status {
	kind, ifName := classifyInterfaces()
	st := Status{
		Online: false, Kind: kind, InterfaceName: ifName,
		CheckedAt: time.Now().UTC(), ProbeAddr: m.ProbeAddr,
	}
	if kind == KindNone {
		// No non-loopback interface: definitively offline.
		m.save(st)
		return st
	}
	timeout := m.Timeout
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	pctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	addr := m.ProbeAddr
	if addr == "" {
		addr = "github.com:443"
	}
	prober := m.Prober
	if prober == nil {
		prober = TCPProber{}
	}
	if err := prober.Probe(pctx, addr); err != nil {
		st.Error = err.Error()
	} else {
		st.Online = true
	}
	m.save(st)
	return st
}

func (m *Monitor) save(st Status) {
	m.mu.Lock()
	m.last = st
	m.mu.Unlock()
}

// classifyInterfaces inspects non-loopback interfaces and returns the best
// guess for the active connection kind plus the interface name it came from.
func classifyInterfaces() (ConnectionKind, string) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return KindUnknown, ""
	}
	best := KindNone
	name := ""
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		// Ignore interfaces without any address (still-down adapters).
		addrs, err := iface.Addrs()
		if err != nil || len(addrs) == 0 {
			continue
		}
		k := kindFromName(iface.Name)
		// Priority: wifi/cellular beat ethernet beats unknown.
		switch k {
		case KindWifi, KindCellular:
			return k, iface.Name
		case KindEthernet:
			if best != KindWifi && best != KindCellular {
				best, name = KindEthernet, iface.Name
			}
		default:
			if best == KindNone {
				best, name = KindUnknown, iface.Name
			}
		}
	}
	return best, name
}

// kindFromName maps adapter names to a connection kind. Patterns cover
// Windows ("Wi-Fi", "Ethernet", "Cellular"), Linux (wlan0, wlp3s0, enp0s3)
// and common USB-tethering names.
func kindFromName(n string) ConnectionKind {
	l := strings.ToLower(n)
	switch {
	case containsAny(l, "wi-fi", "wifi", "wlan", "wlp", "wireless", "802.11"):
		return KindWifi
	case containsAny(l, "cellular", "mobile", "wwan", "rndis", "tether", "hotspot", "qmi", "mbim"):
		return KindCellular
	case containsAny(l, "ethernet", "eth", "enp", "ens", "eno", "lan", "virtio", "hyper-v", "vmnet", "bridge"):
		return KindEthernet
	default:
		return KindUnknown
	}
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// DepthFor applies the clone policy for a connection kind: returns the
// clone depth (0 = full clone).
func DepthFor(policyWifiDepth, policyCellularDepth int, kind ConnectionKind) int {
	switch kind {
	case KindCellular:
		return policyCellularDepth
	case KindWifi, KindEthernet, KindUnknown:
		// Ethernet and unknown count as unmetered: full clone.
		return policyWifiDepth
	default:
		return policyWifiDepth
	}
}

// LocalIPv4 returns the first non-loopback IPv4 address (for the terminal
// banner of repohub serve); "" when none is found.
func LocalIPv4() (string, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "", err
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			if v4 := ipnet.IP.To4(); v4 != nil && !v4.IsLoopback() {
				return v4.String(), nil
			}
		}
	}
	return "", fmt.Errorf("no non-loopback IPv4 address")
}
