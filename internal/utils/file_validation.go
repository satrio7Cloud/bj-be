package utils

import (
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strings"
)

// MaxUploadSizeBytes adalah batas ukuran upload dokumen (5MB).
const MaxUploadSizeBytes int64 = 5 * 1024 * 1024

var (
	ErrFileEmpty          = errors.New("file kosong")
	ErrFileTooLarge       = errors.New("ukuran file maksimal 5MB")
	ErrFileTypeNotAllowed = errors.New("format file tidak didukung")
)

// UploadRule mendefinisikan ekstensi dan MIME type yang diizinkan.
type UploadRule struct {
	AllowedExtensions []string
	AllowedMIMETypes  []string
	Label             string
}

var (
	// ImageUploadRule untuk foto KTP/STNK: JPG atau PNG.
	ImageUploadRule = UploadRule{
		AllowedExtensions: []string{".jpg", ".jpeg", ".png"},
		AllowedMIMETypes:  []string{"image/jpeg", "image/png"},
		Label:             "JPG, JPEG, atau PNG",
	}
	// DocumentUploadRule untuk dokumen/bukti: JPG, PNG, atau PDF.
	DocumentUploadRule = UploadRule{
		AllowedExtensions: []string{".jpg", ".jpeg", ".png", ".pdf"},
		AllowedMIMETypes:  []string{"image/jpeg", "image/png", "application/pdf"},
		Label:             "JPG, JPEG, PNG, atau PDF",
	}
)

// ValidateUploadFile memvalidasi ukuran, ekstensi, dan isi file (magic bytes /
// MIME hasil deteksi) sehingga file berbahaya yang hanya mengganti ekstensi
// tetap ditolak.
func ValidateUploadFile(file *multipart.FileHeader, rule UploadRule, maxSize int64) (string, error) {
	if file == nil {
		return "", errors.New("file wajib diunggah")
	}
	if file.Size <= 0 {
		return "", ErrFileEmpty
	}
	if maxSize > 0 && file.Size > maxSize {
		return "", ErrFileTooLarge
	}

	ext := strings.ToLower(filepath.Ext(file.Filename))
	if !containsString(rule.AllowedExtensions, ext) {
		return "", fmt.Errorf("%w. Hanya menerima %s", ErrFileTypeNotAllowed, rule.Label)
	}

	src, err := file.Open()
	if err != nil {
		return "", errors.New("gagal membaca file")
	}
	defer src.Close()

	header := make([]byte, 512)
	n, err := io.ReadFull(src, header)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return "", errors.New("gagal membaca file")
	}

	detected := http.DetectContentType(header[:n])
	if semicolon := strings.IndexByte(detected, ';'); semicolon >= 0 {
		detected = strings.TrimSpace(detected[:semicolon])
	}

	if !containsString(rule.AllowedMIMETypes, detected) {
		return "", fmt.Errorf("%w. Isi file tidak sesuai dengan ekstensi", ErrFileTypeNotAllowed)
	}

	// Pastikan ekstensi selaras dengan tipe isi file.
	switch ext {
	case ".jpg", ".jpeg":
		if detected != "image/jpeg" {
			return "", fmt.Errorf("%w. Isi file tidak sesuai dengan ekstensi", ErrFileTypeNotAllowed)
		}
	case ".png":
		if detected != "image/png" {
			return "", fmt.Errorf("%w. Isi file tidak sesuai dengan ekstensi", ErrFileTypeNotAllowed)
		}
	case ".pdf":
		if detected != "application/pdf" {
			return "", fmt.Errorf("%w. Isi file tidak sesuai dengan ekstensi", ErrFileTypeNotAllowed)
		}
	}

	return detected, nil
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
