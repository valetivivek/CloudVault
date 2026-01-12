package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	appconfig "github.com/cloudvault/backend/internal/config"
	"github.com/cloudvault/backend/internal/storage"
	"github.com/cloudvault/backend/internal/types"
)

var store *storage.Store
var s3Client *s3.Client
var cfg *appconfig.Config

func init() {
	cfg = appconfig.Load()

	awsCfg, err := config.LoadDefaultConfig(context.Background())
	if err != nil {
		panic(err)
	}

	s3Client = s3.NewFromConfig(awsCfg)
	store = storage.NewStore(
		dynamodb.NewFromConfig(awsCfg),
		s3Client,
		cfg.DocumentsTable,
		cfg.AuditLogTable,
		cfg.DocumentsBucket,
	)
}

func handler(ctx context.Context, sqsEvent events.SQSEvent) error {
	for _, record := range sqsEvent.Records {
		if err := processRecord(ctx, record); err != nil {
			return err
		}
	}
	return nil
}

func processRecord(ctx context.Context, record events.SQSMessage) error {
	var s3Event events.S3Event
	if err := json.Unmarshal([]byte(record.Body), &s3Event); err != nil {
		return err
	}

	for _, s3Record := range s3Event.Records {
		s3Key := s3Record.S3.Object.Key
		if err := processDocument(ctx, s3Key); err != nil {
			return err
		}
	}
	return nil
}

func processDocument(ctx context.Context, s3Key string) error {
	docId := extractDocumentId(s3Key)
	if docId == "" {
		return nil
	}

	doc, err := store.GetDocumentByGSI(ctx, docId)
	if err != nil || doc == nil {
		return err
	}

	if doc.State != types.StateCreated {
		return nil
	}

	doc.State = types.StateUploaded
	doc.UpdatedAt = time.Now().UTC()
	if err := store.UpdateDocumentState(ctx, doc, types.StateProcessing, ""); err != nil {
		return err
	}

	auditEvent := types.NewAuditEvent(docId, types.ActionUpload, "system", "")
	_ = store.PutAuditEvent(ctx, auditEvent)

	checksum, size, err := computeChecksum(ctx, s3Key)
	if err != nil {
		doc.State = types.StateProcessing
		_ = store.UpdateDocumentState(ctx, doc, types.StateFailed, err.Error())
		_ = store.PutAuditEvent(ctx, types.NewAuditEvent(docId, types.ActionFailed, "system", "").AddDetail("error", err.Error()))
		return err
	}

	doc.Checksum = checksum
	doc.SizeBytes = size
	doc.State = types.StateProcessing
	doc.UpdatedAt = time.Now().UTC()
	if err := store.UpdateDocumentState(ctx, doc, types.StateReady, ""); err != nil {
		return err
	}

	auditEvent = types.NewAuditEvent(docId, types.ActionProcess, "system", "").
		AddDetail("checksum", checksum).
		AddDetail("sizeBytes", string(rune(size)))
	_ = store.PutAuditEvent(ctx, auditEvent)

	return nil
}

func computeChecksum(ctx context.Context, key string) (string, int64, error) {
	out, err := s3Client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(cfg.DocumentsBucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return "", 0, err
	}
	defer out.Body.Close()

	h := sha256.New()
	size, err := io.Copy(h, out.Body)
	if err != nil {
		return "", 0, err
	}

	return hex.EncodeToString(h.Sum(nil)), size, nil
}

func extractDocumentId(s3Key string) string {
	parts := splitPath(s3Key)
	if len(parts) >= 3 && parts[0] == "documents" {
		return parts[2]
	}
	return ""
}

func splitPath(path string) []string {
	var parts []string
	start := 0
	for i := 0; i < len(path); i++ {
		if path[i] == '/' {
			if i > start {
				parts = append(parts, path[start:i])
			}
			start = i + 1
		}
	}
	if start < len(path) {
		parts = append(parts, path[start:])
	}
	return parts
}

func main() {
	lambda.Start(handler)
}
