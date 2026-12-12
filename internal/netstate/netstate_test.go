package netstate

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeProber struct{ err error }

func (f fakeProber) Probe(ctx context.Context, addr string) error { return f.err }

func TestKindFromName(t *testing.T) {
	cases := map[string]ConnectionKind{
		"Wi-Fi":           KindWifi,
		"WLAN":            KindWifi,
		"wlan0":           KindWifi,
		"wlp3s0":          KindWifi,
		"Ethernet":        KindEthernet,
		"eth0":            KindEthernet,
		"enp0s3":          KindEthernet,
		"Cellular":        KindCellular,
		"WWAN0":           KindCellular,
		"USB Tethering":   KindCellular,
		"Loopback":        KindUnknown,
		"vEthernet (foo)": KindEthernet,
	}
	for name, want := range cases {
		if got := kindFromName(name); got != want {
			t.Errorf("kindFromName(%q) = %s, want %s", name, got, want)
		}
	}
}

func TestCheckOnline(t *testing.T) {
	m := NewMonitor()
	m.Prober = fakeProber{err: nil}
	st := m.Check(context.Background())
	if !st.Online {
		t.Fatalf("expected online: %+v", st)
	}
	if st.CheckedAt.IsZero() {
		t.Fatal("CheckedAt not set")
	}
	if m.Last().CheckedAt.IsZero() {
		t.Fatal("Last not cached")
	}
}

func TestCheckOffline(t *testing.T) {
	m := NewMonitor()
	m.Prober = fakeProber{err: errors.New("no route to host")}
	st := m.Check(context.Background())
	if st.Online {
		t.Fatalf("expected offline: %+v", st)
	}
	if st.Error == "" {
		t.Fatal("expected diagnostic error")
	}
}

func TestCheckRespectsTimeout(t *testing.T) {
	m := NewMonitor()
	m.Timeout = 50 * time.Millisecond
	m.Prober = slowProber{}
	start := time.Now()
	st := m.Check(context.Background())
	if time.Since(start) > 2*time.Second {
		t.Fatal("probe hung")
	}
	if st.Online {
		t.Fatal("slow probe should be offline")
	}
}

type slowProber struct{}

func (slowProber) Probe(ctx context.Context, addr string) error {
	<-ctx.Done()
	return ctx.Err()
}

func TestDepthFor(t *testing.T) {
	// policy: wifi full (0), cellular depth 1
	if d := DepthFor(0, 1, KindWifi); d != 0 {
		t.Fatalf("wifi depth = %d", d)
	}
	if d := DepthFor(0, 1, KindCellular); d != 1 {
		t.Fatalf("cellular depth = %d", d)
	}
	if d := DepthFor(0, 1, KindEthernet); d != 0 {
		t.Fatalf("ethernet depth = %d", d)
	}
	// custom policy: wifi depth 1 (bandwidth cap), cellular 1
	if d := DepthFor(1, 1, KindWifi); d != 1 {
		t.Fatalf("wifi depth = %d", d)
	}
}
