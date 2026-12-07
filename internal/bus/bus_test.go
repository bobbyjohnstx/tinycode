package bus

import (
	"sync"
	"testing"
	"time"
)

func TestPublishSubscribe(t *testing.T) {
	b := New()
	defer b.Close()

	sub := b.Subscribe("test.event")
	defer sub.Unsubscribe()

	b.Publish("test.event", map[string]string{"key": "value"})

	select {
	case evt := <-sub.C:
		if evt.Type != "test.event" {
			t.Errorf("expected type test.event, got %s", evt.Type)
		}
		props, ok := evt.Properties.(map[string]string)
		if !ok {
			t.Fatal("expected map[string]string properties")
		}
		if props["key"] != "value" {
			t.Errorf("expected value, got %s", props["key"])
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for event")
	}
}

func TestSubscribeAll(t *testing.T) {
	b := New()
	defer b.Close()

	sub := b.SubscribeAll()
	defer sub.Unsubscribe()

	b.Publish("type.a", nil)
	b.Publish("type.b", nil)

	types := make(map[string]bool)
	for i := 0; i < 2; i++ {
		select {
		case evt := <-sub.C:
			types[evt.Type] = true
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for event")
		}
	}

	if !types["type.a"] || !types["type.b"] {
		t.Errorf("expected both types, got %v", types)
	}
}

func TestTypedSubscriptionFilters(t *testing.T) {
	b := New()
	defer b.Close()

	sub := b.Subscribe("only.this")
	defer sub.Unsubscribe()

	b.Publish("not.this", nil)
	b.Publish("only.this", "data")

	select {
	case evt := <-sub.C:
		if evt.Type != "only.this" {
			t.Errorf("expected only.this, got %s", evt.Type)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for event")
	}

	// Should not receive the other event
	select {
	case evt := <-sub.C:
		t.Errorf("unexpected event: %s", evt.Type)
	case <-time.After(50 * time.Millisecond):
		// expected
	}
}

func TestUnsubscribe(t *testing.T) {
	b := New()
	defer b.Close()

	sub := b.Subscribe("test")
	sub.Unsubscribe()

	b.Publish("test", nil)

	// Channel should be closed
	_, ok := <-sub.C
	if ok {
		t.Error("expected channel to be closed after unsubscribe")
	}
}

func TestDoubleUnsubscribe(t *testing.T) {
	b := New()
	defer b.Close()

	sub := b.Subscribe("test")
	sub.Unsubscribe()
	sub.Unsubscribe() // should not panic
}

func TestSlidingBuffer(t *testing.T) {
	b := New()
	defer b.Close()

	sub := b.Subscribe("flood")
	defer sub.Unsubscribe()

	// Publish more events than the buffer capacity
	for i := 0; i < defaultCapacity+100; i++ {
		b.Publish("flood", i)
	}

	// Should still be able to receive events (oldest were dropped)
	count := 0
	for {
		select {
		case <-sub.C:
			count++
		default:
			goto done
		}
	}
done:
	if count == 0 {
		t.Fatal("expected to receive some events")
	}
	if count > defaultCapacity {
		t.Errorf("received more events (%d) than buffer capacity (%d)", count, defaultCapacity)
	}
}

func TestConcurrentPublish(t *testing.T) {
	b := New()
	defer b.Close()

	sub := b.SubscribeAll()
	defer sub.Unsubscribe()

	const goroutines = 10
	const eventsPerGoroutine = 100

	var wg sync.WaitGroup
	wg.Add(goroutines)
	for i := 0; i < goroutines; i++ {
		go func(id int) {
			defer wg.Done()
			for j := 0; j < eventsPerGoroutine; j++ {
				b.Publish("concurrent", id*1000+j)
			}
		}(i)
	}

	wg.Wait()

	// Drain and count
	count := 0
	for {
		select {
		case <-sub.C:
			count++
		default:
			goto done2
		}
	}
done2:
	if count == 0 {
		t.Fatal("expected to receive events from concurrent publishers")
	}
}

func TestCloseStopsDelivery(t *testing.T) {
	b := New()

	sub := b.SubscribeAll()
	b.Close()

	// Channel should be closed
	_, ok := <-sub.C
	if ok {
		t.Error("expected channel to be closed after bus close")
	}

	// Publish after close should not panic
	b.Publish("after.close", nil)
}

func TestEventHasID(t *testing.T) {
	b := New()
	defer b.Close()

	sub := b.SubscribeAll()
	defer sub.Unsubscribe()

	id := b.Publish("test", nil)
	if id == "" {
		t.Error("Publish should return a non-empty event ID")
	}

	select {
	case evt := <-sub.C:
		if evt.ID == "" {
			t.Error("event should have a non-empty ID")
		}
		if evt.ID != id {
			t.Errorf("event ID %s doesn't match published ID %s", evt.ID, id)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out")
	}
}

func TestSubscribeAfterClose(t *testing.T) {
	b := New()
	b.Close()

	sub := b.Subscribe("after.close")
	if sub == nil {
		t.Fatal("Subscribe after Close should return a non-nil subscription")
	}
	_, ok := <-sub.C
	if ok {
		t.Error("expected closed channel from Subscribe after Close")
	}
	sub.Unsubscribe() // must not panic

	subAll := b.SubscribeAll()
	if subAll == nil {
		t.Fatal("SubscribeAll after Close should return a non-nil subscription")
	}
	_, ok = <-subAll.C
	if ok {
		t.Error("expected closed channel from SubscribeAll after Close")
	}
	subAll.Unsubscribe()
}

func TestSlidingBufferKeepsNewest(t *testing.T) {
	b := New()
	defer b.Close()

	sub := b.Subscribe("flood")
	defer sub.Unsubscribe()

	const extra = 50
	for i := 0; i < defaultCapacity+extra; i++ {
		b.Publish("flood", i)
	}

	var last any
	count := 0
	for {
		select {
		case evt := <-sub.C:
			last = evt.Properties
			count++
		default:
			goto done
		}
	}
done:
	if count == 0 {
		t.Fatal("expected to receive some events")
	}
	if count > defaultCapacity {
		t.Errorf("received more events (%d) than capacity (%d)", count, defaultCapacity)
	}
	want := defaultCapacity + extra - 1
	if last != want {
		t.Errorf("expected newest event properties %v, got %v", want, last)
	}
	if b.Drops() == 0 {
		t.Error("expected Drops() > 0 after buffer overflow")
	}
}

func TestEventsSinceReplay(t *testing.T) {
	b := New()
	defer b.Close()

	id1 := b.Publish("a", 1)
	id2 := b.Publish("b", 2)
	id3 := b.Publish("c", 3)

	events, found := b.EventsSince(id1)
	if !found {
		t.Fatal("expected to find id1 in history")
	}
	if len(events) != 2 {
		t.Fatalf("expected 2 events after id1, got %d", len(events))
	}
	if events[0].ID != id2 || events[1].ID != id3 {
		t.Errorf("unexpected replay: %+v", events)
	}

	_, found = b.EventsSince("evt_missing")
	if found {
		t.Error("expected found=false for unknown id")
	}
}

func TestDeadlockStressCloseUnsubscribe(t *testing.T) {
	const iterations = 200
	for i := 0; i < iterations; i++ {
		b := New()
		sub := b.SubscribeAll()

		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			b.Close()
		}()
		go func() {
			defer wg.Done()
			sub.Unsubscribe()
		}()
		wg.Wait()
	}
}

func TestDeadlockStressPublishUnsubscribe(t *testing.T) {
	b := New()
	defer b.Close()

	const goroutines = 8
	const iterations = 100
	var wg sync.WaitGroup
	wg.Add(goroutines * 2)
	for i := 0; i < goroutines; i++ {
		go func() {
			defer wg.Done()
			for j := 0; j < iterations; j++ {
				b.Publish("stress", j)
			}
		}()
		go func() {
			defer wg.Done()
			for j := 0; j < iterations; j++ {
				sub := b.Subscribe("stress")
				sub.Unsubscribe()
			}
		}()
	}
	wg.Wait()
}

func TestIsDurable(t *testing.T) {
	for _, et := range []string{"session.error", "session.status", "subagent.completed"} {
		if !IsDurable(et) {
			t.Errorf("IsDurable(%q) = false, want true", et)
		}
	}
	if IsDurable("message.part.updated") {
		t.Error("IsDurable(message.part.updated) should be false")
	}
}

func TestBus_DurableEventNotDropped(t *testing.T) {
	b := New()
	defer b.Close()

	// Use a tiny buffer so we can fill it easily.
	ch := make(chan Event, 4)
	sub := &Subscription{C: ch, ch: ch, bus: b, typ: "*"}
	b.mu.Lock()
	b.wildcard = append(b.wildcard, sub)
	b.mu.Unlock()
	defer sub.Unsubscribe()

	// Fill buffer with non-durable events.
	for i := 0; i < 4; i++ {
		ch <- Event{Type: "filler", Properties: i}
	}

	// Publish a durable event — it should survive.
	b.send(sub, Event{Type: "session.status", Properties: "busy"})

	// Drain and check: session.status must be present.
	var found bool
	for i := 0; i < 4; i++ {
		select {
		case evt := <-ch:
			if evt.Type == "session.status" {
				found = true
			}
		default:
		}
	}
	if !found {
		t.Error("durable event session.status was dropped; expected it to survive")
	}
	if b.Drops() == 0 {
		t.Error("expected at least one drop (non-durable filler)")
	}
}

func TestBus_DurableDropsOldestDurableWhenFull(t *testing.T) {
	b := New()
	defer b.Close()

	ch := make(chan Event, 2)
	sub := &Subscription{C: ch, ch: ch, bus: b, typ: "*"}
	b.mu.Lock()
	b.wildcard = append(b.wildcard, sub)
	b.mu.Unlock()
	defer sub.Unsubscribe()

	// Fill buffer with durable events.
	ch <- Event{Type: "session.status", Properties: "first"}
	ch <- Event{Type: "session.error", Properties: "second"}

	// Send another durable event — oldest durable should be dropped.
	b.send(sub, Event{Type: "session.status", Properties: "third"})

	if b.DurableDrops() != 1 {
		t.Errorf("DurableDrops() = %d, want 1", b.DurableDrops())
	}

	// Remaining events should be the two most recent durables.
	var types []string
	for i := 0; i < 2; i++ {
		select {
		case evt := <-ch:
			types = append(types, evt.Type)
		default:
		}
	}
	if len(types) != 2 {
		t.Fatalf("expected 2 events in buffer, got %d", len(types))
	}
}

func TestBus_NonDurableDroppedWhenBufferFullOfDurables(t *testing.T) {
	b := New()
	defer b.Close()

	ch := make(chan Event, 2)
	sub := &Subscription{C: ch, ch: ch, bus: b, typ: "*"}
	b.mu.Lock()
	b.wildcard = append(b.wildcard, sub)
	b.mu.Unlock()
	defer sub.Unsubscribe()

	// Fill with durables.
	ch <- Event{Type: "session.status", Properties: "a"}
	ch <- Event{Type: "session.error", Properties: "b"}

	dropsBefore := b.Drops()

	// Non-durable event should be dropped (durables win).
	b.send(sub, Event{Type: "filler", Properties: "c"})

	if b.Drops() != dropsBefore+1 {
		t.Errorf("expected drop count to increase by 1, got %d -> %d", dropsBefore, b.Drops())
	}
	if b.DurableDrops() != 0 {
		t.Errorf("DurableDrops() = %d, want 0 (non-durable was dropped)", b.DurableDrops())
	}

	// Buffer should still have only the original durables.
	var count int
	for {
		select {
		case <-ch:
			count++
		default:
			goto done
		}
	}
done:
	if count != 2 {
		t.Errorf("expected 2 events in buffer, got %d", count)
	}
}
