package outbox

import (
	"testing"
	"time"
)

func TestBackoffDoublesWithinJitterAndCaps(t *testing.T) {
	for attempts := 1; attempts <= MaxAttempts+30; attempts++ {
		want := maxDelay
		if attempts <= 20 {
			if exp := baseDelay << (attempts - 1); exp < maxDelay {
				want = exp
			}
		}
		for i := 0; i < 200; i++ {
			got := Backoff(attempts)
			if got < want/2 || got > want {
				t.Fatalf("Backoff(%d) = %s, want between %s and %s", attempts, got, want/2, want)
			}
		}
	}
}

func TestBackoffSchedule(t *testing.T) {
	// The upper bounds of the waits between the 8 attempts: 1, 2, 4 ... 64
	// minutes, so the last attempt is at most about two hours after the first.
	var total time.Duration
	for attempts := 1; attempts < MaxAttempts; attempts++ {
		upper := baseDelay << (attempts - 1)
		if upper > maxDelay {
			upper = maxDelay
		}
		total += upper
	}
	if total > 2*time.Hour+10*time.Minute {
		t.Errorf("retry schedule spans %s; expected about two hours", total)
	}
}

func TestBackoffTreatsZeroAsFirstAttempt(t *testing.T) {
	if got := Backoff(0); got > baseDelay {
		t.Errorf("Backoff(0) = %s, want at most %s", got, baseDelay)
	}
}
