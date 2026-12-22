package utils

import (
	"crypto/sha512"
	"fmt"
	"strings"
)

// VerifyMidtransSignature validates the SHA512 signature from Midtrans notifications:
// SHA512(order_id + status_code + gross_amount + server_key)
func VerifyMidtransSignature(payload map[string]interface{}, serverKey string) bool {
	if serverKey == "" {
		return false
	}

	orderID, _ := payload["order_id"].(string)
	statusCode, _ := payload["status_code"].(string)
	grossAmount, _ := payload["gross_amount"].(string)
	signatureKey, _ := payload["signature_key"].(string)

	if orderID == "" || statusCode == "" || grossAmount == "" || signatureKey == "" {
		return false
	}

	raw := orderID + statusCode + grossAmount + serverKey
	hash := sha512.Sum512([]byte(raw))
	expected := strings.ToLower(fmt.Sprintf("%x", hash))

	return strings.EqualFold(signatureKey, expected)
}
