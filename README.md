# Voice Server

WebRTC-based voice communication server for LAN Nexus, implementing an SFU (Selective Forwarding Unit) architecture.

## Features

- **WebRTC SFU**: Selective forwarding of audio streams for optimal LAN performance
- **Room Management**: Create, manage, and monitor voice rooms
- **JWT Authentication**: Secure token-based authentication
- **WebSocket Signaling**: Real-time signaling for WebRTC connections
- **Backend Integration**: REST API and webhook callbacks for launcher integration
- **Opus Audio**: High-quality audio codec optimized for voice

## Architecture

```
Clients <--WebRTC Audio--> Voice Server <--REST/Webhooks--> Backend
        <--WebSocket Signaling-->
```

## Quick Start

### Prerequisites

- Go 1.21 or higher
- Access to a LAN network

### Installation

1. Clone the repository and navigate to the voice-server directory

2. Install dependencies:
```bash
go mod tidy
```

3. Configure environment variables:
```bash
cp .env.example .env
# Edit .env with your configuration
```

4. Run the server:
```bash
go run main.go
```

Or with a config file:
```bash
go run main.go -config config.yaml
```

### Building

```bash
go build -o voice-server
./voice-server
```

When the server starts, it will display all available network interfaces:

```
Server listening on 0.0.0.0:8080
Available network interfaces:
  - http://192.168.1.100:8080
REST API endpoints:
  - Health:      http://localhost:8080/health
  - Rooms:       http://localhost:8080/api/rooms
WebSocket signaling:
  - ws://localhost:8080/signaling?token=<JWT>
```

### Accessing from LAN

By default, the server listens on `0.0.0.0` (all interfaces), making it accessible from other devices on your LAN.

**To connect from another device:**
1. Note the IP address shown in "Available network interfaces"
2. On other devices, use that IP instead of localhost
3. Example: `ws://192.168.1.100:8080/signaling?token=<JWT>`

**For localhost-only access:**
Set `VOICE_SERVER_HOST=127.0.0.1` or update `config.yaml`

## Configuration

Configuration can be provided via:
1. `config.yaml` file (use `-config` flag)
2. Environment variables (take precedence over config file)

### Environment Variables

- `VOICE_SERVER_HOST`: Interface to bind to (default: 0.0.0.0 - all interfaces)
  - `0.0.0.0`: Listen on all network interfaces (LAN accessible)
  - `127.0.0.1`: Listen on localhost only (local testing only)
- `VOICE_SERVER_PORT`: Port to run the server on (default: 8080)
- `JWT_SECRET`: Secret key for JWT validation (required)
- `BACKEND_URL`: URL of the launcher backend (for reference)

### Config File

See `config.yaml` for a complete example.

## API Documentation

### REST API

#### Health Check
```http
GET /health
```

Returns server health status and active room count.

#### Create Room
```http
POST /api/rooms
Content-Type: application/json

{
  "roomId": "game-123-room-1",
  "gameSessionId": "game-123",
  "maxParticipants": 20,
  "callbackUrl": "http://backend:3000/voice-events"
}
```

#### Get Room
```http
GET /api/rooms/:roomId
```

#### List Rooms
```http
GET /api/rooms
```

#### Get Participants
```http
GET /api/rooms/:roomId/participants
```

#### Delete Room
```http
DELETE /api/rooms/:roomId
```

### WebSocket Signaling

Connect to: `ws://server:8080/signaling?token=<JWT>`

#### Message Types

**Join Room**
```json
{
  "type": "join-room",
  "roomId": "game-123-room-1"
}
```

**WebRTC Offer**
```json
{
  "type": "offer",
  "sdp": "<SDP_STRING>",
  "roomId": "game-123-room-1"
}
```

**WebRTC Answer**
```json
{
  "type": "answer",
  "sdp": "<SDP_STRING>",
  "participantId": "user-456"
}
```

**ICE Candidate**
```json
{
  "type": "ice-candidate",
  "candidate": {
    "candidate": "...",
    "sdpMid": "...",
    "sdpMLineIndex": 0
  }
}
```

### Webhooks (Server → Backend)

The voice server sends events to the configured callback URL:

```json
{
  "event": "user-joined",
  "roomId": "game-123-room-1",
  "userId": "user-456",
  "username": "Player1",
  "timestamp": "2025-11-14T10:30:00Z"
}
```

Events: `user-joined`, `user-left`, `room-empty`

## JWT Token Format

The server expects JWT tokens with the following claims:

```json
{
  "userId": "user-123",
  "roomId": "game-456-room-1",
  "username": "PlayerOne",
  "exp": 1700000000
}
```

Tokens must be signed with the configured JWT secret using HS256.

## Development

### Project Structure

```
voice-server/
├── main.go              # Entry point
├── config/
│   └── config.go        # Configuration management
├── auth/
│   └── jwt.go           # JWT validation
├── handlers/
│   ├── rest.go          # REST API handlers
│   └── signaling.go     # WebSocket signaling
├── room/
│   ├── manager.go       # Room lifecycle management
│   └── room.go          # Room structure
├── participant/
│   └── participant.go   # Participant structure
└── callbacks/
    └── notifier.go      # Backend event notifications
```

### Running Tests

```bash
go test ./...
```

### Logging

Set `LOGGING_LEVEL` environment variable or `logging.level` in config:
- `debug`: Verbose logging
- `info`: Standard logging (default)
- `error`: Error logging only

## Production Considerations

1. **Security**: Always use a strong JWT secret in production
2. **Network**: Ensure firewall rules allow WebRTC traffic (UDP)
3. **Monitoring**: Monitor active connections and room counts
4. **Callbacks**: Ensure backend webhook endpoint is reliable
5. **Timeouts**: Configure appropriate idle timeouts for your use case

## Troubleshooting

### WebRTC Connection Issues

1. Check that UDP ports are open for WebRTC traffic
2. Verify JWT token is valid and not expired
3. Ensure room exists before joining
4. Check browser console for WebRTC errors

### Audio Not Working

1. Verify microphone permissions in browser
2. Check Opus codec is supported
3. Monitor server logs for track forwarding errors
4. Test with multiple clients to isolate issues

## License

MIT License - see LICENSE file for details
