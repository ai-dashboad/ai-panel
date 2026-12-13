package eventbus

import (
	"sync"
	"testing"
	"time"
)

func TestPublishFansOutAndRecovers(t *testing.T) {
	Reset()
	defer Reset()
	var wg sync.WaitGroup
	wg.Add(2)
	got := make(chan Event, 2)
	Subscribe(func(e Event) { defer wg.Done(); got <- e })
	Subscribe(func(e Event) { defer wg.Done(); panic("boom") }) // must not crash the process
	Publish(Event{Name: TopupSuccess, UserID: 7})
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("subscribers not called")
	}
	e := <-got
	if e.Name != TopupSuccess || e.UserID != 7 || e.At.IsZero() {
		t.Fatalf("event: %+v", e)
	}
}

func TestPublishWithoutSubscribersIsNoop(t *testing.T) {
	Reset()
	Publish(Event{Name: BalanceLow}) // must not panic
}
