# Voice Server Monitoring Dashboard

## Overview
A real-time web-based monitoring interface for the Voice Server that displays active rooms, connected participants, and audio activity status using WebSocket for instant updates.

## Features

- **Real-time WebSocket Updates**: Instant updates every second via WebSocket connection
- **Auto-reconnect**: Automatically reconnects if connection is lost
- **Server Statistics**: Total rooms, participants, and uptime
- **Room Information**: 
  - Room ID and Game Session ID
  - Current vs. maximum participants
  - Creation time
- **Participant Details**:
  - Username and User ID
  - Connection duration (auto-updating)

## Access

### Web UI
Open your browser and navigate to:
```
http://localhost:8080/monitor
```

The page will automatically connect via WebSocket and receive real-time updates.

### WebSocket Endpoint
Connect directly to the WebSocket for real-time stats:
```
ws://localhost:8080/api/monitor/ws
```

### REST API Endpoint (Legacy)
Get a one-time snapshot of statistics:
```
http://localhost:8080/api/monitor/stats
```

## API Response Format

```json
{
  "totalRooms": 2,
  "totalParticipants": 5,
  "rooms": [
    {
      "roomId": "room-123",
      "gameSessionId": "game-456",
      "participantCount": 3,
      "maxParticipants": 20,
      "createdAt": "2025-12-07T10:30:00Z",
      "participants": [
        {
          "id": "participant-789",
          "username": "Player1",
          "userId": "user-001",
          "joinedAt": "2025-12-07T10:31:00Z",
          "duration": "5m 23s",
          "hasTracks": true,
          "trackCount": 1,
          "isSpeaking": true
        }
      ]
    }
  ],
  "timestamp": "2025-12-07T10:36:23Z"
}
```

## Participant Status Indicators

Currently, participants are listed with their connection information. Status badges have been removed for simplicity.

## Usage

1. Start the voice server:
   ```bash
   go run main.go
   ```

2. Open the monitor in your browser:
   ```
   http://localhost:8080/monitor
   ```

3. The dashboard will automatically update as:
   - Rooms are created/deleted
   - Participants join/leave
   - Audio tracks are added/removed

## Integration

You can integrate the monitoring via WebSocket or REST API:

### WebSocket Integration (Recommended)
```javascript
// Connect to WebSocket for real-time updates
const ws = new WebSocket('ws://localhost:8080/api/monitor/ws');

ws.onmessage = (event) => {
  const stats = JSON.parse(event.data);
  console.log(`Active rooms: ${stats.totalRooms}`);
  console.log(`Total participants: ${stats.totalParticipants}`);
  // Stats update automatically every second
};

ws.onerror = (error) => {
  console.error('WebSocket error:', error);
};

ws.onclose = () => {
  console.log('Disconnected - implement reconnect logic');
};
```

### REST API Integration (One-time queries)
```javascript
// Fetch current stats once
async function getServerStats() {
  const response = await fetch('http://localhost:8080/api/monitor/stats');
  const stats = await response.json();
  console.log(`Active rooms: ${stats.totalRooms}`);
  console.log(`Total participants: ${stats.totalParticipants}`);
  return stats;
}
```

## Styling

The monitor features a modern, responsive design:
- Gradient purple background
- Card-based layout
- Color-coded status badges
- Hover effects on stat cards
- Mobile-friendly responsive grid

## Notes

- The monitor does not require authentication
- All times are displayed in the server's local timezone
- Duration is formatted as hours/minutes/seconds (e.g., "1h 23m 45s")
- Empty rooms are displayed with a placeholder message
