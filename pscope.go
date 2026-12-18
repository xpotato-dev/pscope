// Package pscope is an in-process reference gate, not an OS fence.
package pscope

import (
	"errors"
	"sync"
	"time"
)

var ErrDenied = errors.New("permit: denied")

const DiagnosticRead = "diagnostic.read"

// Selection comes only from the already authenticated authority.
type Selection struct {
	Intent, Attempt, Principal, Scope, Action string
	WriterEpoch                               uint64
	Expiry                                    time.Time
}

func valid(s Selection) bool {
	if s.Action != DiagnosticRead || s.WriterEpoch == 0 || s.Expiry.IsZero() {
		return false
	}
	for _, v := range []string{s.Intent, s.Attempt, s.Principal, s.Scope} {
		if len(v) == 0 || len(v) > 128 {
			return false
		}
	}
	return true
}

func same(a, b Selection) bool {
	return a.Intent == b.Intent && a.Attempt == b.Attempt &&
		a.Principal == b.Principal && a.Scope == b.Scope &&
		a.Action == b.Action && a.WriterEpoch == b.WriterEpoch &&
		a.Expiry.Equal(b.Expiry)
}

// Reservation is a single-use, process-local receipt. A copy is invalid.
type Reservation struct{ selection Selection }

type Gate struct {
	mu       sync.Mutex
	identity Selection
	current  Selection
	epoch    uint64
	clock    func() time.Time
	reserved *Reservation
	spent    bool
}

func NewGate() *Gate { return &Gate{clock: time.Now} }

func (g *Gate) active(s Selection) bool {
	return g.clock != nil && valid(s) && same(g.current, s) && g.clock().Before(s.Expiry)
}

// Select is called by the authenticated writer, never by an input endpoint.
// One gate owns one scope/intent/attempt. A prior epoch cannot be restored
// even after Revoke, and no new epoch is accepted after a start attempt.
func (g *Gate) Select(s Selection) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !valid(s) || s.WriterEpoch <= g.epoch || g.clock == nil || !g.clock().Before(s.Expiry) {
		return ErrDenied
	}
	if g.spent || (g.epoch != 0 && (s.Intent != g.identity.Intent ||
		s.Attempt != g.identity.Attempt || s.Scope != g.identity.Scope)) {
		return ErrDenied
	}
	g.current, g.identity, g.epoch, g.reserved = s, s, s.WriterEpoch, nil
	return nil
}

// Revoke retires only the specified current epoch.
func (g *Gate) Revoke(epoch uint64) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if epoch == 0 || g.current.WriterEpoch != epoch {
		return ErrDenied
	}
	g.current, g.reserved = Selection{}, nil
	return nil
}

func (g *Gate) Reserve(s Selection) (*Reservation, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.active(s) || g.reserved != nil || g.spent {
		return nil, ErrDenied
	}
	g.reserved = &Reservation{selection: s}
	return g.reserved, nil
}

// Start checks and consumes under the writer lock, and invokes a bounded,
// synchronous trusted callback before releasing that lock. The callback
// must not reenter Gate or launch detached work. Failure burns the receipt.
func (g *Gate) Start(r *Reservation, s Selection, start func() error) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if r == nil || r != g.reserved || g.spent || start == nil || !g.active(s) || !same(s, r.selection) {
		return ErrDenied
	}
	g.spent = true
	return start()
}
