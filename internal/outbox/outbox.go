// Package outbox queues emails in the database and sends them from a
// background worker, retrying failures with exponential backoff.
//
// Queue an email with Enqueue inside the same transaction as the change it
// reports (an order being cancelled, say): then the email exists if and only
// if the change committed. Call Worker.Wake after committing to send it
// straight away; otherwise the worker finds it on its next poll.
package outbox

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"math/rand/v2"
	"time"

	"mekoko/internal/domain"

	"github.com/google/uuid"
)

const (
	// MaxAttempts is how many times an email is tried before it is marked
	// failed. With the backoff below, the last try is about two hours after
	// the first.
	MaxAttempts = 8

	baseDelay = time.Minute
	maxDelay  = 2 * time.Hour

	// leaseDuration is how long a claimed email is reserved for the worker
	// sending it. If that worker dies, another picks the email up after this.
	leaseDuration = 5 * time.Minute

	pollInterval = 30 * time.Second
	batchSize    = 50
	sendTimeout  = 20 * time.Second

	provider = "brevo"
)

// DBTX is satisfied by *sql.DB and *sql.Tx.
type DBTX interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

// Sender sends one email and returns the provider's message id.
type Sender interface {
	SendEmail(ctx context.Context, payload *domain.Email) (string, error)
}

// Message is an email to queue.
type Message struct {
	// UserID is the recipient's users.id.
	UserID int64
	// Kind says what the email is about, for logs and queries.
	Kind string
	// DedupeKey identifies the event the email is about. A second Enqueue
	// with the same key is ignored, so each event is emailed once.
	DedupeKey string
	// SendBy, if set, is when the email stops being worth sending, such as
	// when the link in it expires. An email not sent by then is marked
	// failed instead of being retried.
	SendBy *time.Time
	Email  domain.Email
}

// Enqueue queues an email. Pass the transaction making the change the email
// reports, so both commit or neither does.
func Enqueue(ctx context.Context, db DBTX, m Message) error {
	_, err := db.ExecContext(ctx, `
		INSERT INTO outgoing_emails
			(public_id, recipient, subject, email_struct, status, provider, kind, dedupe_key, next_attempt_at, send_by)
		VALUES ($1, $2, $3, $4, 'pending', $5, $6, $7, NOW(), $8)
		ON CONFLICT (dedupe_key) DO NOTHING
	`, uuid.NewString(), m.UserID, m.Email.Subject, m.Email, provider, m.Kind, m.DedupeKey, m.SendBy)
	return err
}

// Backoff returns how long to wait before the next try, after `attempts`
// failed tries: about 1, 2, 4, 8 ... minutes, at most maxDelay. The wait is
// randomised between half and all of that ("equal jitter"), so emails that
// failed together, during a provider outage say, don't all retry at once.
func Backoff(attempts int) time.Duration {
	if attempts < 1 {
		attempts = 1
	}
	d := maxDelay
	if attempts <= 20 { // 2^20 minutes is far past maxDelay; avoids overflow
		if exp := baseDelay << (attempts - 1); exp < maxDelay {
			d = exp
		}
	}
	half := d / 2
	return half + rand.N(half+1)
}

// Worker sends queued emails.
type Worker struct {
	db     *sql.DB
	sender Sender
	wake   chan struct{}
}

func NewWorker(db *sql.DB, sender Sender) *Worker {
	return &Worker{db: db, sender: sender, wake: make(chan struct{}, 1)}
}

// Wake asks the worker to look for emails now, instead of at its next poll.
// It never blocks.
func (w *Worker) Wake() {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

// Run sends due emails until ctx is cancelled. Start it with `go`.
func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	for {
		w.SendDue(ctx)

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-w.wake:
		}
	}
}

type queued struct {
	id       int64
	publicID string
	kind     string
	attempts int
	sendBy   sql.NullTime
	email    domain.Email
}

// SendDue sends every email that is due, in batches.
func (w *Worker) SendDue(ctx context.Context) {
	for ctx.Err() == nil {
		batch, err := w.claim(ctx)
		if err != nil {
			log.Printf("outbox: failed to claim emails: %v", err)
			return
		}
		if len(batch) == 0 {
			return
		}
		for _, q := range batch {
			w.send(ctx, q)
		}
	}
}

