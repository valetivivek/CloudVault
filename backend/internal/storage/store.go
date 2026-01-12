package storage

import (
	"context"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/cloudvault/backend/internal/types"
)

type Store struct {
	db             *dynamodb.Client
	s3             *s3.Client
	s3Presign      *s3.PresignClient
	documentsTable string
	auditLogTable  string
	bucketName     string
}

func NewStore(db *dynamodb.Client, s3Client *s3.Client, documentsTable, auditLogTable, bucket string) *Store {
	return &Store{
		db:             db,
		s3:             s3Client,
		s3Presign:      s3.NewPresignClient(s3Client),
		documentsTable: documentsTable,
		auditLogTable:  auditLogTable,
		bucketName:     bucket,
	}
}

func (s *Store) PutDocument(ctx context.Context, doc *types.Document) error {
	doc.SetKeys()
	item, err := attributevalue.MarshalMap(doc)
	if err != nil {
		return err
	}

	_, err = s.db.PutItem(ctx, &dynamodb.PutItemInput{
		TableName: aws.String(s.documentsTable),
		Item:      item,
	})
	return err
}

func (s *Store) PutAuditEvent(ctx context.Context, event *types.AuditEvent) error {
	item, err := attributevalue.MarshalMap(event)
	if err != nil {
		return err
	}

	_, err = s.db.PutItem(ctx, &dynamodb.PutItemInput{
		TableName: aws.String(s.auditLogTable),
		Item:      item,
	})
	return err
}

func (s *Store) GenerateUploadURL(ctx context.Context, key, contentType string, expiry time.Duration) (string, error) {
	req, err := s.s3Presign.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(s.bucketName),
		Key:         aws.String(key),
		ContentType: aws.String(contentType),
	}, s3.WithPresignExpires(expiry))
	if err != nil {
		return "", err
	}
	return req.URL, nil
}

func (s *Store) GenerateDownloadURL(ctx context.Context, key string, expiry time.Duration) (string, error) {
	req, err := s.s3Presign.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucketName),
		Key:    aws.String(key),
	}, s3.WithPresignExpires(expiry))
	if err != nil {
		return "", err
	}
	return req.URL, nil
}
