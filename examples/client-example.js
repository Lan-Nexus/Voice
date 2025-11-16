/**
 * Voice Client Example
 *
 * This is a basic example of how to connect to the voice server from a browser client.
 * In a production environment, this would be integrated into the Electron app.
 */

class VoiceClient {
  constructor(serverUrl, token) {
    this.serverUrl = serverUrl;
    this.token = token;
    this.ws = null;
    this.peerConnection = null;
    this.localStream = null;
    this.remoteStreams = new Map();
  }

  /**
   * Connect to the voice server
   */
  async connect() {
    return new Promise((resolve, reject) => {
      this.ws = new WebSocket(`${this.serverUrl}/signaling?token=${this.token}`);

      this.ws.onopen = () => {
        console.log('Connected to voice server');
        resolve();
      };

      this.ws.onerror = (error) => {
        console.error('WebSocket error:', error);
        reject(error);
      };

      this.ws.onmessage = (event) => {
        this.handleSignalingMessage(JSON.parse(event.data));
      };

      this.ws.onclose = () => {
        console.log('Disconnected from voice server');
        this.cleanup();
      };
    });
  }

  /**
   * Join a voice room
   */
  async joinRoom(roomId) {
    // Get user media (microphone access)
    try {
      this.localStream = await navigator.mediaDevices.getUserMedia({
        audio: {
          echoCancellation: true,
          noiseSuppression: true,
          autoGainControl: true,
        },
        video: false,
      });
    } catch (error) {
      console.error('Failed to get microphone access:', error);
      throw error;
    }

    // Create peer connection
    this.peerConnection = new RTCPeerConnection({
      iceServers: [], // No STUN/TURN needed for LAN
    });

    // Add local tracks to peer connection
    this.localStream.getTracks().forEach((track) => {
      this.peerConnection.addTrack(track, this.localStream);
    });

    // Handle ICE candidates
    this.peerConnection.onicecandidate = (event) => {
      if (event.candidate) {
        this.sendMessage({
          type: 'ice-candidate',
          candidate: event.candidate.toJSON(),
        });
      }
    };

    // Handle incoming tracks
    this.peerConnection.ontrack = (event) => {
      console.log('Received remote track');
      const [remoteStream] = event.streams;

      // Play the remote audio
      const audio = new Audio();
      audio.srcObject = remoteStream;
      audio.play();

      this.remoteStreams.set(event.track.id, remoteStream);
    };

    // Create and send offer
    const offer = await this.peerConnection.createOffer();
    await this.peerConnection.setLocalDescription(offer);

    // Send join-room message
    this.sendMessage({
      type: 'join-room',
      roomId: roomId,
    });

    // Send offer
    this.sendMessage({
      type: 'offer',
      sdp: offer.sdp,
      roomId: roomId,
    });
  }

  /**
   * Leave the current room
   */
  leaveRoom() {
    this.cleanup();
    if (this.ws) {
      this.ws.close();
    }
  }

  /**
   * Mute/unmute microphone
   */
  setMuted(muted) {
    if (this.localStream) {
      this.localStream.getAudioTracks().forEach((track) => {
        track.enabled = !muted;
      });
    }
  }

  /**
   * Handle signaling messages from server
   */
  async handleSignalingMessage(message) {
    console.log('Received message:', message.type);

    switch (message.type) {
      case 'joined-room':
        console.log('Successfully joined room:', message.roomId);
        break;

      case 'answer':
        await this.peerConnection.setRemoteDescription({
          type: 'answer',
          sdp: message.sdp,
        });
        break;

      case 'ice-candidate':
        if (message.candidate) {
          await this.peerConnection.addIceCandidate(message.candidate);
        }
        break;

      case 'participant-joined':
        console.log('Participant joined:', message.username);
        // Emit event for UI update
        this.emit('user-joined', {
          userId: message.userId,
          username: message.username,
        });
        break;

      case 'participant-left':
        console.log('Participant left:', message.username);
        // Emit event for UI update
        this.emit('user-left', {
          userId: message.userId,
          username: message.username,
          reason: message.reason,
        });
        break;

      case 'error':
        console.error('Server error:', message.code, message.message);
        this.emit('error', {
          code: message.code,
          message: message.message,
        });
        break;

      default:
        console.warn('Unknown message type:', message.type);
    }
  }

  /**
   * Send message to server
   */
  sendMessage(message) {
    if (this.ws && this.ws.readyState === WebSocket.OPEN) {
      this.ws.send(JSON.stringify(message));
    }
  }

  /**
   * Simple event emitter
   */
  emit(event, data) {
    if (this.listeners && this.listeners[event]) {
      this.listeners[event].forEach((callback) => callback(data));
    }
  }

  on(event, callback) {
    if (!this.listeners) {
      this.listeners = {};
    }
    if (!this.listeners[event]) {
      this.listeners[event] = [];
    }
    this.listeners[event].push(callback);
  }

  /**
   * Cleanup resources
   */
  cleanup() {
    if (this.localStream) {
      this.localStream.getTracks().forEach((track) => track.stop());
      this.localStream = null;
    }

    if (this.peerConnection) {
      this.peerConnection.close();
      this.peerConnection = null;
    }

    this.remoteStreams.clear();
  }
}

// Usage example:
async function exampleUsage() {
  // Obtain JWT token from your backend
  const token = 'your-jwt-token-here';
  const serverUrl = 'ws://localhost:8080';

  // Create voice client
  const voiceClient = new VoiceClient(serverUrl, token);

  // Listen to events
  voiceClient.on('user-joined', (data) => {
    console.log(`${data.username} joined the room`);
  });

  voiceClient.on('user-left', (data) => {
    console.log(`${data.username} left the room`);
  });

  voiceClient.on('error', (data) => {
    console.error('Voice error:', data.message);
  });

  try {
    // Connect to server
    await voiceClient.connect();

    // Join a room
    await voiceClient.joinRoom('game-123-room-1');

    // Mute/unmute
    voiceClient.setMuted(true);  // Mute
    voiceClient.setMuted(false); // Unmute

    // Leave room when done
    // voiceClient.leaveRoom();
  } catch (error) {
    console.error('Failed to connect:', error);
  }
}
