#!/bin/bash
set -e

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
PROJECT_ROOT="$(dirname "$SCRIPT_DIR")"

echo "==> Building Go Lambdas..."
cd "$PROJECT_ROOT/backend"
go mod tidy
go build ./...

echo "==> Installing CDK dependencies..."
cd "$PROJECT_ROOT/infra"
npm install

echo "==> Synthesizing CloudFormation..."
npx cdk synth --quiet

echo "==> Deploying stack..."
npx cdk deploy --all --require-approval never

echo ""
echo "==> Deployment complete!"
echo ""
npx cdk outputs --json 2>/dev/null || echo "Run 'cdk outputs' to see endpoints"
