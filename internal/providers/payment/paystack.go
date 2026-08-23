package payment

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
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

func (p *Paystack) InitializeTransaction(ctx context.Context, amount int64, email, callbackURL string) (*InitializeTransactionResponse, error) {
	url := p.BaseURL + "/transaction/initialize"

	payload := InitializeTransactionRequest{
		Amount:      amount,
		Email:       email,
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

	log.Printf("Transaction initialized successfully for email: %s", email)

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
	url := fmt.Sprintf("%s/transaction/verify/%s", p.BaseURL, reference)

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
