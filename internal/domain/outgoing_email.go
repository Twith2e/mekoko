package domain

import "time"

type OutgoingEmail struct {
	ID               int64
	PublicID         string
	MessageID        string
	Subject          string
	Recipient        int64
	ReasonForFailure string
	Status           string
	EmailStruct      Email
	LastRetryAt      time.Time
	DeliveredAt      time.Time
	RetryCount       int
}
