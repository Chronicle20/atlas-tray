#!/bin/bash
# Test script that runs tests individually to avoid parallel test issues

set -e

echo "Running tests individually..."

echo "Testing main package..."
go test -v . -count=1

echo "Testing config package..."
go test -v ./config/ -count=1

echo "Testing icons package..."
go test -v ./icons/ -count=1

echo "Testing launcher package..."
go test -v ./launcher/ -count=1

echo "Testing tray package..."
go test -v ./tray/ -count=1

echo "Testing validation package..."
go test -v ./validation/ -count=1

echo "All tests completed successfully!"