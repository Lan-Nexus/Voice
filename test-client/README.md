# Voice Server Test Client

A lightweight HTML/JavaScript test client for the Voice Server. Supports both microphone input and audio file streaming over WebRTC.

## Features

- **Dual Audio Sources**
  - Microphone: Real-time voice communication
  - Audio File: Stream MP3/audio files for testing without speaking
- **Real-time Participant List**: See who's in the room
- **Activity Log**: Monitor all events and messages
- **Connection Management**: Easy connect/disconnect controls
- **Mute/Unmute**: Control your audio output
- **JWT Token Support**: Use real or test tokens
- **Beautiful UI**: Clean, modern interface

## Quick Start

### 1. Start the Voice Server

Make sure the voice server is running:

```bash
cd ..
./voice-server
```

The server should be running on `http://localhost:8080`

### 2. Generate JWT Token (Optional)

If you want to use proper JWT authentication:

```bash
node generate-token.js TestUser test-room-1
```

Copy the generated token and paste it into the test client.

**Note**: The test client can auto-generate a test token, but it won't work if the server requires proper HMAC signatures.

### 3. Open the Test Client

Simply open `index.html` in a web browser:

```bash
# Using Python 3
python3 -m http.server 8000

# Or using Node.js (if you have http-server installed)
npx http-server -p 8000

# Then open: http://localhost:8000
```

Or just open the file directly in your browser:
```bash
open index.html  # macOS
xdg-open index.html  # Linux
start index.html  # Windows
```

## Usage Guide

### Testing with Microphone

1. **Configure Connection Settings**
   - Server URL: `ws://localhost:8080`
   - Room ID: `test-room-1` (or any room name)
   - Username: Your display name
   - User ID: Auto-generated or custom
   - JWT Token: Leave empty for test mode or paste a real token

2. **Select Audio Source**
   - Choose "Microphone"

3. **Connect**
   - Click "Connect" button
   - Allow microphone access when prompted
   - Wait for connection status to show "Connected"

4. **Controls**
   - **Mute**: Toggle your microphone on/off
   - **Disconnect**: Leave the room and disconnect

### Testing with Audio File

Perfect for testing without needing to speak or when testing alone.

1. **Select Audio Source**
   - Choose "MP3 File"
   - Click to select an audio file (MP3, WAV, OGG, etc.)

2. **Connect**
   - Click "Connect"
   - The audio file will loop continuously and stream to other participants

3. **What Happens**
   - The audio file plays through your speakers (so you can hear it)
   - The audio is also streamed through WebRTC to all room participants
   - Other participants will hear your audio file as if it were your microphone

### Testing with Multiple Clients

1. **Open Multiple Browser Windows/Tabs**
   - Open 2-4 instances of the test client

2. **Configure Each Client**
   - Use different usernames (e.g., "Alice", "Bob", "Charlie")
   - Use the same Room ID
   - Use the same Server URL

3. **Test Scenarios**
   - Mix microphone and file-based clients
   - Test mute/unmute functionality
   - Test participant join/leave events
   - Test audio quality and latency

## JWT Token Generation

### Using the Generator Script

```bash
# Generate token with defaults
node generate-token.js

# Generate token with custom values
node generate-token.js "John Doe" "game-room-5" "user-123"
```

### JWT Configuration

The token generator uses the secret from environment variable or default:

```bash
# Set JWT secret to match your voice server
export JWT_SECRET="your-secret-key-change-me"
node generate-token.js
```

### Token Format

Generated tokens contain:
- `userId`: Unique user identifier
- `roomId`: Room to join
- `username`: Display name
- `exp`: Expiration time (1 hour)

## Troubleshooting

### Connection Issues

**Problem**: "WebSocket connection failed"
- **Solution**: Ensure voice server is running on the correct port
- Check server URL (should be `ws://` not `http://`)
- Check firewall settings

**Problem**: "Invalid token"
- **Solution**: Use the token generator with correct JWT secret
- Ensure JWT secret matches the server configuration
- Check token hasn't expired

### Audio Issues

**Problem**: "Microphone access denied"
- **Solution**: Allow microphone permissions in browser
- Check browser settings for microphone access
- Try HTTPS if using secure context

**Problem**: "No audio from other participants"
- **Solution**: Check browser console for errors
- Ensure other participants are connected
- Check system audio volume and settings
- Try unmuting/remuting

**Problem**: "Audio file won't play"
- **Solution**: Use supported audio formats (MP3, WAV, OGG)
- Check browser console for decode errors
- Ensure file isn't corrupted
- Try a different audio file

### WebRTC Issues

**Problem**: "Peer connection failed"
- **Solution**: This is an SFU server, so all connections go through the server
- Check server logs for errors
- Ensure room exists (may need to create via REST API first)
- Try refreshing and reconnecting

## Browser Compatibility

- **Chrome/Edge**: Full support ✅
- **Firefox**: Full support ✅
- **Safari**: Full support ✅
- **Mobile Browsers**: Should work, but not optimized

**Note**: HTTPS is required for microphone access in production. For local testing, `localhost` is treated as secure.

## File Structure

```
test-client/
├── index.html           # Main test client UI
├── voice-client.js      # WebRTC client implementation
├── generate-token.js    # JWT token generator
└── README.md           # This file
```

## Testing Checklist

Use this checklist to verify all functionality:

- [ ] Connect with microphone
- [ ] Connect with audio file
- [ ] Multiple clients can join same room
- [ ] Can see other participants in the list
- [ ] Can hear other participants' audio
- [ ] Mute/unmute works correctly
- [ ] Disconnect works properly
- [ ] Participant join events appear in log
- [ ] Participant leave events appear in log
- [ ] Audio quality is acceptable
- [ ] Low latency (< 500ms on LAN)

## Sample Audio Files

For testing, you can use:
- Any MP3 file from your music library
- Online sample files (freesound.org)
- Generate test tones with Audacity
- Record a short message with your phone

## Advanced Testing

### Load Testing

Open multiple browser windows to test with many participants:

```bash
# Open 10 clients (adjust for your system)
for i in {1..10}; do
  open http://localhost:8000/index.html
done
```

### Network Simulation

Use browser DevTools to simulate network conditions:
1. Open DevTools (F12)
2. Go to Network tab
3. Change throttling to "Slow 3G" or "Fast 3G"
4. Test audio quality under poor network conditions

### Recording

To record a test session:
1. Use browser's built-in screen recording
2. Or use OBS Studio to capture audio/video
3. Verify audio quality and latency in recordings

## Support

If you encounter issues:
1. Check the Activity Log in the test client
2. Open browser console (F12) for detailed errors
3. Check voice server logs
4. Verify JWT token is valid
5. Ensure room exists on the server

## License

MIT License - Part of the LAN Nexus Voice Server project
