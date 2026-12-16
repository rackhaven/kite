package hub

import (
	"net/netip"
	"strings"
	"sync"
	"time"
)

const (
	limitWindow      = 15 * time.Minute
	ipMaxFailures    = 10
	ipBlockFor       = 15 * time.Minute
	userMaxFailures  = 5
	userAttemptEvery = time.Minute
	// throttleIdle is how long a throttled account with no attempts is
	// remembered before it is forgotten.
	throttleIdle = 24 * time.Hour
	// maxLimiterEntries bounds each map, so a flood of addresses or
	// made-up usernames cannot grow the hub's memory without limit.
	maxLimiterEntries = 10000
)

type limitEntry struct {
	fails        []time.Time // failures within limitWindow
	blockedUntil time.Time   // per address: refused until then
	throttled    bool        // per account: one attempt per userAttemptEvery
	nextAllowed  time.Time
	lastSeen     time.Time
}

// loginLimiter slows down password guessing. Per client address, too many
// failures block that address for a while. Per account, too many failures
// allow only one attempt a minute from anywhere until someone signs in, so
// guessing is slow without a stranger being able to lock a friend out.
// State is in memory and starts empty when the hub restarts.
type loginLimiter struct {
	now   func() time.Time
	mu    sync.Mutex
	ips   map[netip.Addr]*limitEntry
	users map[string]*limitEntry
}

func newLoginLimiter(now func() time.Time) *loginLimiter {
	return &loginLimiter{now: now, ips: map[netip.Addr]*limitEntry{}, users: map[string]*limitEntry{}}
}

// Allow reports whether a sign-in attempt may go ahead, and if not, how
// long until one may. An allowed attempt is counted as a failure straight
// away, before its password is checked, so a burst of simultaneous attempts
// cannot all slip past the limits; Success takes it back.
func (l *loginLimiter) Allow(ip netip.Addr, user string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	user = strings.ToLower(user)
	if e := l.ips[ip]; e != nil && now.Before(e.blockedUntil) {
		return false, e.blockedUntil.Sub(now)
	}
	if e := l.users[user]; e != nil && e.throttled && now.Before(e.nextAllowed) {
		return false, e.nextAllowed.Sub(now)
	}

	e := entryFor(l.ips, ip, now)
	e.fails = append(recent(e.fails, now), now)
	if len(e.fails) >= ipMaxFailures {
		e.blockedUntil = now.Add(ipBlockFor)
		e.fails = nil
	}
	u := entryFor(l.users, user, now)
	u.fails = append(recent(u.fails, now), now)
	if len(u.fails) >= userMaxFailures {
		u.throttled = true
	}
	if u.throttled {
		u.nextAllowed = now.Add(userAttemptEvery)
	}
	return true, 0
}

// Success clears the account's throttle and the address's failures,
// including the attempt Allow counted for this sign-in.
func (l *loginLimiter) Success(ip netip.Addr, user string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.users, strings.ToLower(user))
	if e := l.ips[ip]; e != nil && !l.now().Before(e.blockedUntil) {
		delete(l.ips, ip)
	}
}

func (l *loginLimiter) size() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.ips) + len(l.users)
}

func recent(ts []time.Time, now time.Time) []time.Time {
	i := 0
	for i < len(ts) && now.Sub(ts[i]) >= limitWindow {
		i++
	}
	return ts[i:]
}

// entryFor returns the entry for k, making room first when the map is full.
func entryFor[K comparable](m map[K]*limitEntry, k K, now time.Time) *limitEntry {
	if e := m[k]; e != nil {
		e.lastSeen = now
		return e
	}
	if len(m) >= maxLimiterEntries {
		prune(m, now)
	}
	e := &limitEntry{lastSeen: now}
	m[k] = e
	return e
}

// prune makes room in a full map in one pass, so its cost is spread over
// the next maxLimiterEntries/10 insertions instead of paid on each. Stale
// entries go first; if that is not enough, a tenth of the map is freed from
// entries that are not blocked or throttled, so a flood of made-up names or
// addresses cannot push out a block or throttle that is in force. Only if
// every entry is active are active ones dropped.
func prune[K comparable](m map[K]*limitEntry, now time.Time) {
	target := maxLimiterEntries - maxLimiterEntries/10
	isActive := func(e *limitEntry) bool {
		return now.Before(e.blockedUntil) || (e.throttled && now.Sub(e.lastSeen) < throttleIdle)
	}
	for k, e := range m {
		if !isActive(e) && now.Sub(e.lastSeen) >= limitWindow {
			delete(m, k)
		}
	}
	for k, e := range m {
		if len(m) <= target {
			return
		}
		if !isActive(e) {
			delete(m, k)
		}
	}
	for k := range m {
		if len(m) <= target {
			return
		}
		delete(m, k)
	}
}
