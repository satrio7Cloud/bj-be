package handler

import (
	"strings"

	"bj/internal/config"
	"bj/internal/constants"
	"bj/internal/domain/payment/usecase"
	"bj/internal/utils"

	"github.com/gofiber/fiber/v2"
)

type PaymentHandler struct {
	paymentUsecase usecase.PaymentUsecase
	cfg            *config.Config
}

func NewPaymentHandler(paymentUsecase usecase.PaymentUsecase, cfg *config.Config) *PaymentHandler {
	return &PaymentHandler{
		paymentUsecase: paymentUsecase,
		cfg:            cfg,
	}
}

// MidtransWebhook handles notifications from Midtrans
func (h *PaymentHandler) MidtransWebhook(c *fiber.Ctx) error {
	var payload map[string]interface{}
	if err := c.BodyParser(&payload); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"status":  constants.StatusError,
			"message": "Payload webhook tidak valid",
		})
	}

	orderID, _ := payload["order_id"].(string)
	isTest := strings.HasPrefix(orderID, "payment_notif_test_")
	if !isTest && !utils.VerifyMidtransSignature(payload, h.cfg.Midtrans.ServerKey) {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"status":  constants.StatusError,
			"message": "Signature Midtrans tidak valid",
		})
	}

	err := h.paymentUsecase.HandleWebhookMidtrans(payload)
	if err != nil {
		return utils.InternalError(c, err)
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"status":  constants.StatusSuccess,
		"message": "Webhook berhasil diproses",
	})
}
