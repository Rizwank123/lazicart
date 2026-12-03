package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Rizwank123/LahziCart/payment-service/internal/config"
	"github.com/Rizwank123/LahziCart/payment-service/internal/models"
	"github.com/Rizwank123/LahziCart/shared/events"
	kafkabroker "github.com/Rizwank123/LahziCart/shared/messaging/kafkaBroker"
	"github.com/gofrs/uuid/v5"
	"go.uber.org/zap"
)

type PaymentServiceImpl struct {
	repo      models.PaymentRepository
	razorpay  models.RazorpayService
	kafka     *kafkabroker.Producer
	logger    *zap.Logger
	cfg       *config.PaymentConfig
}

func NewPaymentService(repo models.PaymentRepository, razorpay models.RazorpayService, kafka *kafkabroker.Producer, cfg *config.PaymentConfig, logger *zap.Logger) models.PaymentService {
	return &PaymentServiceImpl{repo: repo, razorpay: razorpay, kafka: kafka, cfg: cfg, logger: logger}
}

func (s *PaymentServiceImpl) CreatePayment(in models.CreatePaymentInput, idempotencyKey string) (*models.Payment, error) {
	if in.OrderID == uuid.Nil || in.UserID == uuid.Nil || in.Amount <= 0 {
		return nil, errors.New("order_id, user_id and positive amount are required")
	}
	if in.Currency == "" {
		in.Currency = "INR"
	}
	if in.Provider == "" {
		in.Provider = models.ProviderCOD
	}
	switch in.Provider {
	case models.ProviderCOD:
		// Cash on Delivery: payment is collected at delivery time.
	case models.ProviderRazorpay:
		// Razorpay: create an order first so the frontend can open checkout.
		order, err := s.razorpay.CreateOrder(in.Amount, in.Currency, in.RazorpayReceipt)
		if err != nil {
			return nil, fmt.Errorf("razorpay order creation failed: %w", err)
		}
		transactionID := order.ID
		payment := &models.Payment{
			OrderID:       in.OrderID,
			UserID:        in.UserID,
			Amount:        in.Amount,
			Currency:      in.Currency,
			Provider:      in.Provider,
			Status:        "pending",
			TransactionID: &transactionID,
		}
		created, err := s.repo.Create(context.Background(), payment, idempotencyKey, "")
		if err != nil {
			return nil, err
		}
		// Attach Razorpay order metadata so the frontend can init checkout.
		created.TransactionID = &transactionID
		return created, nil
	default:
		return nil, errors.New("unsupported payment provider: " + in.Provider)
	}

	requestHash := ""
	if idempotencyKey != "" {
		requestData, err := json.Marshal(in)
		if err != nil {
			return nil, err
		}
		requestHash = fmt.Sprintf("%x", sha256.Sum256(requestData))
	}
	payment := &models.Payment{OrderID: in.OrderID, UserID: in.UserID, Amount: in.Amount, Currency: in.Currency, Provider: in.Provider, Status: "pending"}
	created, err := s.repo.Create(context.Background(), payment, idempotencyKey, requestHash)
	if err != nil {
		return nil, err
	}
	return created, nil
}

func (s *PaymentServiceImpl) GetPayment(id uuid.UUID) (*models.Payment, error) {
	return s.repo.Get(context.Background(), id)
}

func (s *PaymentServiceImpl) GetByOrderID(orderID uuid.UUID) (*models.Payment, error) {
	return s.repo.GetByOrderID(context.Background(), orderID)
}

func (s *PaymentServiceImpl) GetByRazorpayOrderID(razorpayOrderID string) (*models.Payment, error) {
	return s.repo.GetByRazorpayOrderID(context.Background(), razorpayOrderID)
}

func (s *PaymentServiceImpl) CreateRazorpayOrder(amount float64, currency, receipt string) (*models.RazorpayOrder, error) {
	if amount <= 0 {
		return nil, errors.New("amount must be positive")
	}
	if currency == "" {
		currency = "INR"
	}
	return s.razorpay.CreateOrder(amount, currency, receipt)
}

func (s *PaymentServiceImpl) VerifyRazorpaySignature(orderID, paymentID, signature string) bool {
	return s.razorpay.VerifySignature(orderID, paymentID, signature)
}

func (s *PaymentServiceImpl) UpdateStatus(id uuid.UUID, in models.UpdatePaymentStatusInput) (*models.Payment, error) {
	if in.Status == "" {
		return nil, errors.New("status is required")
	}
	if err := s.repo.UpdateStatus(context.Background(), id, in.Status, in.TransactionID, in.FailureReason); err != nil {
		return nil, err
	}
	payment, err := s.repo.Get(context.Background(), id)
	if err != nil {
		return nil, err
	}
	switch in.Status {
	case "succeeded":
		s.publish(events.PaymentSucceeded, payment)
	case "failed":
		s.publish(events.PaymentFailed, payment)
	}
	return payment, nil
}

func (s *PaymentServiceImpl) publish(topic string, payment *models.Payment) {
	if s.kafka == nil {
		return
	}
	tx := ""
	if payment.TransactionID != nil {
		tx = *payment.TransactionID
	}
	data, err := json.Marshal(events.PaymentEvent{
		EventType:     topic,
		Version:       1,
		PaymentID:     payment.ID.String(),
		OrderID:       payment.OrderID.String(),
		UserID:        payment.UserID.String(),
		Amount:        payment.Amount,
		Currency:      payment.Currency,
		TransactionID: tx,
		OccurredAt:    time.Now(),
	})
	if err != nil {
		s.logger.Error("failed to marshal payment event", zap.Error(err))
		return
	}
	if err := s.kafka.Publish(context.Background(), topic, data); err != nil {
		s.logger.Error("failed to publish payment event", zap.String("topic", topic), zap.Error(err))
	}
}
