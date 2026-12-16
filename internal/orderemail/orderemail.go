// Package orderemail renders the emails customers get about their orders and
// queues them in the outbox, which sends them with retries.
//
// Queue an email inside the transaction that makes the change it reports
// (the order being paid, shipped, cancelled ...), so the customer is emailed
// if and only if the change commits. Call Mailer.Wake after committing to
// send it straight away.
package orderemail

import (
	"bytes"
	"context"
	"database/sql"
	"embed"
	"fmt"
	"html/template"
	"strings"
	"time"

	"mekoko/internal/domain"
	"mekoko/internal/outbox"
)

// Kinds of email. Each is also the name of its body template, plus "_body".
const (
	OrderConfirmed  = "order_confirmed"
	OrderShipped    = "order_shipped"
	OrderDelivered  = "order_delivered"
	OrderCancelled  = "order_cancelled"
	PaymentRefunded = "payment_refunded"
	RefundProcessed = "refund_processed"
)

var subjects = map[string]string{
	OrderConfirmed:  "Thanks for your order",
	OrderShipped:    "Your order is on its way",
	OrderDelivered:  "Your order has been delivered",
	OrderCancelled:  "Your order has been cancelled",
	PaymentRefunded: "We've refunded your payment",
	RefundProcessed: "Your refund has been processed",
}

//go:embed templates/emails.html
var templateFS embed.FS

// templates is parsed once; html/template escapes customer names, product
// names, addresses and the admin's cancellation reason.
var templates = template.Must(template.ParseFS(templateFS, "templates/emails.html"))

