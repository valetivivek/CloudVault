package types

import (
	"time"
)

type DocumentState string

const (
	StateCreated    DocumentState = "CREATED"
	StateUploaded   DocumentState = "UPLOADED"
	StateProcessing DocumentState = "PROCESSING"
	StateReady      DocumentState = "READY"
	StateFailed     DocumentState = "FAILED"
)

var ValidTransitions = map[DocumentState][]DocumentState{
	StateCreated:    {StateUploaded},
	StateUploaded:   {StateProcessing},
	StateProcessing: {StateReady, StateFailed},
	StateReady:      {},
	StateFailed:     {},
}

func IsValidTransition(from, to DocumentState) bool {
	allowed, exists := ValidTransitions[from]
	if !exists {
		return false
	}
	for _, s := range allowed {
		if s == to {
			return true
		}
	}
	return false
}

type Document struct {
	UserId       string        `dynamodbav:"UserId" json:"userId"`
	DocumentId   string        `dynamodbav:"DocumentId" json:"documentId"`
	Filename     string        `dynamodbav:"Filename" json:"filename"`
	ContentType  string        `dynamodbav:"ContentType" json:"contentType"`
	SizeBytes    int64         `dynamodbav:"SizeBytes,omitempty" json:"sizeBytes,omitempty"`
	State        DocumentState `dynamodbav:"State" json:"state"`
	Checksum     string        `dynamodbav:"Checksum,omitempty" json:"checksum,omitempty"`
	S3Key        string        `dynamodbav:"S3Key" json:"s3Key"`
	ErrorMessage string        `dynamodbav:"ErrorMessage,omitempty" json:"errorMessage,omitempty"`
	CreatedAt    time.Time     `dynamodbav:"CreatedAt" json:"createdAt"`
	UpdatedAt    time.Time     `dynamodbav:"UpdatedAt" json:"updatedAt"`
	TTL          int64         `dynamodbav:"TTL" json:"ttl"`

	PK     string `dynamodbav:"PK" json:"-"`
	SK     string `dynamodbav:"SK" json:"-"`
	GSI1PK string `dynamodbav:"GSI1PK" json:"-"`
}

func NewDocument(userId, documentId, filename, contentType string) *Document {
	now := time.Now().UTC()
	ttl := now.Add(90 * 24 * time.Hour).Unix()

	return &Document{
		UserId:      userId,
		DocumentId:  documentId,
		Filename:    filename,
		ContentType: contentType,
		State:       StateCreated,
		S3Key:       "documents/" + userId + "/" + documentId + "/" + filename,
		CreatedAt:   now,
		UpdatedAt:   now,
		TTL:         ttl,
		PK:          "USER#" + userId,
		SK:          "DOC#" + documentId,
		GSI1PK:      "DOC#" + documentId,
	}
}

func (d *Document) SetKeys() {
	d.PK = "USER#" + d.UserId
	d.SK = "DOC#" + d.DocumentId
	d.GSI1PK = "DOC#" + d.DocumentId
}

type CreateDocumentRequest struct {
	Filename    string `json:"filename"`
	ContentType string `json:"contentType"`
}

type PresignedURLResponse struct {
	DocumentId  string `json:"documentId"`
	UploadURL   string `json:"uploadUrl"`
	ExpiresIn   int    `json:"expiresIn"`
	ContentType string `json:"contentType"`
}

type DocumentResponse struct {
	Document
	DownloadURL string `json:"downloadUrl,omitempty"`
}

type DocumentListResponse struct {
	Documents []Document `json:"documents"`
	Count     int        `json:"count"`
}
