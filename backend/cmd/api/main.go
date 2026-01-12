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

	switch req.RouteKey {
	case "GET /documents":
		return handleList(ctx, userId)
	case "GET /documents/{id}":
		return handleGet(ctx, req.PathParameters["id"])
	case "POST /documents/{id}/download":
		return handleDownload(ctx, req.PathParameters["id"], userId, req.RequestContext.RequestID)
	default:
		return errorResponse(http.StatusNotFound, "not found"), nil
	}
}

func handleList(ctx context.Context, userId string) (events.APIGatewayV2HTTPResponse, error) {
	docs, err := store.ListDocuments(ctx, userId)
	if err != nil {
		return errorResponse(http.StatusInternalServerError, "failed to list documents"), nil
	}

	resp := types.DocumentListResponse{
		Documents: docs,
		Count:     len(docs),
	}
	return jsonResponse(http.StatusOK, resp), nil
}

func handleGet(ctx context.Context, documentId string) (events.APIGatewayV2HTTPResponse, error) {
	doc, err := store.GetDocumentByGSI(ctx, documentId)
	if err != nil {
		return errorResponse(http.StatusInternalServerError, "failed to get document"), nil
	}
	if doc == nil {
		return errorResponse(http.StatusNotFound, "document not found"), nil
	}

	return jsonResponse(http.StatusOK, doc), nil
}

func handleDownload(ctx context.Context, documentId, userId, requestId string) (events.APIGatewayV2HTTPResponse, error) {
	doc, err := store.GetDocumentByGSI(ctx, documentId)
	if err != nil {
		return errorResponse(http.StatusInternalServerError, "failed to get document"), nil
	}
	if doc == nil {
		return errorResponse(http.StatusNotFound, "document not found"), nil
	}

	if doc.State != types.StateReady {
		return errorResponse(http.StatusConflict, "document not ready for download"), nil
	}

	url, err := store.GenerateDownloadURL(ctx, doc.S3Key, cfg.DownloadURLExpiry)
	if err != nil {
		return errorResponse(http.StatusInternalServerError, "failed to generate download url"), nil
	}

	auditEvent := types.NewAuditEvent(documentId, types.ActionDownload, userId, requestId)
	_ = store.PutAuditEvent(ctx, auditEvent)

	resp := map[string]interface{}{
		"downloadUrl": url,
		"expiresIn":   int(cfg.DownloadURLExpiry.Seconds()),
		"document":    doc,
	}
	return jsonResponse(http.StatusOK, resp), nil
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
