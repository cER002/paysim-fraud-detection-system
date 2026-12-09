package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRunUpdateHubPublishesOnlyToMatchingRun(t *testing.T) {
	hub := newRunUpdateHub()

	first, unsubscribeFirst := hub.subscribe(10)
	defer unsubscribeFirst()

	second, unsubscribeSecond := hub.subscribe(10)
	defer unsubscribeSecond()

	otherRun, unsubscribeOther := hub.subscribe(11)
	defer unsubscribeOther()

	hub.publish(10)

	for name, updates := range map[string]<-chan struct{}{
		"first subscriber":  first,
		"second subscriber": second,
	} {
		select {
		case <-updates:
		case <-time.After(time.Second):
			t.Fatalf("%s did not receive notification", name)
		}
	}

	select {
	case <-otherRun:
		t.Fatal("notification leaked to a different run")
	default:
	}
}

func TestRunUpdateHubPublishDoesNotBlockAndUnsubscribeIsSafe(t *testing.T) {
	hub := newRunUpdateHub()
	updates, unsubscribe := hub.subscribe(20)

	hub.publish(20)
	hub.publish(20) // The buffered notification may coalesce.

	select {
	case <-updates:
	case <-time.After(time.Second):
		t.Fatal("subscriber did not receive notification")
	}

	unsubscribe()
	unsubscribe()   // Unsubscribe is intentionally safe to call more than once.
	hub.publish(20) // Publishing after unsubscribe must not panic or block.
}

func TestStatusRecorderCanFlushThroughResponseController(t *testing.T) {
	underlying := httptest.NewRecorder()
	recorder := &statusRecorder{ResponseWriter: underlying}

	if err := http.NewResponseController(recorder).Flush(); err != nil {
		t.Fatalf("flush through statusRecorder: %v", err)
	}

	if underlying.Code != http.StatusOK {
		t.Fatalf("got status %d, want %d", underlying.Code, http.StatusOK)
	}
}
