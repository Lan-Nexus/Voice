#!/bin/bash

# Script to create a test room via REST API
# Usage: ./create-room.sh [roomId] [gameSessionId]

BASE_URL="http://localhost:8080"
ROOM_ID="${1:-test-room-1}"
GAME_SESSION_ID="${2:-game-session-test}"

echo "Creating room: $ROOM_ID"
echo "Game session: $GAME_SESSION_ID"
echo

curl -X POST "$BASE_URL/api/rooms" \
  -H "Content-Type: application/json" \
  -d "{
    \"roomId\": \"$ROOM_ID\",
    \"gameSessionId\": \"$GAME_SESSION_ID\",
    \"maxParticipants\": 20,
    \"callbackUrl\": \"http://localhost:3000/voice-events\"
  }" | jq .

echo
echo "Room created successfully!"
echo "You can now connect clients to room: $ROOM_ID"
