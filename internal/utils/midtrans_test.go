package utils

import (
	"crypto/sha512"
	"fmt"
	"testing"
)

func TestVerifyMidtransSignature_Valid(t *testing.T) {
	orderID := "INV-20261124-001"
	statusCode := "200"
	grossAmount := "150000.00"
	serverKey := "SB-Mid-server-TESTKEY123"

	raw := orderID + statusCode + grossAmount + serverKey
	hash := sha512.Sum512([]byte(raw))
	signature := fmt.Sprintf("%x", hash)

	payload := map[string]interface{}{
		"order_id":      orderID,
		"status_code":   statusCode,
		"gross_amount":  grossAmount,
		"signature_key": signature,
	}

	if !VerifyMidtransSignature(payload, serverKey) {
		t.Error("Expected signature to be valid, got false")
	}
}

func TestVerifyMidtransSignature_InvalidKey(t *testing.T) {
	payload := map[string]interface{}{
		"order_id":      "INV-001",
		"status_code":   "200",
		"gross_amount":  "10000.00",
		"signature_key": "invalidsignature12345",
	}

	if VerifyMidtransSignature(payload, "my-server-key") {
		t.Error("Expected signature to be invalid, got true")
	}
}

func TestVerifyMidtransSignature_EmptyServerKey(t *testing.T) {
	payload := map[string]interface{}{
		"order_id":      "INV-001",
		"status_code":   "200",
		"gross_amount":  "10000.00",
		"signature_key": "sig",
	}

	if VerifyMidtransSignature(payload, "") {
		t.Error("Expected false for empty serverKey")
	}
}

func TestVerifyMidtransSignature_MissingField(t *testing.T) {
	payload := map[string]interface{}{
		"order_id": "INV-001",
	}

	if VerifyMidtransSignature(payload, "key") {
		t.Error("Expected false for missing required fields")
	}
}
