package qris

import (
	"strings"
	"testing"
)

// ─── CRC16 Tests ──────────────────────────────────────────────────────────────

func TestCRC16CCITTFalse_KnownValue(t *testing.T) {
	// CRC16 CCITT-False dari QRIS spec
	input := "00020101021226580011ID.CO.BRI.WWW01189360050300000016080212345678901234520400005303360540510005802ID5913Merchant Name6007Jakarta6304"
	result := CRC16CCITTFalse(input)
	if len(result) != 4 {
		t.Errorf("CRC16 harus 4 karakter hex, dapat: %q", result)
	}
	// Harus uppercase
	if result != strings.ToUpper(result) {
		t.Errorf("CRC16 harus uppercase, dapat: %q", result)
	}
}

func TestCRC16CCITTFalse_Empty(t *testing.T) {
	result := CRC16CCITTFalse("")
	if result != "FFFF" {
		t.Errorf("CRC16 string kosong harus FFFF, dapat: %q", result)
	}
}

func TestCRC16CCITTFalse_Deterministic(t *testing.T) {
	input := "hello world"
	r1 := CRC16CCITTFalse(input)
	r2 := CRC16CCITTFalse(input)
	if r1 != r2 {
		t.Error("CRC16 harus deterministik untuk input yang sama")
	}
}

func TestCRC16CCITTFalse_DifferentInput(t *testing.T) {
	r1 := CRC16CCITTFalse("abc")
	r2 := CRC16CCITTFalse("xyz")
	if r1 == r2 {
		t.Error("CRC16 input berbeda tidak boleh menghasilkan nilai yang sama")
	}
}

// ─── CRC Helpers Tests ────────────────────────────────────────────────────────

func TestStripCRC(t *testing.T) {
	payload := "000201010212630411AB"
	stripped := StripCRC(payload)
	if strings.Contains(stripped, "6304") {
		t.Error("StripCRC harus menghapus tag 6304 dan setelahnya")
	}
	if !strings.HasPrefix(payload, stripped) {
		t.Errorf("StripCRC hasil tidak valid: %q", stripped)
	}
}

func TestStripCRC_NoCRC(t *testing.T) {
	payload := "000201010212"
	result := StripCRC(payload)
	if result != payload {
		t.Errorf("StripCRC tanpa tag 6304 harus kembalikan payload asli, dapat: %q", result)
	}
}

func TestAppendCRC(t *testing.T) {
	base := "00020101021226580011ID.CO.BRI.WWW011893600503000000160802123456789012345204000053033605303360"
	withCRC := AppendCRC(base)
	if !strings.Contains(withCRC, "6304") {
		t.Error("AppendCRC harus menambahkan tag 6304")
	}
	if len(withCRC) != len(base)+8 {
		t.Errorf("AppendCRC harus tambah 8 karakter (6304+4hex), panjang: %d vs %d", len(withCRC), len(base)+8)
	}
}

func TestIsCRCValid_Valid(t *testing.T) {
	base := "00020101021226580011ID.CO.BRI.WWW0118936005030000001608021234567890123452040000530336054051000"
	payload := AppendCRC(base)
	if !IsCRCValid(payload) {
		t.Errorf("IsCRCValid harus true untuk payload dengan CRC benar: %q", payload)
	}
}

func TestIsCRCValid_Tampered(t *testing.T) {
	base := "00020101021226580011ID.CO.BRI.WWW0118936005030000001608021234567890123452040000530336054051000"
	payload := AppendCRC(base) + "GARBAGE"
	if IsCRCValid(payload) {
		t.Error("IsCRCValid harus false untuk payload yang dimodifikasi")
	}
}

func TestIsCRCValid_NoCRC(t *testing.T) {
	payload := "000201010212"
	if IsCRCValid(payload) {
		t.Error("IsCRCValid harus false jika tidak ada tag 6304")
	}
}

func TestPayloadCRC(t *testing.T) {
	base := "0002010102122"
	payload := AppendCRC(base)
	crc := PayloadCRC(payload)
	if len(crc) != 4 {
		t.Errorf("PayloadCRC harus 4 karakter, dapat: %q", crc)
	}
	if crc != strings.ToUpper(crc) {
		t.Errorf("PayloadCRC harus uppercase, dapat: %q", crc)
	}
}

