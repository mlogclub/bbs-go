package captcha

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/wenlng/go-captcha/v2/rotate"
)

func TestVerifyConsumesChallenge(t *testing.T) {
	for _, code := range []string{"270", "100", "invalid"} {
		t.Run(code, func(t *testing.T) {
			id := t.Name()
			Set(id, &rotate.Block{Angle: 90})
			if Verify(id, code) != (code == "270") {
				t.Fatal("unexpected first result")
			}
			if Verify(id, "270") {
				t.Fatal("challenge reused")
			}
		})
	}
}

func TestConcurrentVerify(t *testing.T) {
	id := t.Name()
	Set(id, &rotate.Block{Angle: 90})
	var successes atomic.Int32
	var wg sync.WaitGroup
	for range 32 {
		wg.Go(func() {
			if Verify(id, "270") {
				successes.Add(1)
			}
		})
	}
	wg.Wait()
	if successes.Load() != 1 {
		t.Fatalf("got %d successful verifications", successes.Load())
	}
}
