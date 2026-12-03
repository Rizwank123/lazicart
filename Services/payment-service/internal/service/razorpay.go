package service

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/Rizwank123/LahziCart/payment-service/internal/config"
	"github.com/Rizwank123/LahziCart/payment-service/internal/models"
	"go.uber.org/zap"
)

type razorpayService struct {
	cfg   *config.PaymentConfig
	logger *zap.Logger
	client *http.Client
}

func NewRazorpayService(cfg *config.PaymentConfig, logger *zap.Logger) models.RazorpayService {
	return &razorpayService{
		cfg:    cfg,
		logger: logger,
		client: &http.Client{Timeout: 10 * time.Second},
	}
}

type razorpayOrderRequest struct {
	Amount   int64  `json:"amount"` // amount in paise
	Currency string `json:"currency"`
	Receipt  string `json:"receipt,omitempty"`
	Notes    map[string]string `json:"notes,omitempty"`
}

type razorpayOrderResponse struct {
	ID       string `json:"id"`
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
	Receipt  string `json:"receipt"`
	Status   string `json:"status"`
}

func (s *razorpayService) CreateOrder(amount float64, currency, receipt string) (*models.RazorpayOrder, error) {
	if s.cfg.RazorpayKeyID == "" || s.cfg.RazorpayKeySecret == "" {
		return nil, errors.New("razorpay credentials are not configured")
	}

	amountPaise := int64(amount * 100)
	req := razorpayOrderRequest{
		Amount:   amountPaise,
		Currency: currency,
		Receipt:  receipt,
		Notes:    map[string]string{"purpose": "lahzicart_order"},
	}
	body, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequestWithContext(context.Background(), http.MethodPost, s.cfg.RazorpayBaseURL+"/orders", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.SetBasicAuth(s.cfg.RazorpayKeyID, s.cfg.RazorpayKeySecret)
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("razorpay request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("razorpay returned %d: %s", resp.StatusCode, string(respBody))
	}

	var order razorpayOrderResponse
	if err := json.Unmarshal(respBody, &order); err != nil {
		return nil, err
	}

	return &models.RazorpayOrder{
		ID:      order.ID,
		Amount:  float64(order.Amount) / 100,
		Currency: order.Currency,
		Receipt: order.Receipt,
		KeyID:   s.cfg.RazorpayKeyID,
		Status:  order.Status,
	}, nil
}

func (s *razorpayService) VerifySignature(orderID, paymentID, signature string) bool {
	if s.cfg.RazorpayKeySecret == "" {
		return false
	}
	message := orderID + "|" + paymentID
	mac := hmac.New(sha256.New, []byte(s.cfg.RazorpayKeySecret))
	mac.Write([]byte(message))
	expected := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(signature))
}
