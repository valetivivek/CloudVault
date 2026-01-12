package main

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"

	appconfig "github.com/cloudvault/backend/internal/config"
	"github.com/cloudvault/backend/internal/storage"
	"github.com/cloudvault/backend/internal/types"
)

var store *storage.Store
var cfg *appconfig.Config

func init() {
	cfg = appconfig.Load()

	awsCfg, err := config.LoadDefaultConfig(context.Background())
	if err != nil {
		panic(err)
	}

	store = storage.NewStore(
		dynamodb.NewFromConfig(awsCfg),
		s3.NewFromConfig(awsCfg),
		cfg.DocumentsTable,
		cfg.AuditLogTable,
		cfg.DocumentsBucket,
	)
}

func handler(ctx context.Context, req events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	userId := req.Headers["x-user-id"]
	if userId == "" {
		userId = "anonymous"
	}

	var body types.CreateDocumentRequest
	if err := json.Unmarshal([]byte(req.Body), &body); err != nil {
		return errorResponse(http.StatusBadRequest, "invalid request body"), nil
	}

	if body.Filename == "" {
		return errorResponse(http.StatusBadRequest, "filename is required"), nil
	}

	if body.ContentType == "" {
		body.ContentType = "application/octet-stream"
	}

	documentId := uuid.New().String()
	doc := types.NewDocument(userId, documentId, body.Filename, body.ContentType)

	if err := store.PutDocument(ctx, doc); err != nil {
		return errorResponse(http.StatusInternalServerError, "failed to create document"), nil
	}

	uploadURL, err := store.GenerateUploadURL(ctx, doc.S3Key, doc.ContentType, cfg.UploadURLExpiry)
	if err != nil {
		return errorResponse(http.StatusInternalServerError, "failed to generate upload url"), nil
	}

	auditEvent := types.NewAuditEvent(documentId, types.ActionCreate, userId, req.RequestContext.RequestID).
		AddDetail("filename", body.Filename).
		AddDetail("contentType", body.ContentType)

	_ = store.PutAuditEvent(ctx, auditEvent)

	resp := types.PresignedURLResponse{
		DocumentId:  documentId,
		UploadURL:   uploadURL,
		ExpiresIn:   int(cfg.UploadURLExpiry.Seconds()),
		ContentType: body.ContentType,
	}

	return jsonResponse(http.StatusCreated, resp), nil
}

func jsonResponse(status int, body interface{}) events.APIGatewayV2HTTPResponse {
	data, _ := json.Marshal(body)
	return events.APIGatewayV2HTTPResponse{
		StatusCode: status,
		Headers:    map[string]string{"Content-Type": "application/json"},
		Body:       string(data),
	}
}

func errorResponse(status int, message string) events.APIGatewayV2HTTPResponse {
	return jsonResponse(status, map[string]string{"error": message})
}

func main() {
	lambda.Start(handler)
}
