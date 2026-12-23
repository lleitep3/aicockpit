package personalagent

import (
	"testing"
)

// The browser resumes SSE with a last-seen event ID; a slow subscriber must
// not stall the producer or receive events from another turn.
func TestEventHubReplayAndTurnIsolation(t *testing.T) {
	hub := newEventHub()
	hub.Publish("turn-a", "delta", map[string]any{"content": "one"})
	hub.Publish("turn-b", "delta", map[string]any{"content": "private"})
	hub.Publish("turn-a", "delta", map[string]any{"content": "two"})

	history, live, unsubscribe := hub.Subscribe("turn-a", 1)
	defer unsubscribe()
	if len(history) != 1 || history[0].ID != 2 || history[0].Data["content"] != "two" {
		t.Fatalf("unexpected replay: %+v", history)
	}

	hub.Publish("turn-b", "complete", nil)
	hub.Publish("turn-a", "complete", nil)
	select {
	case event := <-live:
		if event.ID != 3 || event.Type != "complete" {
			t.Fatalf("unexpected live event: %+v", event)
		}
	default:
		t.Fatal("missing live event")
	}
	select {
	case event := <-live:
		t.Fatalf("unexpected additional event: %+v", event)
	default:
	}

	unsubscribe()
	unsubscribe() // idempotent
	if _, ok := <-live; ok {
		t.Fatal("subscription remained open")
	}
}

func TestEventHubBoundsHistoryAndDisconnectsSlowSubscriber(t *testing.T) {
	hub := newEventHub()
	_, live, unsubscribe := hub.Subscribe("turn", 0)
	defer unsubscribe()

	for i := 0; i < maximumBufferedTurnEvents+2; i++ {
		hub.Publish("turn", "delta", nil)
	}

	// No consumer was draining the channel. Check closure without blocking
	// forever if a future regression leaves the subscription open.
	for i := 0; i < turnSubscriberBuffer; i++ {
		select {
		case _, ok := <-live:
			if !ok {
				t.Fatalf("slow subscriber closed early at event %d", i)
			}
		default:
			t.Fatalf("slow subscriber lost buffered event %d", i)
		}
	}
	select {
	case _, ok := <-live:
		if ok {
			t.Fatal("slow subscriber retained excess events")
		}
	default:
		t.Fatal("slow subscriber was not disconnected")
	}

	history, _, stop := hub.Subscribe("turn", 0)
	defer stop()
	if len(history) != maximumBufferedTurnEvents || history[0].ID != 3 || history[len(history)-1].ID != maximumBufferedTurnEvents+2 {
		t.Fatalf("invalid replay boundary: %d events", len(history))
	}
}
