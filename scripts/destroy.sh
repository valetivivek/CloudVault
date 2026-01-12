#!/bin/bash
set -e

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
PROJECT_ROOT="$(dirname "$SCRIPT_DIR")"

echo "==> Destroying CloudVault stack..."
cd "$PROJECT_ROOT/infra"
npx cdk destroy --all --force

echo "==> Stack destroyed"