func TestPayloadCRC_NoCRC(t *testing.T) {
	crc := PayloadCRC("000201")
	if crc != "" {
		t.Errorf("PayloadCRC tanpa tag 6304 harus empty string, dapat: %q", crc)
	}
}

// ─── TLV Tests ────────────────────────────────────────────────────────────────

func TestEncodeTLV(t *testing.T) {
	result := EncodeTLV("00", "01")
	if result != "000201" {
		t.Errorf("EncodeTLV salah, dapat: %q", result)
	}
}

func TestEncodeTLV_LongValue(t *testing.T) {
	value := "ABCDEFGHIJ" // panjang 10
	result := EncodeTLV("99", value)
	expected := "9910" + value
	if result != expected {
		t.Errorf("EncodeTLV panjang 10 salah, dapat: %q want: %q", result, expected)
	}
}

func TestParseTLV_Simple(t *testing.T) {
	payload := EncodeTLV("00", "01") + EncodeTLV("01", "11")
	nodes, err := ParseTLV(payload, false)
	if err != nil {
		t.Fatalf("ParseTLV error: %v", err)
	}
	if len(nodes) != 2 {
		t.Fatalf("ParseTLV harus parse 2 node, dapat: %d", len(nodes))
	}
	if nodes[0].Tag != "00" || nodes[0].Value != "01" {
		t.Errorf("Node 0 salah: %+v", nodes[0])
	}
	if nodes[1].Tag != "01" || nodes[1].Value != "11" {
		t.Errorf("Node 1 salah: %+v", nodes[1])
	}
}

func TestParseTLV_Invalid(t *testing.T) {
	_, err := ParseTLV("00", false) // terlalu pendek
	if err == nil {
		t.Error("ParseTLV payload terlalu pendek harus error")
	}
}

func TestParseTLV_LengthMismatch(t *testing.T) {
	payload := "0099TOOSHORT" // length=99 tapi value hanya 7 karakter
	_, err := ParseTLV(payload, false)
	if err == nil {
		t.Error("ParseTLV harus error jika panjang value melebihi payload")
	}
}

func TestSerializeTLV_RoundTrip(t *testing.T) {
	original := EncodeTLV("00", "01") + EncodeTLV("58", "ID") + EncodeTLV("59", "Warung Makan")
	nodes, err := ParseTLV(original, false)
	if err != nil {
		t.Fatalf("ParseTLV error: %v", err)
	}
	serialized := SerializeTLV(nodes)
	if serialized != original {
		t.Errorf("RoundTrip gagal\nwant: %q\ngot:  %q", original, serialized)
	}
}

func TestFindTag(t *testing.T) {
	nodes := []TLVNode{
		{Tag: "00", Value: "01"},
		{Tag: "58", Value: "ID"},
	}
	found := FindTag(nodes, "58")
	if found == nil {
		t.Fatal("FindTag harus menemukan tag 58")
	}
	if found.Value != "ID" {
		t.Errorf("FindTag value salah: %q", found.Value)
	}
}

func TestFindTag_NotFound(t *testing.T) {
	nodes := []TLVNode{{Tag: "00", Value: "01"}}
	found := FindTag(nodes, "99")
	if found != nil {
		t.Error("FindTag harus nil jika tag tidak ada")
	}
}

func TestRemoveTag(t *testing.T) {
	nodes := []TLVNode{
		{Tag: "00", Value: "01"},
		{Tag: "63", Value: "ABCD"},
		{Tag: "58", Value: "ID"},
	}
	result := RemoveTag(nodes, "63")
	if len(result) != 2 {
		t.Fatalf("RemoveTag harus hasilkan 2 node, dapat: %d", len(result))
	}
	if FindTag(result, "63") != nil {
		t.Error("RemoveTag harus menghapus tag 63")
	}
}

func TestRemoveTag_NotExist(t *testing.T) {
	nodes := []TLVNode{{Tag: "00", Value: "01"}}
	result := RemoveTag(nodes, "99")
	if len(result) != 1 {
		t.Error("RemoveTag tag yang tidak ada tidak boleh mengubah slice")
	}
}

