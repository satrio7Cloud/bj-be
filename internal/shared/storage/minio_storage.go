package storage

import (
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"bj/internal/config"
	"bj/internal/constants"

	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"
)

type minioStorage struct {
	client     *minio.Client
	bucketName string
}

func NewMinioStorage(client *minio.Client, cfg *config.Config) StorageService {
	return &minioStorage{
		client:     client,
		bucketName: cfg.MinIO.BucketName,
	}
}

func (s *minioStorage) UploadFile(ctx context.Context, file *multipart.FileHeader, folderName string) (string, error) {
	src, err := file.Open()
	if err != nil {
		return "", fmt.Errorf(constants.MsgFileOpenFailed, err)
	}
	defer src.Close()

	// Generate nama file unik dengan mempertahankan nama aslinya
	// Format: folder/uuid-namaasli.ext
	originalName := filepath.Base(file.Filename)
	originalName = strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r < 32 || r == 127 {
			return -1
		}
		return r
	}, originalName)
	if originalName == "" || originalName == "." {
		originalName = "file"
	}
	objectName := fmt.Sprintf("%s/%s-%s", folderName, uuid.New().String(), originalName)

	// Deteksi Content-Type dari isi file (bukan hanya header klien yang bisa
	// dipalsukan), lalu kembalikan posisi baca ke awal.
	contentType := "application/octet-stream"
	sniff := make([]byte, 512)
	if n, errRead := io.ReadFull(src, sniff); errRead == nil || errRead == io.ErrUnexpectedEOF {
		detected := http.DetectContentType(sniff[:n])
		if semicolon := strings.IndexByte(detected, ';'); semicolon >= 0 {
			detected = strings.TrimSpace(detected[:semicolon])
		}
		if detected != "" {
			contentType = detected
		}
	}
	if _, errSeek := src.Seek(0, io.SeekStart); errSeek != nil {
		return "", fmt.Errorf("gagal membaca ulang file: %w", errSeek)
	}

	_, err = s.client.PutObject(ctx, s.bucketName, objectName, src, file.Size, minio.PutObjectOptions{
		ContentType: contentType,
	})
	if err != nil {
		return "", fmt.Errorf(constants.MsgMinioUploadFailed, err)
	}

	return objectName, nil
}

func (s *minioStorage) GetPresignedURL(ctx context.Context, objectName string, expires time.Duration) (string, error) {
	reqParams := make(url.Values)
	presignedURL, err := s.client.PresignedGetObject(ctx, s.bucketName, objectName, expires, reqParams)
	if err != nil {
		return "", fmt.Errorf(constants.MsgMinioURLFailed, err)
	}
	return presignedURL.String(), nil
}

func (s *minioStorage) DeleteFile(ctx context.Context, objectName string) error {
	err := s.client.RemoveObject(ctx, s.bucketName, objectName, minio.RemoveObjectOptions{})
	if err != nil {
		return fmt.Errorf(constants.MsgMinioDeleteFailed, err)
	}
	return nil
}
