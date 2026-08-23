package errors

type PaystackError struct {
	Status  int
	Message string
}

func (e *PaystackError) Error() string {
	return e.Message
}
