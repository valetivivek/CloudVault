#!/usr/bin/env node
import 'source-map-support/register';
import * as cdk from 'aws-cdk-lib';
import { CloudVaultStack } from '../lib/cloudvault-stack';

const app = new cdk.App();

new CloudVaultStack(app, 'CloudVaultStack', {
    env: {
        account: process.env.CDK_DEFAULT_ACCOUNT,
        region: process.env.CDK_DEFAULT_REGION || 'us-east-1',
    },
    description: 'CloudVault - Secure Document Ingestion & Audit Trail',
});
