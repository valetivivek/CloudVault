import * as cdk from 'aws-cdk-lib';
import * as s3 from 'aws-cdk-lib/aws-s3';
import * as s3n from 'aws-cdk-lib/aws-s3-notifications';
import * as dynamodb from 'aws-cdk-lib/aws-dynamodb';
import * as lambda from 'aws-cdk-lib/aws-lambda';
import * as lambdaEvents from 'aws-cdk-lib/aws-lambda-event-sources';
import * as sqs from 'aws-cdk-lib/aws-sqs';
import * as apigatewayv2 from 'aws-cdk-lib/aws-apigatewayv2';
import * as apigatewayv2Integrations from 'aws-cdk-lib/aws-apigatewayv2-integrations';
import * as cloudwatch from 'aws-cdk-lib/aws-cloudwatch';
import * as logs from 'aws-cdk-lib/aws-logs';
import { Construct } from 'constructs';
import * as path from 'path';
import { execSync } from 'child_process';
import * as fs from 'fs';

export class CloudVaultStack extends cdk.Stack {
    public readonly documentsBucket: s3.Bucket;
    public readonly documentsTable: dynamodb.Table;
    public readonly auditLogTable: dynamodb.Table;
    public readonly api: apigatewayv2.HttpApi;
    public readonly processorQueue: sqs.Queue;
    public readonly deadLetterQueue: sqs.Queue;

    constructor(scope: Construct, id: string, props?: cdk.StackProps) {
        super(scope, id, props);

        this.documentsBucket = new s3.Bucket(this, 'DocumentsBucket', {
            bucketName: `cloudvault-documents-${this.account}`,
            versioned: true,
            encryption: s3.BucketEncryption.S3_MANAGED,
            blockPublicAccess: s3.BlockPublicAccess.BLOCK_ALL,
            enforceSSL: true,
            removalPolicy: cdk.RemovalPolicy.DESTROY,
            autoDeleteObjects: true,
            cors: [
                {
                    allowedMethods: [s3.HttpMethods.GET, s3.HttpMethods.PUT, s3.HttpMethods.HEAD],
                    allowedOrigins: ['*'],
                    allowedHeaders: ['*'],
                    exposedHeaders: ['ETag'],
                    maxAge: 3000,
                },
            ],
            lifecycleRules: [
                { id: 'ExpireOldDocuments', expiration: cdk.Duration.days(90), enabled: true },
                { id: 'CleanupIncompleteUploads', abortIncompleteMultipartUploadAfter: cdk.Duration.days(1), enabled: true },
            ],
        });

        this.documentsTable = new dynamodb.Table(this, 'DocumentsTable', {
            tableName: 'CloudVault-Documents',
            partitionKey: { name: 'PK', type: dynamodb.AttributeType.STRING },
            sortKey: { name: 'SK', type: dynamodb.AttributeType.STRING },
            billingMode: dynamodb.BillingMode.PAY_PER_REQUEST,
            removalPolicy: cdk.RemovalPolicy.DESTROY,
            timeToLiveAttribute: 'TTL',
            pointInTimeRecoverySpecification: { pointInTimeRecoveryEnabled: true },
        });

        this.documentsTable.addGlobalSecondaryIndex({
            indexName: 'GSI1',
            partitionKey: { name: 'GSI1PK', type: dynamodb.AttributeType.STRING },
            projectionType: dynamodb.ProjectionType.ALL,
        });

        this.auditLogTable = new dynamodb.Table(this, 'AuditLogTable', {
            tableName: 'CloudVault-AuditLog',
            partitionKey: { name: 'PK', type: dynamodb.AttributeType.STRING },
            sortKey: { name: 'SK', type: dynamodb.AttributeType.STRING },
            billingMode: dynamodb.BillingMode.PAY_PER_REQUEST,
            removalPolicy: cdk.RemovalPolicy.DESTROY,
            timeToLiveAttribute: 'TTL',
            pointInTimeRecoverySpecification: { pointInTimeRecoveryEnabled: true },
        });

        this.deadLetterQueue = new sqs.Queue(this, 'ProcessorDLQ', {
            queueName: 'cloudvault-processor-dlq',
            retentionPeriod: cdk.Duration.days(14),
        });

        this.processorQueue = new sqs.Queue(this, 'ProcessorQueue', {
            queueName: 'cloudvault-processor',
            visibilityTimeout: cdk.Duration.seconds(60),
            deadLetterQueue: {
                queue: this.deadLetterQueue,
                maxReceiveCount: 3,
            },
        });

        this.documentsBucket.addEventNotification(
            s3.EventType.OBJECT_CREATED,
            new s3n.SqsDestination(this.processorQueue),
            { prefix: 'documents/' }
        );

        const uploadLambda = this.createGoLambda('UploadLambda', 'cloudvault-upload', 'upload', {
            DOCUMENTS_BUCKET: this.documentsBucket.bucketName,
            DOCUMENTS_TABLE: this.documentsTable.tableName,
            AUDIT_LOG_TABLE: this.auditLogTable.tableName,
        });

        this.documentsBucket.grantPut(uploadLambda);
        this.documentsTable.grantWriteData(uploadLambda);
        this.auditLogTable.grantWriteData(uploadLambda);

        const processorLambda = this.createGoLambda('ProcessorLambda', 'cloudvault-processor', 'processor', {
            DOCUMENTS_BUCKET: this.documentsBucket.bucketName,
            DOCUMENTS_TABLE: this.documentsTable.tableName,
            AUDIT_LOG_TABLE: this.auditLogTable.tableName,
        });

        this.documentsBucket.grantRead(processorLambda);
        this.documentsTable.grantReadWriteData(processorLambda);
        this.auditLogTable.grantWriteData(processorLambda);

        processorLambda.addEventSource(new lambdaEvents.SqsEventSource(this.processorQueue, {
            batchSize: 1,
            maxConcurrency: 5,
        }));

        const apiLambda = this.createGoLambda('ApiLambda', 'cloudvault-api', 'api', {
            DOCUMENTS_BUCKET: this.documentsBucket.bucketName,
            DOCUMENTS_TABLE: this.documentsTable.tableName,
            AUDIT_LOG_TABLE: this.auditLogTable.tableName,
        });

        this.documentsBucket.grantRead(apiLambda);
        this.documentsTable.grantReadData(apiLambda);
        this.auditLogTable.grantWriteData(apiLambda);

        this.api = new apigatewayv2.HttpApi(this, 'CloudVaultApi', {
            apiName: 'cloudvault-api',
            corsPreflight: {
                allowOrigins: ['*'],
                allowMethods: [apigatewayv2.CorsHttpMethod.GET, apigatewayv2.CorsHttpMethod.POST],
                allowHeaders: ['Content-Type', 'X-Api-Key', 'X-User-Id'],
            },
        });

        const uploadIntegration = new apigatewayv2Integrations.HttpLambdaIntegration('UploadIntegration', uploadLambda);
        const apiIntegration = new apigatewayv2Integrations.HttpLambdaIntegration('ApiIntegration', apiLambda);

        this.api.addRoutes({ path: '/documents', methods: [apigatewayv2.HttpMethod.POST], integration: uploadIntegration });
        this.api.addRoutes({ path: '/documents', methods: [apigatewayv2.HttpMethod.GET], integration: apiIntegration });
        this.api.addRoutes({ path: '/documents/{id}', methods: [apigatewayv2.HttpMethod.GET], integration: apiIntegration });
        this.api.addRoutes({ path: '/documents/{id}/download', methods: [apigatewayv2.HttpMethod.POST], integration: apiIntegration });

        this.createAlarms(processorLambda, this.deadLetterQueue);

        new cdk.CfnOutput(this, 'ApiEndpoint', { value: this.api.apiEndpoint, exportName: 'CloudVault-ApiEndpoint' });
        new cdk.CfnOutput(this, 'DocumentsBucketName', { value: this.documentsBucket.bucketName, exportName: 'CloudVault-DocumentsBucket' });
        new cdk.CfnOutput(this, 'DocumentsTableName', { value: this.documentsTable.tableName, exportName: 'CloudVault-DocumentsTable' });
        new cdk.CfnOutput(this, 'AuditLogTableName', { value: this.auditLogTable.tableName, exportName: 'CloudVault-AuditLogTable' });
        new cdk.CfnOutput(this, 'ProcessorQueueUrl', { value: this.processorQueue.queueUrl, exportName: 'CloudVault-ProcessorQueue' });
        new cdk.CfnOutput(this, 'DLQUrl', { value: this.deadLetterQueue.queueUrl, exportName: 'CloudVault-DLQ' });
    }

