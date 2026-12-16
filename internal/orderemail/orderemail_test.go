package orderemail

import (
	"strings"
	"testing"
)

func TestFormatNaira(t *testing.T) {
	cases := map[int64]string{
		0:          "₦0.00",
		5:          "₦0.05",
		100:        "₦1.00",
		99999:      "₦999.99",
		100000:     "₦1,000.00",
		1500050:    "₦15,000.50",
		123456789:  "₦1,234,567.89",
		-250000:    "-₦2,500.00",
		1000000000: "₦10,000,000.00",
	}
	for kobo, want := range cases {
		if got := FormatNaira(kobo); got != want {
			t.Errorf("FormatNaira(%d) = %q, want %q", kobo, got, want)
		}
	}
}

func TestShortOrderID(t *testing.T) {
	if got := ShortOrderID("6f084b49-f9a0-49b3-b9b4-bd39e0e6f480"); got != "#6F084B49" {
		t.Errorf("ShortOrderID = %q", got)
	}
}

func baseData() Data {
	return Data{
		AppName:      "Mekoko",
		FirstName:    "Ada",
		OrderID:      "6f084b49-f9a0-49b3-b9b4-bd39e0e6f480",
		ShortOrderID: "#6F084B49",
		Year:         2026,
		Subtotal:     "₦20,000.00",
		DeliveryFee:  "₦5,000.00",
		Total:        "₦25,000.00",
		Address: Address{
			Name:    "Ada <Obi>",
			Phone:   "08012345678",
			Lines:   []string{"12 Allen Avenue", "Ikeja, Lagos, 100001"},
			Country: "Nigeria",
		},
	}
}

func render(t *testing.T, kind string, d Data) string {
	t.Helper()
	html, err := Render(kind, d)
	if err != nil {
		t.Fatalf("%s: %v", kind, err)
	}
	return html
}

func assertContains(t *testing.T, kind, html string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(html, want) {
			t.Errorf("%s email missing %q", kind, want)
		}
	}
}

func TestRenderCancellation(t *testing.T) {
	paid := baseData()
	paid.Amount = "₦15,000.00"
	paid.Reason = "Out of <b>yarn</b> & thread"
	html := render(t, OrderCancelled, paid)
	assertContains(t, OrderCancelled, html, "Hi Ada", "#6F084B49", "₦15,000.00", "started a full refund",
		"Out of &lt;b&gt;yarn&lt;/b&gt; &amp; thread", paid.OrderID)
	if strings.Contains(html, "<b>yarn") {
		t.Error("cancellation reason was not escaped")
	}

	html = render(t, OrderCancelled, baseData())
	if !strings.Contains(html, "weren't charged") || strings.Contains(html, "refund") {
		t.Error("unpaid cancellation email should say no charge and not mention a refund")
	}
}

func TestRenderRefunds(t *testing.T) {
	d := baseData()
	d.Amount = "₦15,000.00"
	for _, kind := range []string{PaymentRefunded, RefundProcessed} {
		assertContains(t, kind, render(t, kind, d), "₦15,000.00", "#6F084B49")
	}

	nameless := baseData()
	nameless.FirstName = ""
	assertContains(t, RefundProcessed, render(t, RefundProcessed, nameless), "Hi there")
}

func TestRenderConfirmation(t *testing.T) {
	d := baseData()
	d.Items = []Item{
		{Name: "Chunky <script>Scarf</script>", Quantity: 2, Total: "₦12,000.00"},
		{Name: "Beanie", Quantity: 1, Total: "₦8,000.00"},
	}
	html := render(t, OrderConfirmed, d)
	assertContains(t, OrderConfirmed, html,
		"#6F084B49", "Beanie &times; 1", "₦12,000.00", "₦8,000.00",
		"₦20,000.00", "₦5,000.00", "₦25,000.00",
		"Ada &lt;Obi&gt;", "12 Allen Avenue", "Ikeja, Lagos, 100001", "Nigeria", "08012345678")
	if strings.Contains(html, "<script>") || strings.Contains(html, "<Obi>") {
		t.Error("product name or address was not escaped")
	}
	if strings.Contains(html, "Discount") {
		t.Error("discount row shown with no discount")
	}

	d.Discount = "₦1,000.00"
	assertContains(t, OrderConfirmed, render(t, OrderConfirmed, d), "Discount", "-₦1,000.00")
}

func TestRenderShipping(t *testing.T) {
	assertContains(t, OrderShipped, render(t, OrderShipped, baseData()),
		"on its way", "#6F084B49", "12 Allen Avenue", "08012345678")
	assertContains(t, OrderDelivered, render(t, OrderDelivered, baseData()),
		"has been delivered", "#6F084B49")
}

func TestEveryKindHasATemplateAndSubject(t *testing.T) {
	if _, err := Render("nope", baseData()); err == nil {
		t.Error("unknown kind should fail")
	}
	for kind, subject := range subjects {
		if templates.Lookup(kind+"_body") == nil {
			t.Errorf("no template for %s", kind)
		}
		if subject == "" {
			t.Errorf("no subject for %s", kind)
		}
	}
}

func TestAddressLines(t *testing.T) {
	got := nonEmpty("12 Allen Avenue", "  ", joinNonEmpty(", ", "Ikeja", "", "100001"))
	if len(got) != 2 || got[1] != "Ikeja, 100001" {
		t.Errorf("address lines = %q", got)
	}
}
