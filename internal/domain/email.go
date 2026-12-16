package domain

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
)

type Email struct {
	Sender        string
	SenderName    string
	Recipient     string
	RecipientName string
	Subject       string
	HtmlContent   string
}

// Value implements driver.Valuer so Email can be passed directly as a query
// argument. database/sql only accepts its built-in driver.Value types or a
// Valuer, so we encode the struct as JSON for the jsonb column.
//
// It returns a string, not []byte: the connection uses lib/pq's
// binary_parameters (see database.NewPostgresDB), which sends []byte
// arguments in binary format, and Postgres then rejects JSON text as binary
// jsonb ("unsupported jsonb version number 123").
func (e Email) Value() (driver.Value, error) {
	b, err := json.Marshal(e)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

// Scan implements sql.Scanner so a jsonb value can be decoded back into an
// Email when reading rows.
func (e *Email) Scan(src any) error {
	if src == nil {
		*e = Email{}
		return nil
	}

	var data []byte
	switch v := src.(type) {
	case []byte:
		data = v
	case string:
		data = []byte(v)
	default:
		return fmt.Errorf("domain.Email: cannot scan %T into Email", src)
	}

	return json.Unmarshal(data, e)
}