    private createGoLambda(id: string, functionName: string, cmdName: string, env: Record<string, string>): lambda.Function {
        const backendPath = path.join(__dirname, '../../backend');
        const cmdPath = path.join(backendPath, 'cmd', cmdName);
        const buildDir = path.join(__dirname, '../.build', cmdName);

        fs.mkdirSync(buildDir, { recursive: true });

        execSync(`GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -tags lambda.norpc -o ${buildDir}/bootstrap .`, {
            cwd: cmdPath,
            env: { ...process.env },
            stdio: 'inherit',
        });

        const fn = new lambda.Function(this, id, {
            functionName,
            runtime: lambda.Runtime.PROVIDED_AL2023,
            handler: 'bootstrap',
            code: lambda.Code.fromAsset(buildDir),
            architecture: lambda.Architecture.ARM_64,
            memorySize: 256,
            timeout: cdk.Duration.seconds(30),
            environment: env,
            logRetention: logs.RetentionDays.TWO_WEEKS,
        });

        return fn;
    }

    private createAlarms(processorLambda: lambda.Function, dlq: sqs.Queue) {
        new cloudwatch.Alarm(this, 'ProcessorErrorAlarm', {
            alarmName: 'cloudvault-processor-errors',
            metric: processorLambda.metricErrors({ period: cdk.Duration.minutes(5) }),
            threshold: 1,
            evaluationPeriods: 1,
            treatMissingData: cloudwatch.TreatMissingData.NOT_BREACHING,
        });

        new cloudwatch.Alarm(this, 'DLQMessagesAlarm', {
            alarmName: 'cloudvault-dlq-messages',
            metric: dlq.metricApproximateNumberOfMessagesVisible({ period: cdk.Duration.minutes(5) }),
            threshold: 1,
            evaluationPeriods: 1,
            treatMissingData: cloudwatch.TreatMissingData.NOT_BREACHING,
        });

        new cloudwatch.Alarm(this, 'ProcessorDurationAlarm', {
            alarmName: 'cloudvault-processor-duration',
            metric: processorLambda.metricDuration({ period: cdk.Duration.minutes(5), statistic: 'p99' }),
            threshold: 25000,
            evaluationPeriods: 2,
            treatMissingData: cloudwatch.TreatMissingData.NOT_BREACHING,
        });
    }
}
