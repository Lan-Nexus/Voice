#!/bin/bash

# Test script for Voice Server API
BASE_URL="http://localhost:8080"

echo "=== Voice Server API Test ==="
echo

# Test 1: Health Check
echo "1. Testing health check..."
curl -s "$BASE_URL/health" | jq .
echo
echo

# Test 2: Create Room
echo "2. Creating a room..."
curl -s -X POST "$BASE_URL/api/rooms" \
  -H "Content-Type: application/json" \
  -d '{
    "roomId": "test-room-1",
    "gameSessionId": "game-session-123",
    "maxParticipants": 10,
    "callbackUrl": "http://localhost:3000/voice-events"
  }' | jq .
echo
echo

# Test 3: List Rooms
echo "3. Listing all rooms..."
curl -s "$BASE_URL/api/rooms" | jq .
echo
echo

# Test 4: Get Room Details
echo "4. Getting room details..."
curl -s "$BASE_URL/api/rooms/test-room-1" | jq .
echo
echo

# Test 5: Get Participants
echo "5. Getting participants in room..."
curl -s "$BASE_URL/api/rooms/test-room-1/participants" | jq .
echo
echo

# Test 6: Delete Room (commented out by default)
# echo "6. Deleting room..."
# curl -s -X DELETE "$BASE_URL/api/rooms/test-room-1"
# echo
# echo

echo "=== Tests Complete ==="
