package hub

import (
	"net/netip"
	"sync"
	"testing"
	"time"
)

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func newClock() *fakeClock { return &fakeClock{t: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)} }

func addr(s string) netip.Addr { return netip.MustParseAddr(s) }

func TestIPBlockedAfterTenFailures(t *testing.T) {
	c := newClock()
	l := newLoginLimiter(c.now)
	ip := addr("203.0.113.5")
	for i := 0; i < 10; i++ {
		if ok, _ := l.Allow(ip, "user"+string(rune('a'+i))); !ok {
			t.Fatalf("attempt %d refused", i+1)
		}
	}
	ok, retry := l.Allow(ip, "someone")
	if ok || retry < 14*time.Minute || retry > 15*time.Minute {
		t.Fatalf("after 10 failures: ok=%v retry=%v", ok, retry)
	}
	if ok, _ := l.Allow(addr("203.0.113.6"), "someone"); !ok {
		t.Fatal("another address was blocked too")
	}
	c.add(15 * time.Minute)
	if ok, _ := l.Allow(ip, "someone"); !ok {
		t.Fatal("still blocked after 15 minutes")
	}
}

func TestAccountThrottledAfterFiveFailures(t *testing.T) {
	c := newClock()
	l := newLoginLimiter(c.now)
	for i := 0; i < 5; i++ {
		ip := addr("198.51.100." + string(rune('1'+i)))
		if ok, _ := l.Allow(ip, "Alice"); !ok {
			t.Fatalf("attempt %d refused", i+1)
		}
	}
	other := addr("192.0.2.77")
	ok, retry := l.Allow(other, "alice")
	if ok || retry <= 0 || retry > time.Minute {
		t.Fatalf("throttled account: ok=%v retry=%v", ok, retry)
	}
	c.add(time.Minute)
	if ok, _ := l.Allow(other, "alice"); !ok {
		t.Fatal("no attempt allowed after a minute")
	}
	if ok, _ := l.Allow(other, "alice"); ok {
		t.Fatal("second attempt within the minute allowed")
	}
	c.add(time.Minute)
	if ok, _ := l.Allow(other, "alice"); !ok {
		t.Fatal("no attempt allowed after another minute")
	}
	l.Success(other, "alice")
	if ok, _ := l.Allow(other, "alice"); !ok {
		t.Fatal("success did not clear the throttle")
	}
}

func TestFailuresOutsideWindowForgotten(t *testing.T) {
	c := newClock()
	l := newLoginLimiter(c.now)
	ip := addr("203.0.113.5")
	for i := 0; i < 9; i++ {
		l.Allow(ip, "x")
		c.add(2 * time.Minute) // nine failures spread over 18 minutes
	}
	l.Allow(ip, "y")
	if ok, _ := l.Allow(ip, "z"); !ok {
		t.Fatal("old failures still counted")
	}
}

func TestLimiterBounded(t *testing.T) {
	c := newClock()
	l := newLoginLimiter(c.now)
	for i := 0; i < 20000; i++ {
		ip := netip.AddrFrom4([4]byte{10, byte(i >> 16), byte(i >> 8), byte(i)})
		l.Allow(ip, "u"+ip.String())
	}
	if n := l.size(); n > 2*maxLimiterEntries {
		t.Fatalf("%d entries kept, bound is %d per map", n, maxLimiterEntries)
	}
}

// A flood of new addresses must not make each attempt scan the whole map.
func TestLimiterFloodIsCheap(t *testing.T) {
	c := newClock()
	l := newLoginLimiter(c.now)
	start := time.Now()
	for i := 0; i < 50000; i++ {
		l.Allow(netip.AddrFrom4([4]byte{10, byte(i >> 16), byte(i >> 8), byte(i)}), "same")
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("50,000 failures took %s", d)
	}
}

// Flooding made-up usernames must not push a throttled account out of the
// limiter and so lift its throttle.
func TestFloodKeepsThrottledAccount(t *testing.T) {
	c := newClock()
	l := newLoginLimiter(c.now)
	ip := addr("192.0.2.1")
	for i := 0; i < 5; i++ {
		l.Allow(ip, "alice")
	}
	for i := 0; i < 3*maxLimiterEntries; i++ {
		l.Allow(netip.AddrFrom4([4]byte{10, byte(i >> 16), byte(i >> 8), byte(i)}), "fake"+string(rune(i)))
	}
	if ok, _ := l.Allow(addr("192.0.2.2"), "alice"); ok {
		t.Fatal("throttle on alice was lost in the flood")
	}
}

// Attempts that arrive together must each be counted when they are let
// through, not only once their (slow) password check fails; otherwise a
// burst gets many guesses past the limits at once.
func TestConcurrentAttemptsCounted(t *testing.T) {
	c := newClock()
	l := newLoginLimiter(c.now)
	ip := addr("203.0.113.5")
	allowed := 0
	for i := 0; i < 50; i++ { // all before any password check finishes
		if ok, _ := l.Allow(ip, "user"+string(rune('a'+i))); ok {
			allowed++
		}
	}
	if allowed != ipMaxFailures {
		t.Fatalf("%d attempts let through from one address, want %d", allowed, ipMaxFailures)
	}

	l = newLoginLimiter(c.now)
	for i := 0; i < userMaxFailures; i++ {
		l.Allow(addr("198.51.100."+string(rune('1'+i))), "alice")
	}
	allowed = 0
	for i := 0; i < 20; i++ {
		if ok, _ := l.Allow(addr("192.0.2."+string(rune('1'+i%9))), "alice"); ok {
			allowed++
		}
	}
	if allowed != 0 {
		t.Fatalf("%d attempts on a throttled account within the minute, want 0", allowed)
	}
}
