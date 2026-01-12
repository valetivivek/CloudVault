package storage

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/expression"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	ddbtypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/cloudvault/backend/internal/types"
)

func (s *Store) GetDocumentByGSI(ctx context.Context, documentId string) (*types.Document, error) {
	keyEx := expression.Key("GSI1PK").Equal(expression.Value("DOC#" + documentId))
	expr, _ := expression.NewBuilder().WithKeyCondition(keyEx).Build()

	out, err := s.db.Query(ctx, &dynamodb.QueryInput{
		TableName:                 aws.String(s.documentsTable),
		IndexName:                 aws.String("GSI1"),
		KeyConditionExpression:    expr.KeyCondition(),
		ExpressionAttributeNames:  expr.Names(),
		ExpressionAttributeValues: expr.Values(),
		Limit:                     aws.Int32(1),
	})
	if err != nil {
		return nil, err
	}
	if len(out.Items) == 0 {
		return nil, nil
	}

	var doc types.Document
	if err := attributevalue.UnmarshalMap(out.Items[0], &doc); err != nil {
		return nil, err
	}
	return &doc, nil
}

func (s *Store) UpdateDocumentState(ctx context.Context, doc *types.Document, newState types.DocumentState, errorMsg string) error {
	update := expression.Set(expression.Name("State"), expression.Value(newState)).
		Set(expression.Name("UpdatedAt"), expression.Value(doc.UpdatedAt))

	if newState == types.StateReady {
		update = update.
			Set(expression.Name("Checksum"), expression.Value(doc.Checksum)).
			Set(expression.Name("SizeBytes"), expression.Value(doc.SizeBytes))
	}
	if errorMsg != "" {
		update = update.Set(expression.Name("ErrorMessage"), expression.Value(errorMsg))
	}

	condition := expression.Name("State").Equal(expression.Value(doc.State))
	expr, _ := expression.NewBuilder().WithUpdate(update).WithCondition(condition).Build()

	_, err := s.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(s.documentsTable),
		Key: map[string]ddbtypes.AttributeValue{
			"PK": &ddbtypes.AttributeValueMemberS{Value: doc.PK},
			"SK": &ddbtypes.AttributeValueMemberS{Value: doc.SK},
		},
		UpdateExpression:          expr.Update(),
		ConditionExpression:       expr.Condition(),
		ExpressionAttributeNames:  expr.Names(),
		ExpressionAttributeValues: expr.Values(),
	})
	return err
}

func (s *Store) ListDocuments(ctx context.Context, userId string) ([]types.Document, error) {
	keyEx := expression.Key("PK").Equal(expression.Value("USER#" + userId))
	expr, _ := expression.NewBuilder().WithKeyCondition(keyEx).Build()

	out, err := s.db.Query(ctx, &dynamodb.QueryInput{
		TableName:                 aws.String(s.documentsTable),
		KeyConditionExpression:    expr.KeyCondition(),
		ExpressionAttributeNames:  expr.Names(),
		ExpressionAttributeValues: expr.Values(),
	})
	if err != nil {
		return nil, err
	}

	var docs []types.Document
	if err := attributevalue.UnmarshalListOfMaps(out.Items, &docs); err != nil {
		return nil, err
	}
	return docs, nil
}

func (s *Store) GetS3ObjectHead(ctx context.Context, key string) (int64, string, error) {
	out, err := s.s3.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(s.bucketName),
		Key:    aws.String(key),
	})
	if err != nil {
		return 0, "", err
	}
	contentType := ""
	if out.ContentType != nil {
		contentType = *out.ContentType
	}
	return *out.ContentLength, contentType, nil
}
