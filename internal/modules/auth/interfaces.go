package auth

import (
	"time"
)

type TokenGenerator interface {
	GenerateAccessToken(userID, sid, role string) (string, error)
	GenerateRefreshToken(userID, sid string) (string, string, time.Time, error)
}

// Notifier wakes the outbox worker, so a queued email is sent straight away.
type Notifier interface {
	Wake()
}
