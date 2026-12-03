package cache

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestExpiry(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	c := New[int](time.Hour)
	c.Now = func() time.Time { return now }

	calls := 0
	fn := func() (int, bool) { calls++; return calls, true }

	if v, _, hit := c.Do("a", fn); v != 1 || hit {
		t.Fatalf("first Do = %d hit=%v, want 1 miss", v, hit)
	}
	now = now.Add(59 * time.Minute)
	if v, at, hit := c.Do("a", fn); v != 1 || !hit || now.Sub(at) != 59*time.Minute {
		t.Fatalf("second Do = %d hit=%v age=%v, want cached 1", v, hit, now.Sub(at))
	}
	now = now.Add(time.Minute)
	if v, _, hit := c.Do("a", fn); v != 2 || hit {
		t.Fatalf("after TTL Do = %d hit=%v, want fresh 2", v, hit)
	}
}

func TestNoStore(t *testing.T) {
	c := New[int](time.Hour)
	c.Do("a", func() (int, bool) { return 1, false })
	if _, _, ok := c.Get("a"); ok {
		t.Fatal("value stored despite store=false")
	}
}

func TestCoalescesConcurrentCalls(t *testing.T) {
	c := New[int](time.Hour)
	var calls atomic.Int32
	release := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c.Do("a", func() (int, bool) {
				calls.Add(1)
				<-release
				return 7, true
			})
		}()
	}
	time.Sleep(50 * time.Millisecond)
	close(release)
	wg.Wait()
	if n := calls.Load(); n != 1 {
		t.Fatalf("fn called %d times, want 1", n)
	}
}

func TestSweep(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	c := New[int](time.Hour)
	c.Now = func() time.Time { return now }
	c.Do("a", func() (int, bool) { return 1, true })
	now = now.Add(2 * time.Hour)
	c.Do("b", func() (int, bool) { return 2, true })
	if c.Len() != 1 {
		t.Fatalf("Len = %d after sweep, want 1", c.Len())
	}
}