// claim reserves a batch of due emails for this worker by moving their
// next_attempt_at past the lease. SKIP LOCKED lets several instances claim
// at the same time without taking the same rows.
func (w *Worker) claim(ctx context.Context) ([]queued, error) {
	rows, err := w.db.QueryContext(ctx, `
		UPDATE outgoing_emails
		SET next_attempt_at = NOW() + $1 * INTERVAL '1 second', updated_at = NOW()
		WHERE id IN (
			SELECT id FROM outgoing_emails
			WHERE status = 'pending' AND kind IS NOT NULL AND next_attempt_at <= NOW()
			ORDER BY next_attempt_at
			LIMIT $2
			FOR UPDATE SKIP LOCKED
		)
		RETURNING id, public_id, kind, retry_count, send_by, email_struct
	`, leaseDuration.Seconds(), batchSize)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	batch := make([]queued, 0)
	for rows.Next() {
		var q queued
		if err := rows.Scan(&q.id, &q.publicID, &q.kind, &q.attempts, &q.sendBy, &q.email); err != nil {
			return nil, err
		}
		batch = append(batch, q)
	}
	return batch, rows.Err()
}

func (w *Worker) send(ctx context.Context, q queued) {
	if q.sendBy.Valid && time.Now().After(q.sendBy.Time) {
		w.giveUp(ctx, q, q.attempts, "not sent before "+q.sendBy.Time.UTC().Format(time.RFC3339)+", when it stopped being useful")
		return
	}

	sendCtx, cancel := context.WithTimeout(ctx, sendTimeout)
	messageID, err := w.sender.SendEmail(sendCtx, &q.email)
	cancel()

	attempts := q.attempts + 1

	if err == nil {
		if _, err := w.db.ExecContext(ctx, `
			UPDATE outgoing_emails
			SET status = 'successful', message_id = $2, retry_count = $3, reason_for_failure = NULL,
			    delivered_at = NOW(), last_retry_at = NOW(), next_attempt_at = NULL, updated_at = NOW()
			WHERE id = $1
		`, q.id, messageID, attempts); err != nil {
			// The email went out; the lease expiring would send it again,
			// so this is worth knowing about.
			log.Printf("outbox: email %s was sent but could not be marked sent: %v", q.publicID, err)
		}
		return
	}

	if attempts >= MaxAttempts {
		// Grep for "EMAIL FAILED" to alert on emails that gave up.
		w.giveUp(ctx, q, attempts, fmt.Sprintf("gave up after %d attempts: %v", attempts, err))
		return
	}

	wait := Backoff(attempts)
	if q.sendBy.Valid && time.Now().Add(wait).After(q.sendBy.Time) {
		w.giveUp(ctx, q, attempts, fmt.Sprintf("next try would be after its send-by time; last error: %v", err))
		return
	}
	log.Printf("outbox: %s email %s failed (attempt %d of %d), retrying in %s: %v",
		q.kind, q.publicID, attempts, MaxAttempts, wait.Round(time.Second), err)
	if _, dbErr := w.db.ExecContext(ctx, `
		UPDATE outgoing_emails
		SET retry_count = $2, reason_for_failure = $3, last_retry_at = NOW(),
		    next_attempt_at = NOW() + $4 * INTERVAL '1 second', updated_at = NOW()
		WHERE id = $1
	`, q.id, attempts, err.Error(), wait.Seconds()); dbErr != nil {
		log.Printf("outbox: failed to schedule retry of email %s: %v", q.publicID, dbErr)
	}
}

// giveUp marks an email failed for good.
func (w *Worker) giveUp(ctx context.Context, q queued, attempts int, reason string) {
	// Grep for "EMAIL FAILED" to alert on emails that gave up.
	log.Printf("EMAIL FAILED: %s email %s: %s", q.kind, q.publicID, reason)
	if _, err := w.db.ExecContext(ctx, `
		UPDATE outgoing_emails
		SET status = 'failed', retry_count = $2, reason_for_failure = $3,
		    last_retry_at = NOW(), next_attempt_at = NULL, updated_at = NOW()
		WHERE id = $1
	`, q.id, attempts, reason); err != nil {
		log.Printf("outbox: failed to mark email %s failed: %v", q.publicID, err)
	}
}
