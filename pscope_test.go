package pscope

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func fixture(t *testing.T) (*Gate, Selection, *time.Time) {
	t.Helper()
	now := time.Unix(100, 0)
	g := &Gate{clock: func() time.Time { return now }}
	s := Selection{"intent", "attempt", "principal", "scope", DiagnosticRead, 1, now.Add(time.Second)}
	if err := g.Select(s); err != nil {
		t.Fatal(err)
	}
	return g, s, &now
}

func reserved(t *testing.T, g *Gate, s Selection) *Reservation {
	t.Helper()
	r, err := g.Reserve(s)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func deny(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, ErrDenied) {
		t.Fatalf("expected denial, got %v", err)
	}
}

func TestBoundFields(t *testing.T) {
	for name, change := range map[string]func(*Selection){
		"intent":    func(s *Selection) { s.Intent += "2" },
		"attempt":   func(s *Selection) { s.Attempt += "2" },
		"principal": func(s *Selection) { s.Principal += "2" },
		"scope":     func(s *Selection) { s.Scope += "2" },
		"action":    func(s *Selection) { s.Action = "write" },
		"epoch":     func(s *Selection) { s.WriterEpoch++ },
		"expiry":    func(s *Selection) { s.Expiry = s.Expiry.Add(time.Second) },
	} {
		t.Run(name, func(t *testing.T) {
			g, s, _ := fixture(t)
			other := s
			change(&other)
			_, err := g.Reserve(other)
			deny(t, err)
			r := reserved(t, g, s)
			deny(t, g.Start(r, other, func() error { t.Fatal("wrong selection started"); return nil }))
		})
	}
}

func TestEpochAndRevoke(t *testing.T) {
	g, s, _ := fixture(t)
	r := reserved(t, g, s)
	next := s
	next.WriterEpoch++
	if err := g.Select(next); err != nil {
		t.Fatal(err)
	}
	deny(t, g.Select(s))
	never := func() error { t.Fatal("retired selection started"); return nil }
	deny(t, g.Start(r, s, never))
	r2 := reserved(t, g, next)
	if err := g.Revoke(next.WriterEpoch); err != nil {
		t.Fatal(err)
	}
	deny(t, g.Select(next))
	deny(t, g.Start(r2, next, never))
}

func TestExpiryAndUnselected(t *testing.T) {
	g, s, now := fixture(t)
	_, err := NewGate().Reserve(s)
	deny(t, err)
	r := reserved(t, g, s)
	*now = s.Expiry
	deny(t, g.Start(r, s, func() error { t.Fatal("expired"); return nil }))
	g, s, now = fixture(t)
	*now = s.Expiry
	_, err = g.Reserve(s)
	deny(t, err)
}

func TestParallelSingleUse(t *testing.T) {
	g, s, _ := fixture(t)
	r := reserved(t, g, s)
	copied := *r
	deny(t, g.Start(&copied, s, func() error { t.Fatal("copy started"); return nil }))
	var started atomic.Int32
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			err := g.Start(r, s, func() error { started.Add(1); return nil })
			if err != nil && !errors.Is(err, ErrDenied) {
				t.Errorf("unexpected result: %v", err)
			}
		})
	}
	wg.Wait()
	if started.Load() != 1 {
		t.Fatalf("starts = %d", started.Load())
	}
	_, err := g.Reserve(s)
	deny(t, err)
}

func TestFailureBurns(t *testing.T) {
	g, s, _ := fixture(t)
	r := reserved(t, g, s)
	failure := errors.New("synthetic failure")
	if err := g.Start(r, s, func() error { return failure }); err != failure {
		t.Fatal(err)
	}
	deny(t, g.Start(r, s, func() error { t.Fatal("retry started"); return nil }))
}

func TestNoNewEpochAfterAttempt(t *testing.T) {
	for name, result := range map[string]error{"success": nil, "unknown": errors.New("unknown")} {
		t.Run(name, func(t *testing.T) {
			g, s, _ := fixture(t)
			r := reserved(t, g, s)
			if err := g.Start(r, s, func() error { return result }); err != result {
				t.Fatal(err)
			}
			if err := g.Revoke(s.WriterEpoch); err != nil {
				t.Fatal(err)
			}
			s.WriterEpoch++
			deny(t, g.Select(s))
			_, err := g.Reserve(s)
			deny(t, err)
			s.Attempt += "-other"
			deny(t, g.Select(s))
			fresh := &Gate{clock: func() time.Time { return s.Expiry.Add(-time.Second) }}
			if err := fresh.Select(s); err != nil {
				t.Fatal(err)
			}
			r = reserved(t, fresh, s)
			if err := fresh.Start(r, s, func() error { return nil }); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestUnstartedRevokeAllowsNewEpoch(t *testing.T) {
	g, s, _ := fixture(t)
	old := reserved(t, g, s)
	if err := g.Revoke(s.WriterEpoch); err != nil {
		t.Fatal(err)
	}
	s.WriterEpoch++
	other := s
	other.Scope += "-other"
	deny(t, g.Select(other))
	if err := g.Select(s); err != nil {
		t.Fatal(err)
	}
	deny(t, g.Start(old, s, func() error { t.Fatal("old reservation started"); return nil }))
	fresh := reserved(t, g, s)
	if err := g.Start(fresh, s, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
}

func TestExpiryImmediatelyBeforeBoundary(t *testing.T) {
	g, s, now := fixture(t)
	*now = s.Expiry.Add(-time.Nanosecond)
	r := reserved(t, g, s)
	if err := g.Start(r, s, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
}

func TestPartialScopeAndAbsentPrincipalDenied(t *testing.T) {
	for name, change := range map[string]func(*Selection){
		"scope-prefix": func(s *Selection) { s.Scope = s.Scope[:len(s.Scope)-1] },
		"scope-child":  func(s *Selection) { s.Scope += "/child" },
		"no-principal": func(s *Selection) { s.Principal = "" },
	} {
		t.Run(name, func(t *testing.T) {
			g, selected, _ := fixture(t)
			request := selected
			change(&request)
			_, err := g.Reserve(request)
			deny(t, err)
			r := reserved(t, g, selected)
			deny(t, g.Start(r, request, func() error { t.Fatal("mismatched request started"); return nil }))
		})
	}
}
