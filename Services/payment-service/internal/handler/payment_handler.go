package handler

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/Rizwank123/LahziCart/payment-service/internal/models"
	"github.com/Rizwank123/LahziCart/shared/identity"
	"github.com/Rizwank123/LahziCart/shared/response"
	"github.com/gofrs/uuid/v5"
	"github.com/labstack/echo/v4"
	"go.uber.org/zap"
)

type PaymentHandler struct {
	service   models.PaymentService
	razorpayKeySecret string
	logger    *zap.Logger
}

func NewPaymentHandler(service models.PaymentService, razorpayKeySecret string, logger *zap.Logger) *PaymentHandler {
	return &PaymentHandler{service: service, razorpayKeySecret: razorpayKeySecret, logger: logger}
}

func (h *PaymentHandler) Create(c echo.Context) error {
	var in models.CreatePaymentInput
	if err := c.Bind(&in); err != nil {
		return c.JSON(http.StatusBadRequest, response.Error("invalid request"))
	}
	if err := identity.RequireOwnershipUUID(c, in.UserID); err != nil {
		return err
	}
	payment, err := h.service.CreatePayment(in, c.Request().Header.Get("Idempotency-Key"))
	if err != nil {
		if errors.Is(err, models.ErrIdempotencyKeyConflict) {
			return c.JSON(http.StatusConflict, response.Error(err.Error()))
		}
		return c.JSON(http.StatusBadRequest, response.Error(err.Error()))
	}
	return c.JSON(http.StatusCreated, response.Success("payment created", payment))
}

func (h *PaymentHandler) Get(c echo.Context) error {
	id, err := uuid.FromString(c.Param("id"))
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.Error("invalid payment id"))
	}
	payment, err := h.service.GetPayment(id)
	if err != nil {
		return c.JSON(http.StatusNotFound, response.Error("payment not found"))
	}
	if err := identity.RequireOwnershipUUID(c, payment.UserID); err != nil {
		return err
	}
	return c.JSON(http.StatusOK, response.Success("payment found", payment))
}

func (h *PaymentHandler) GetByOrder(c echo.Context) error {
	orderID, err := uuid.FromString(c.Param("order_id"))
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.Error("invalid order id"))
	}
	payment, err := h.service.GetByOrderID(orderID)
	if err != nil {
		return c.JSON(http.StatusNotFound, response.Error("payment not found"))
	}
	if err := identity.RequireOwnershipUUID(c, payment.UserID); err != nil {
		return err
	}
	return c.JSON(http.StatusOK, response.Success("payment found", payment))
}

func (h *PaymentHandler) UpdateStatus(c echo.Context) error {
	id, err := uuid.FromString(c.Param("id"))
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.Error("invalid payment id"))
	}
	payment, err := h.service.GetPayment(id)
	if err != nil {
		return c.JSON(http.StatusNotFound, response.Error("payment not found"))
	}
	if err := identity.RequireOwnershipUUID(c, payment.UserID); err != nil {
		return err
	}
	var in models.UpdatePaymentStatusInput
	if err := c.Bind(&in); err != nil {
		return c.JSON(http.StatusBadRequest, response.Error("invalid request"))
	}
	payment, err = h.service.UpdateStatus(id, in)
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.Error(err.Error()))
	}
	return c.JSON(http.StatusOK, response.Success("payment updated", payment))
}

// CreateRazorpayOrder creates a Razorpay order for checkout. The frontend uses
// the returned order id and key id to open the Razorpay checkout.
func (h *PaymentHandler) CreateRazorpayOrder(c echo.Context) error {
	var in struct {
		OrderID        uuid.UUID `json:"order_id"`
		Amount         float64   `json:"amount"`
		Currency       string    `json:"currency"`
		RazorpayReceipt string    `json:"razorpay_receipt,omitempty"`
	}
	if err := c.Bind(&in); err != nil {
		return c.JSON(http.StatusBadRequest, response.Error("invalid request"))
	}
	if in.OrderID == uuid.Nil || in.Amount <= 0 {
		return c.JSON(http.StatusBadRequest, response.Error("order_id and positive amount are required"))
	}
	if in.Currency == "" {
		in.Currency = "INR"
	}
	order, err := h.service.CreateRazorpayOrder(in.Amount, in.Currency, in.RazorpayReceipt)
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.Error(err.Error()))
	}
	return c.JSON(http.StatusCreated, response.Success("razorpay order created", order))
}

