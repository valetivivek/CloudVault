package types

import (
	"time"

	"github.com/google/uuid"
)

type AuditAction string

const (
	ActionCreate   AuditAction = "DOCUMENT_CREATED"
	ActionUpload   AuditAction = "DOCUMENT_UPLOADED"
	ActionProcess  AuditAction = "DOCUMENT_PROCESSED"
	ActionFailed   AuditAction = "DOCUMENT_FAILED"
	ActionDownload AuditAction = "DOCUMENT_DOWNLOADED"
	ActionDelete   AuditAction = "DOCUMENT_DELETED"
	ActionRetry    AuditAction = "PROCESSING_RETRY"
	ActionDLQ      AuditAction = "MOVED_TO_DLQ"
)

type AuditEvent struct {
	DocumentId string            `dynamodbav:"DocumentId" json:"documentId"`
	Timestamp  time.Time         `dynamodbav:"Timestamp" json:"timestamp"`
	EventId    string            `dynamodbav:"EventId" json:"eventId"`
	Action     AuditAction       `dynamodbav:"Action" json:"action"`
	Actor      string            `dynamodbav:"Actor" json:"actor"`
	RequestId  string            `dynamodbav:"RequestId" json:"requestId"`
	Details    map[string]string `dynamodbav:"Details,omitempty" json:"details,omitempty"`
	TTL        int64             `dynamodbav:"TTL" json:"ttl"`

	PK string `dynamodbav:"PK" json:"-"`
	SK string `dynamodbav:"SK" json:"-"`
}

func NewAuditEvent(documentId string, action AuditAction, actor, requestId string) *AuditEvent {
	now := time.Now().UTC()
	eventId := uuid.New().String()
	ttl := now.Add(365 * 24 * time.Hour).Unix()

	return &AuditEvent{
		DocumentId: documentId,
		Timestamp:  now,
		EventId:    eventId,
		Action:     action,
		Actor:      actor,
		RequestId:  requestId,
		TTL:        ttl,
		PK:         "DOC#" + documentId,
		SK:         now.Format(time.RFC3339Nano) + "#" + eventId,
	}
}

func (e *AuditEvent) WithDetails(details map[string]string) *AuditEvent {
	e.Details = details
	return e
}

func (e *AuditEvent) AddDetail(key, value string) *AuditEvent {
	if e.Details == nil {
		e.Details = make(map[string]string)
	}
	e.Details[key] = value
	return e
}

type AuditTrailResponse struct {
	DocumentId string       `json:"documentId"`
	Events     []AuditEvent `json:"events"`
	Count      int          `json:"count"`
}
