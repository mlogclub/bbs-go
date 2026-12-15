package api

import (
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestLoginAccountLimit(t *testing.T) {
	l := newLoginLimiter(time.Minute)
	var allowed atomic.Int32
	var wg sync.WaitGroup
	for i := range accountLimit * 3 {
		wg.Go(func() {
			if _, ok := l.reserve(" Test ", strconv.Itoa(i)); ok {
				allowed.Add(1)
			}
		})
	}
	wg.Wait()
	if allowed.Load() != accountLimit {
		t.Fatalf("allowed %d concurrent attempts", allowed.Load())
	}
	if _, ok := l.reserve("test", "new"); ok {
		t.Fatal("account limit lost")
	}
	if _, ok := l.reserve("other", "new"); !ok {
		t.Fatal("unrelated account blocked")
	}
}

func TestLoginIPLimit(t *testing.T) {
	l := newLoginLimiter(time.Minute)
	for range ipLimit + 1 {
		success, ok := l.reserve("test", "peer")
		if !ok {
			t.Fatal("successful logins counted as failures")
		}
		success()
	}
	for i := range ipLimit {
		if _, ok := l.reserve(strconv.Itoa(i), "peer"); !ok {
			t.Fatal("blocked too early")
		}
	}
	if _, ok := l.reserve("other", "peer"); ok {
		t.Fatal("peer limit lost")
	}
	if _, ok := l.reserve("other", "another"); !ok {
		t.Fatal("unrelated peer blocked")
	}
}

func TestLoginLimitExpires(t *testing.T) {
	l := newLoginLimiter(50 * time.Millisecond)
	for range accountLimit {
		l.reserve("test", "peer")
	}
	if _, ok := l.reserve("test", "peer"); ok {
		t.Fatal("expected limit")
	}
	time.Sleep(100 * time.Millisecond)
	if _, ok := l.reserve("test", "peer"); !ok {
		t.Fatal("limit did not expire")
	}
}