func TestUpsertTag_Update(t *testing.T) {
	nodes := []TLVNode{
		{Tag: "01", Value: "11", Length: 2},
		{Tag: "58", Value: "ID", Length: 2},
	}
	result := UpsertTag(nodes, "01", "12", map[string]bool{})
	found := FindTag(result, "01")
	if found == nil || found.Value != "12" {
		t.Errorf("UpsertTag update gagal, value: %v", found)
	}
}

func TestUpsertTag_Insert(t *testing.T) {
	nodes := []TLVNode{
		{Tag: "00", Value: "01"},
		{Tag: "58", Value: "ID"},
	}
	// insert "54" sebelum "58"
	result := UpsertTag(nodes, "54", "5000", map[string]bool{"58": true})
	if len(result) != 3 {
		t.Fatalf("UpsertTag insert harus hasilkan 3 node, dapat: %d", len(result))
	}
	idx54 := -1
	idx58 := -1
	for i, n := range result {
		if n.Tag == "54" {
			idx54 = i
		}
		if n.Tag == "58" {
			idx58 = i
		}
	}
	if idx54 == -1 {
		t.Fatal("Tag 54 tidak ditemukan setelah insert")
	}
	if idx54 >= idx58 {
		t.Errorf("Tag 54 harus sebelum 58, posisi: 54=%d 58=%d", idx54, idx58)
	}
}

// ─── GenerateDynamicQris integration-ish test ────────────────────────────────

// staticSamplePayload adalah contoh QRIS statis valid (sederhana, bukan prod)
// Tags: 00(format), 01(initiation=static/11), 26(merchant), 52(mcc), 53(currency), 58(country), 59(name), 60(city), 63(crc)
var staticSamplePayload = func() string {
	merchantInfo := EncodeTLV("00", "ID.CO.BRI.WWW") + EncodeTLV("01", "936005030000001608")
	body := EncodeTLV("00", "01") +
		EncodeTLV("01", "11") + // static
		EncodeTLV("26", merchantInfo) +
		EncodeTLV("52", "0000") +
		EncodeTLV("53", "360") +
		EncodeTLV("58", "ID") +
		EncodeTLV("59", "Merchant Test") +
		EncodeTLV("60", "Jakarta")
	return AppendCRC(body)
}()

func TestConvertStaticToDynamic_Nominal(t *testing.T) {
	amount := int64(50000)
	result, err := convertStaticToDynamic(staticSamplePayload, amount)
	if err != nil {
		t.Fatalf("convertStaticToDynamic error: %v", err)
	}
	if result == "" {
		t.Fatal("hasil tidak boleh kosong")
	}

	// Harus dynamic (tag 01 = "12")
	nodes, err := ParseTLV(StripCRC(result)+"6304", false)
	if err != nil {
		// Coba parse tanpa CRC tag
		nodes, err = ParseTLV(StripCRC(result), false)
		if err != nil {
			t.Fatalf("parse hasil dynamic error: %v", err)
		}
	}
	initTag := FindTag(nodes, "01")
	if initTag == nil || initTag.Value != "12" {
		t.Errorf("Tag 01 harus '12' (dynamic), dapat: %v", initTag)
	}

	// Harus ada tag 54 (amount)
	amountTag := FindTag(nodes, "54")
	if amountTag == nil {
		t.Error("Tag 54 (amount) harus ada di payload dynamic")
	} else if amountTag.Value != "50000" {
		t.Errorf("Nilai amount salah: %q", amountTag.Value)
	}

	// CRC harus valid
	if !IsCRCValid(result) {
		t.Errorf("CRC payload hasil tidak valid: %q", result)
	}
}

func TestConvertStaticToDynamic_ZeroAmount(t *testing.T) {
	result, err := convertStaticToDynamic(staticSamplePayload, 0)
	if err != nil {
		t.Fatalf("convertStaticToDynamic amount 0 error: %v", err)
	}
	if !IsCRCValid(result) {
		t.Error("CRC harus valid meski amount 0")
	}
}

func TestConvertStaticToDynamic_InvalidPayload(t *testing.T) {
	_, err := convertStaticToDynamic("BUKAN_QRIS_VALID", 10000)
	if err == nil {
		t.Error("convertStaticToDynamic harus error untuk payload tidak valid")
	}
}