// VerifyRazorpayPayment verifies a Razorpay payment signature and updates the
// payment status accordingly.
func (h *PaymentHandler) VerifyRazorpayPayment(c echo.Context) error {
	var in struct {
		OrderID    string `json:"order_id"`
		PaymentID  string `json:"payment_id"`
		Signature  string `json:"signature"`
	}
	if err := c.Bind(&in); err != nil {
		return c.JSON(http.StatusBadRequest, response.Error("invalid request"))
	}
	if in.OrderID == "" || in.PaymentID == "" || in.Signature == "" {
		return c.JSON(http.StatusBadRequest, response.Error("order_id, payment_id and signature are required"))
	}
	if !h.service.VerifyRazorpaySignature(in.OrderID, in.PaymentID, in.Signature) {
		return c.JSON(http.StatusBadRequest, response.Error("invalid razorpay signature"))
	}
	// Find the payment by razorpay order id and mark it succeeded.
	payment, err := h.service.GetByRazorpayOrderID(in.OrderID)
	if err != nil {
		return c.JSON(http.StatusNotFound, response.Error("payment not found"))
	}
	if err := identity.RequireOwnershipUUID(c, payment.UserID); err != nil {
		return err
	}
	if _, err := h.service.UpdateStatus(payment.ID, models.UpdatePaymentStatusInput{
		Status:        "succeeded",
		TransactionID: &in.OrderID,
	}); err != nil {
		return c.JSON(http.StatusBadRequest, response.Error(err.Error()))
	}
	return c.JSON(http.StatusOK, response.Success("payment verified", payment))
}

// RazorpayWebhook handles Razorpay payment.webhook events.
// Razorpay sends payment.captured, payment.failed, order.paid, etc.
func (h *PaymentHandler) RazorpayWebhook(c echo.Context) error {
	signature := c.Request().Header.Get("X-Razorpay-Signature")
	if signature == "" {
		return c.JSON(http.StatusBadRequest, response.Error("missing razorpay signature"))
	}

	body, err := io.ReadAll(c.Request().Body)
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.Error("could not read request body"))
	}

	if !verifyRazorpaySignature(string(body), signature, h.razorpayKeySecret) {
		h.logger.Warn("razorpay webhook signature verification failed")
		return c.JSON(http.StatusUnauthorized, response.Error("invalid signature"))
	}

	var event struct {
		Event string `json:"event"`
		Payload struct {
			Payment struct {
				Entity struct {
					ID            string `json:"id"`
					OrderID       string `json:"order_id"`
					Status        string `json:"status"`
					FailureReason string `json:"failure_reason,omitempty"`
				} `json:"entity"`
			} `json:"payment"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(body, &event); err != nil {
		return c.JSON(http.StatusBadRequest, response.Error("invalid webhook payload"))
	}

	razorpayOrderID := event.Payload.Payment.Entity.OrderID
	status := event.Payload.Payment.Entity.Status
	failureReason := event.Payload.Payment.Entity.FailureReason

	// Find the payment by its Razorpay order id stored in transaction_id.
	payment, err := h.service.GetByRazorpayOrderID(razorpayOrderID)
	if err != nil {
		h.logger.Warn("razorpay webhook: payment not found for order", zap.String("order_id", razorpayOrderID))
		return c.NoContent(http.StatusOK)
	}

	var txID, failure *string
	if status == "captured" || status == "authorized" {
		txID = &razorpayOrderID
		status = "succeeded"
	} else if status == "failed" {
		failure = &failureReason
		status = "failed"
	} else {
		return c.NoContent(http.StatusOK)
	}

	if _, err := h.service.UpdateStatus(payment.ID, models.UpdatePaymentStatusInput{
		Status:        status,
		TransactionID: txID,
		FailureReason: failure,
	}); err != nil {
		h.logger.Error("razorpay webhook: failed to update payment", zap.Error(err))
		return c.JSON(http.StatusInternalServerError, response.Error("could not update payment"))
	}

	return c.NoContent(http.StatusOK)
}

func verifyRazorpaySignature(body, signature, secret string) bool {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	expected := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(signature))
}
