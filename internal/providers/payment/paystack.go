package payment

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	neturl "net/url"
	"strings"
	"time"

	appErr "mekoko/internal/errors"
)

type Paystack struct {
	SecretKey string
	BaseURL   string
	Client    *http.Client
}

func NewPaystack(secretKey string, baseURL string) *Paystack {
	if secretKey == "" {
		panic("Paystack secret key is required")
	}
	if baseURL == "" {
		panic("Paystack base URL is required")
	}

	return &Paystack{
		SecretKey: secretKey,
		BaseURL:   baseURL,
		Client:    &http.Client{Timeout: time.Second * 15},
	}
}

// InitializeTransaction opens a Paystack transaction under our own reference,
// so the payment row can be saved before Paystack is called.
func (p *Paystack) InitializeTransaction(ctx context.Context, amount int64, email, reference, callbackURL string) (*InitializeTransactionResponse, error) {
	url := p.BaseURL + "/transaction/initialize"

	payload := InitializeTransactionRequest{
		Amount:      amount,
		Email:       email,
		Reference:   reference,
		CallbackURL: callbackURL,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		log.Printf("Failed to marshal payload: %v", err)
		return nil, appErr.ErrServiceUnavailable
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewBuffer(body))
	if err != nil {
		log.Printf("Failed to create request: %v", err)
		return nil, appErr.ErrServiceUnavailable
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.SecretKey)

	resp, err := p.Client.Do(req)
	if err != nil {
		log.Printf("Failed to send request: %v", err)
		return nil, appErr.ErrServiceUnavailable
	}

	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		log.Printf("Received non-OK response: %d, body: %s", resp.StatusCode, body)
		return nil, &appErr.PaystackError{Status: resp.StatusCode, Message: string(body)}
	}

	var result InitializeTransactionResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		log.Printf("Failed to decode response: %v", err)
		return nil, appErr.ErrServiceUnavailable
	}
	return &result, nil
}

func (p *Paystack) ValidateSignature(ctx context.Context, signature string, body []byte) bool {
	signature = strings.TrimSpace(signature)
	if signature == "" {
		return false
	}

	mac := hmac.New(sha512.New, []byte(p.SecretKey))
	_, err := mac.Write(body)
	if err != nil {
		return false
	}

	result := mac.Sum(nil)
	computed := hex.EncodeToString(result)

	return hmac.Equal([]byte(computed), []byte(signature))
}

func (p *Paystack) VerifyTransaction(ctx context.Context, reference string) (*VerifyTransactionResponse, error) {
	// The reference can come from a URL path the client controls; escape it
	// so it can only ever be one path segment of this endpoint.
	url := fmt.Sprintf("%s/transaction/verify/%s", p.BaseURL, neturl.PathEscape(reference))

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Authorization", "Bearer "+p.SecretKey)

	resp, err := p.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(resp.Body)
		log.Printf("Received non-OK response: %d, body: %s", resp.StatusCode, body)
		return nil, &appErr.PaystackError{Status: resp.StatusCode, Message: string(body)}
	}

	var result VerifyTransactionResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		log.Printf("Failed to decode response: %v", err)
		return nil, appErr.ErrServiceUnavailable
	}
	return &result, nil
}

// CreateRefund asks Paystack to refund amount (kobo) of the transaction with
// this reference. Paystack queues it; the result arrives later by webhook
// or through FetchRefund.
func (p *Paystack) CreateRefund(ctx context.Context, reference string, amount int64, currency, merchantNote string) (*RefundResponse, error) {
	body, err := json.Marshal(CreateRefundRequest{
		Transaction:  reference,
		Amount:       amount,
		Currency:     currency,
		MerchantNote: merchantNote,
	})
	if err != nil {
		return nil, err
	}

	return p.doRefundRequest(ctx, http.MethodPost, p.BaseURL+"/refund", body)
}

// FetchRefund returns the current state of a refund.
func (p *Paystack) FetchRefund(ctx context.Context, refundID int64) (*RefundResponse, error) {
	return p.doRefundRequest(ctx, http.MethodGet, fmt.Sprintf("%s/refund/%d", p.BaseURL, refundID), nil)
}

func (p *Paystack) doRefundRequest(ctx context.Context, method, url string, body []byte) (*RefundResponse, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}

	req, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+p.SecretKey)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := p.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		respBody, _ := io.ReadAll(resp.Body)
		log.Printf("paystack %s %s: non-OK response %d: %s", method, req.URL.Path, resp.StatusCode, respBody)
		return nil, &appErr.PaystackError{Status: resp.StatusCode, Message: paystackMessage(respBody)}
	}

	var result RefundResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil || result.Data.ID == 0 {
		return nil, fmt.Errorf("%w: %v", ErrUnreadableResponse, err)
	}
	return &result, nil
}

// ErrUnreadableResponse means Paystack answered with success but the reply
// could not be read, so whether the request took effect is unknown.
var ErrUnreadableResponse = errors.New("paystack reply could not be read")

// paystackMessage pulls the human-readable "message" out of a Paystack
// error body, falling back to the raw body.
func paystackMessage(body []byte) string {
	var parsed struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &parsed) == nil && parsed.Message != "" {
		return parsed.Message
	}
	return strings.TrimSpace(string(body))
}
