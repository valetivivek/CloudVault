# CloudVault

Secure document ingestion, processing, and audit trail system built on AWS serverless.

## Architecture

```
┌─────────────┐     ┌──────────────┐     ┌─────────────┐
│   Client    │────▶│ API Gateway  │────▶│   Lambda    │
└─────────────┘     └──────────────┘     └─────────────┘
                                               │
                    ┌──────────────────────────┼──────────────────────────┐
                    │                          │                          │
                    ▼                          ▼                          ▼
             ┌─────────────┐           ┌─────────────┐           ┌─────────────┐
             │     S3      │           │  DynamoDB   │           │  DynamoDB   │
             │  Documents  │           │  Documents  │           │  AuditLog   │
             └─────────────┘           └─────────────┘           └─────────────┘
                    │
                    ▼
             ┌─────────────┐     ┌─────────────┐     ┌─────────────┐
             │ S3 Event    │────▶│    SQS      │────▶│  Processor  │
             │ Notification│     │   Queue     │     │   Lambda    │
             └─────────────┘     └─────────────┘     └─────────────┘
                                       │
                                       ▼
                                ┌─────────────┐
                                │     DLQ     │
                                └─────────────┘
```

## API Endpoints

| Method | Path | Description |
|--------|------|-------------|
| POST | /documents | Create document, get presigned upload URL |
| GET | /documents | List user's documents |
| GET | /documents/{id} | Get document details |
| POST | /documents/{id}/download | Get presigned download URL |

## Document Lifecycle

```
CREATED → UPLOADED → PROCESSING → READY
                         ↓
                      FAILED
```

## Quick Start

### Prerequisites

- AWS CLI configured with credentials
- Go 1.21+
- Node.js 18+
- AWS CDK CLI (`npm install -g aws-cdk`)

### Deploy

```bash
./scripts/deploy.sh
```

### Destroy

```bash
./scripts/destroy.sh
```

## Usage Example

```bash
API_URL="<your-api-endpoint>"

# Create document and get upload URL
curl -X POST "$API_URL/documents" \
  -H "Content-Type: application/json" \
  -H "X-User-Id: user123" \
  -d '{"filename": "report.pdf", "contentType": "application/pdf"}'

# Upload file using presigned URL
curl -X PUT "<presigned-url>" \
  -H "Content-Type: application/pdf" \
  --data-binary @report.pdf

# Check status (wait for READY)
curl "$API_URL/documents/<document-id>" \
  -H "X-User-Id: user123"

# Get download URL
curl -X POST "$API_URL/documents/<document-id>/download" \
  -H "X-User-Id: user123"
```

## Project Structure

```
CloudVault/
├── backend/
│   ├── cmd/
│   │   ├── upload/      # POST /documents
│   │   ├── api/         # GET endpoints + download
│   │   └── processor/   # SQS-triggered processor
│   └── internal/
│       ├── types/       # Domain types
│       ├── storage/     # DynamoDB + S3 operations
│       ├── config/      # Environment config
│       └── logger/      # Structured logging
├── infra/
│   └── lib/
│       └── cloudvault-stack.ts
└── scripts/
    ├── deploy.sh
    └── destroy.sh
```

## DynamoDB Design

### Documents Table

| Key | Pattern | Purpose |
|-----|---------|---------|
| PK | USER#userId | Partition by user |
| SK | DOC#documentId | Document within user |
| GSI1PK | DOC#documentId | Direct document lookup |

### AuditLog Table

| Key | Pattern | Purpose |
|-----|---------|---------|
| PK | DOC#documentId | Partition by document |
| SK | timestamp#eventId | Chronological ordering |

## Observability

- Structured JSON logs for CloudWatch Logs Insights
- CloudWatch alarms for processor errors and DLQ depth
- All Lambdas have 2-week log retention

### Sample Log Query

```
fields @timestamp, @message, documentId, action
| filter level = "ERROR"
| sort @timestamp desc
| limit 100
```

## Cost Optimization

- Pay-per-request DynamoDB billing
- S3 lifecycle rules (90-day expiration)
- ARM64 Lambda architecture
- Minimal memory allocation (256MB)

## Security

- S3: Versioning, SSE-S3, block public access, enforce SSL
- DynamoDB: Point-in-time recovery, TTL cleanup
- Lambda: Least-privilege IAM per function
- API Gateway: CORS configured

## License

MIT
