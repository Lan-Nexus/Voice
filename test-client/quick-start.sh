#!/bin/bash

# Quick Start Script for Voice Server Test Client
# This script helps you get started quickly with testing

set -e

echo "==================================="
echo "Voice Server Test Client Setup"
echo "==================================="
echo

# Check if voice server is running
echo "Checking if voice server is running..."
if curl -s http://10.79.101.18:8080/health > /dev/null 2>&1; then
    echo "✓ Voice server is running"
else
    echo "✗ Voice server is not running"
    echo
    echo "Please start the voice server first:"
    echo "  cd .. && ./voice-server"
    echo
    exit 1
fi

echo

# Create a test room
echo "Creating test room..."
ROOM_ID="test-room-1"
curl -s -X POST "http://10.79.101.18:8080/api/rooms" \
  -H "Content-Type: application/json" \
  -d "{
    \"roomId\": \"$ROOM_ID\",
    \"gameSessionId\": \"test-session\",
    \"maxParticipants\": 20,
    \"callbackUrl\": \"http://10.79.101.18:3000/voice-events\"
  }" > /dev/null 2>&1

echo "✓ Room created: $ROOM_ID"
echo

# Generate tokens for multiple test users
echo "Generating JWT tokens..."
echo

TOKEN1=$(node generate-token.js "Josh" "$ROOM_ID" "user-josh" | grep "^eyJ" | tr -d '\n')
TOKEN2=$(node generate-token.js "Terry" "$ROOM_ID" "user-terry" | grep "^eyJ" | tr -d '\n')
TOKEN3=$(node generate-token.js "Sam" "$ROOM_ID" "user-sam" | grep "^eyJ" | tr -d '\n')

echo "✓ Tokens generated for Josh, Terry, and Sam"
echo

# Display information
echo "==================================="
echo "Setup Complete!"
echo "==================================="
echo
echo "Test Room: $ROOM_ID"
echo "Server:    http://10.79.101.18:8080"
echo
echo "Next Steps:"
echo "1. Start a local web server:"
echo "   python3 -m http.server 8000"
echo
echo "2. Open the test client in your browser:"
echo "   http://10.79.101.18:8000/index.html"
echo
echo "3. Use these pre-generated tokens:"
echo
echo "Josh's token:"
echo "$TOKEN1"
echo
echo "Terry's token:"
echo "$TOKEN2"
echo
echo "Sam's token:"
echo "$TOKEN3"
echo
echo "Or open multiple browser windows and use different tokens!"
echo
echo "==================================="
