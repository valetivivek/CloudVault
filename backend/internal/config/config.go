package config

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	Region             string
	DocumentsBucket    string
	DocumentsTable     string
	AuditLogTable      string
	ProcessorQueueURL  string
	DeadLetterQueueURL string
	UploadURLExpiry    time.Duration
	DownloadURLExpiry  time.Duration
	MaxFileSizeBytes   int64
}

func Load() *Config {
	return &Config{
		Region:             getEnv("AWS_REGION", "us-east-1"),
		DocumentsBucket:    getEnv("DOCUMENTS_BUCKET", ""),
		DocumentsTable:     getEnv("DOCUMENTS_TABLE", "CloudVault-Documents"),
		AuditLogTable:      getEnv("AUDIT_LOG_TABLE", "CloudVault-AuditLog"),
		ProcessorQueueURL:  getEnv("PROCESSOR_QUEUE_URL", ""),
		DeadLetterQueueURL: getEnv("DLQ_URL", ""),
		UploadURLExpiry:    getDuration("UPLOAD_URL_EXPIRY_SECONDS", 300) * time.Second,
		DownloadURLExpiry:  getDuration("DOWNLOAD_URL_EXPIRY_SECONDS", 3600) * time.Second,
		MaxFileSizeBytes:   getInt64("MAX_FILE_SIZE_BYTES", 10*1024*1024),
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getDuration(key string, fallback int) time.Duration {
	if v := os.Getenv(key); v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			return time.Duration(i)
		}
	}
	return time.Duration(fallback)
}

func getInt64(key string, fallback int64) int64 {
	if v := os.Getenv(key); v != "" {
		if i, err := strconv.ParseInt(v, 10, 64); err == nil {
			return i
		}
	}
	return fallback
}