// DB is satisfied by *sql.DB and *sql.Tx.
type DB interface {
	outbox.DBTX
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// Notifier wakes the outbox worker.
type Notifier interface {
	Wake()
}

// Details is what an email says beyond the order itself.
type Details struct {
	// AmountKobo is the amount refunded, for refund and cancellation
	// emails. Zero means nothing was charged.
	AmountKobo int64
	// Reason is the admin's reason for cancelling.
	Reason string
}

// Mailer queues order emails.
type Mailer struct {
	from     string
	appName  string
	notifier Notifier
}

// New returns a Mailer sending from the address `from`. notifier may be nil;
// queued emails are then sent on the outbox worker's next poll.
func New(from, appName string, notifier Notifier) *Mailer {
	return &Mailer{from: from, appName: appName, notifier: notifier}
}

// Wake asks the outbox worker to send queued emails now. Call it after the
// transaction that queued them commits.
func (m *Mailer) Wake() {
	if m != nil && m.notifier != nil {
		m.notifier.Wake()
	}
}

// Queue renders an email of the given kind about order orderID and queues
// it. dedupeKey identifies the event: a second Queue with the same key is
// ignored. db is the transaction making the change, or the pool.
func (m *Mailer) Queue(ctx context.Context, db DB, kind, dedupeKey string, orderID int64, details Details) error {
	data, userID, recipient, err := m.load(ctx, db, kind, orderID)
	if err != nil {
		return fmt.Errorf("load order %d for %s email: %w", orderID, kind, err)
	}
	if details.AmountKobo > 0 {
		data.Amount = FormatNaira(details.AmountKobo)
	}
	data.Reason = details.Reason

	html, err := Render(kind, data)
	if err != nil {
		return err
	}

	return outbox.Enqueue(ctx, db, outbox.Message{
		UserID:    userID,
		Kind:      kind,
		DedupeKey: dedupeKey,
		Email: domain.Email{
			Sender:        m.from,
			SenderName:    m.appName,
			Recipient:     recipient,
			RecipientName: data.FirstName,
			Subject:       data.Subject,
			HtmlContent:   html,
		},
	})
}

// Data is what the templates are filled with.
type Data struct {
	AppName      string
	Subject      string
	FirstName    string
	OrderID      string
	ShortOrderID string
	Year         int

	// Refunds and cancellations.
	Amount string
	Reason string

	// Confirmation and shipping.
	Items       []Item
	Subtotal    string
	DeliveryFee string
	Discount    string
	Total       string
	Address     Address
}

type Item struct {
	Name     string
	Quantity int64
	Total    string
}

type Address struct {
	Name    string
	Phone   string
	Lines   []string
	Country string
}

func (m *Mailer) load(ctx context.Context, db DB, kind string, orderID int64) (Data, int64, string, error) {
	var (
		d                                 Data
		userID                            int64
		email                             string
		subtotal, deliveryFee, discount   int64
		total                             int64
		line1, line2, city, state, postal string
	)
	err := db.QueryRowContext(ctx, `
		SELECT u.id, u.email, u.first_name, o.public_id,
		       o.subtotal, o.delivery_fee, COALESCE(o.discount_amount, 0), o.total_amount,
		       o.recipient_name, o.phone, o.address_line1, COALESCE(o.address_line2, ''),
		       o.city, o.state, o.postal_code, o.country
		FROM orders o
		JOIN users u ON u.id = o.user_id
		WHERE o.id = $1
	`, orderID).Scan(&userID, &email, &d.FirstName, &d.OrderID,
		&subtotal, &deliveryFee, &discount, &total,
		&d.Address.Name, &d.Address.Phone, &line1, &line2,
		&city, &state, &postal, &d.Address.Country)
	if err != nil {
		return d, 0, "", err
	}

	d.AppName = m.appName
	d.Subject = subjects[kind]
	d.ShortOrderID = ShortOrderID(d.OrderID)
	d.Year = time.Now().Year()
	d.Subtotal = FormatNaira(subtotal)
	d.DeliveryFee = FormatNaira(deliveryFee)
	if discount > 0 {
		d.Discount = FormatNaira(discount)
	}
	d.Total = FormatNaira(total)
	d.Address.Lines = nonEmpty(line1, line2, joinNonEmpty(", ", city, state, postal))

	if kind == OrderConfirmed {
		rows, err := db.QueryContext(ctx, `
			SELECT product_name_snapshot, quantity, total_price
			FROM order_items
			WHERE order_id = $1
			ORDER BY id
		`, orderID)
		if err != nil {
			return d, 0, "", err
		}
		defer rows.Close()
		for rows.Next() {
			var it Item
			var itemTotal int64
			if err := rows.Scan(&it.Name, &it.Quantity, &itemTotal); err != nil {
				return d, 0, "", err
			}
			it.Total = FormatNaira(itemTotal)
			d.Items = append(d.Items, it)
		}
		if err := rows.Err(); err != nil {
			return d, 0, "", err
		}
	}

	return d, userID, email, nil
}

// Render fills the layout with the body for kind.
func Render(kind string, data Data) (string, error) {
	t, err := templates.Clone()
	if err != nil {
		return "", err
	}
	body := t.Lookup(kind + "_body")
	if body == nil {
		return "", fmt.Errorf("no email template for %q", kind)
	}
	if _, err := t.AddParseTree("body", body.Tree); err != nil {
		return "", err
	}

	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "layout", data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// ShortOrderID is the first block of the order's UUID, upper-cased: easier
// to read out than the whole id, which the email also shows.
func ShortOrderID(publicID string) string {
	short, _, _ := strings.Cut(publicID, "-")
	return "#" + strings.ToUpper(short)
}

// FormatNaira formats kobo as naira, e.g. 1500050 -> "₦15,000.50".
func FormatNaira(kobo int64) string {
	sign := ""
	if kobo < 0 {
		sign = "-"
		kobo = -kobo
	}
	naira := fmt.Sprintf("%d", kobo/100)
	var grouped strings.Builder
	for i, digit := range naira {
		if i > 0 && (len(naira)-i)%3 == 0 {
			grouped.WriteByte(',')
		}
		grouped.WriteRune(digit)
	}
	return fmt.Sprintf("%s₦%s.%02d", sign, grouped.String(), kobo%100)
}

func nonEmpty(values ...string) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func joinNonEmpty(sep string, values ...string) string {
	return strings.Join(nonEmpty(values...), sep)
}
