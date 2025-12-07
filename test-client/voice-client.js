/**
 * VoiceClient - WebRTC Voice Communication Client
 *
 * Supports both microphone input and audio file streaming
 */

class VoiceClient {
  constructor(config) {
    this.config = config;
    this.ws = null;
    this.peerConnection = null;
    this.localStream = null;
    this.remoteStreams = new Map();
    this.participants = new Map();
    this.listeners = {};
    this.isMuted = false;
    this.audioContext = null;
    this.audioSource = null;
    this.noiseGateThreshold = -50; // dB
    this.localAnalyzer = null;
    this.localGainNode = null;
    this.remoteAnalyzers = new Map();
    this.analyzerInterval = null;
    this.speakingStates = new Map(); // Track speaking states for immediate cutoff
    this.gateCloseTimer = null; // Timer for delayed gate closing
    this.gateIsOpen = false; // Track current gate state
    this.speakingStopTimer = null; // Timer for delayed "stopped speaking" notification
  }

  /**
   * Connect to the voice server
   */
  async connect() {
    return new Promise((resolve, reject) => {
      // Generate or use provided JWT token
      const token = this.config.jwtToken || this.generateTestToken();
      const wsUrl = `${this.config.serverUrl}/signaling?token=${token}`;

      console.log('Connecting to:', wsUrl);
      this.ws = new WebSocket(wsUrl);

      this.ws.onopen = () => {
        console.log('WebSocket connected');
        this.emit('connected');
        resolve();
      };

      this.ws.onerror = (error) => {
        console.error('WebSocket error:', error);
        this.emit('error', { message: 'WebSocket connection failed' });
        reject(error);
      };

      this.ws.onmessage = (event) => {
        try {
          const message = JSON.parse(event.data);
          console.log('← Received message:', message.type);
          this.handleSignalingMessage(message);
        } catch (error) {
          console.error('Failed to parse message:', error);
          console.error('Raw message:', event.data);
        }
      };

      this.ws.onclose = () => {
        console.log('WebSocket closed');
        this.cleanup();
        this.emit('disconnected');
      };
    });
  }

  /**
   * Join a voice room
   */
  async joinRoom() {
    try {
      console.log('=== JOIN ROOM ===');
      console.log('Audio source:', this.config.audioSource);
      console.log('Room ID:', this.config.roomId);
      console.log('Username:', this.config.username);

      // Get audio stream based on source type
      if (this.config.audioSource === 'file') {
        console.log('Using FILE audio source');
        await this.setupFileStream();
      } else {
        console.log('Using MICROPHONE audio source');
        await this.setupMicrophoneStream();
      }

      // Create peer connection
      await this.setupPeerConnection();

      // Send join-room message
      this.sendMessage({
        type: 'join-room',
        roomId: this.config.roomId,
      });

      // Add local participant
      this.participants.set(this.config.userId, {
        userId: this.config.userId,
        username: this.config.username,
        isLocal: true,
      });

    } catch (error) {
      console.error('Failed to join room:', error);
      this.emit('error', { message: error.message });
      throw error;
    }
  }

  /**
   * Setup microphone stream
   */
  async setupMicrophoneStream() {
    try {
      console.log('Requesting microphone access...');
      const rawStream = await navigator.mediaDevices.getUserMedia({
        audio: {
          echoCancellation: true,
          noiseSuppression: true,
          autoGainControl: true,
          sampleRate: 48000,
        },
        video: false,
      });
      console.log('Microphone access granted:', rawStream.getAudioTracks());
      console.log('Audio track settings:', rawStream.getAudioTracks()[0].getSettings());

      // Setup audio analysis and noise gate
      await this.setupAudioAnalysis(rawStream);

    } catch (error) {
      console.error('Microphone access denied:', error);
      throw new Error('Microphone access denied. Please allow microphone permissions.');
    }
  }

  /**
   * Setup file stream (MP3/audio file)
   */
  async setupFileStream() {
    try {
      if (!this.config.audioFile) {
        throw new Error('No audio file provided');
      }

      console.log('Setting up audio file stream:', this.config.audioFile.name);

      // Create audio context
      this.audioContext = new (window.AudioContext || window.webkitAudioContext)();

      // Create a MediaStream destination
      const destination = this.audioContext.createMediaStreamDestination();
      this.localStream = destination.stream;

      // Load and decode audio file
      const arrayBuffer = await this.config.audioFile.arrayBuffer();
      const audioBuffer = await this.audioContext.decodeAudioData(arrayBuffer);

      // Create audio element for playback control
      const audioElement = new Audio();
      audioElement.src = URL.createObjectURL(this.config.audioFile);
      audioElement.loop = true;

      // Create media element source
      this.audioSource = this.audioContext.createMediaElementSource(audioElement);
      this.audioSource.connect(destination);

      // Also connect to speakers so you can hear what's being sent
      this.audioSource.connect(this.audioContext.destination);

      // Start playback
      await audioElement.play();

      this.emit('streaming');
      console.log('Audio file streaming started');

    } catch (error) {
      console.error('Failed to setup file stream:', error);
      throw new Error('Failed to load audio file: ' + error.message);
    }
  }

  /**
   * Setup audio analysis for local stream with noise gate
   */
  async setupAudioAnalysis(rawStream) {
    // Create audio context if not exists
    if (!this.audioContext) {
      this.audioContext = new (window.AudioContext || window.webkitAudioContext)();
    }

    // Create source from raw stream
    const source = this.audioContext.createMediaStreamSource(rawStream);

    // Create analyzer for level detection
    this.localAnalyzer = this.audioContext.createAnalyser();
    this.localAnalyzer.fftSize = 512;
    this.localAnalyzer.smoothingTimeConstant = 0.1; // Low value for fast response

    // Create gain node for noise gate
    this.localGainNode = this.audioContext.createGain();
    this.localGainNode.gain.value = 1.0;

    // Create destination for output stream
    const destination = this.audioContext.createMediaStreamDestination();

    // Connect: source -> analyzer -> gain -> destination
    source.connect(this.localAnalyzer);
    this.localAnalyzer.connect(this.localGainNode);
    this.localGainNode.connect(destination);

    // Use the processed stream
    this.localStream = destination.stream;

    // Start monitoring audio levels
    this.startAudioLevelMonitoring();

    console.log('Audio analysis and noise gate setup complete');
  }

  /**
   * Start monitoring audio levels for noise gate and activity indicators
   */
  startAudioLevelMonitoring() {
    if (this.analyzerInterval) {
      clearInterval(this.analyzerInterval);
    }

    this.analyzerInterval = setInterval(() => {
      // Monitor local audio level
      if (this.localAnalyzer) {
        const level = this.getAudioLevel(this.localAnalyzer);

        // Emit audio level for UI meter
        this.emit('audio-level', { level });

        // Determine speaking state based on audio level and mute status
        const isAboveThreshold = level > this.noiseGateThreshold;
        const localUserId = this.config.userId;
        const wasSpeaking = this.speakingStates.get(localUserId);

        // Speaking means: not muted AND audio is above threshold
        const currentlySpeaking = !this.isMuted && isAboveThreshold;

        // Apply noise gate with delayed closing (only affects transmitted audio)
        if (!this.isMuted) {
          if (isAboveThreshold) {
            // Audio above threshold - open gate immediately
            if (this.gateCloseTimer) {
              clearTimeout(this.gateCloseTimer);
              this.gateCloseTimer = null;
            }
            this.gateIsOpen = true;
            if (this.localGainNode) {
              this.localGainNode.gain.value = 1.0;
            }
          } else {
            // Audio below threshold - close gate after delay
            if (this.gateIsOpen && !this.gateCloseTimer) {
              // Start close timer
              this.gateCloseTimer = setTimeout(() => {
                this.gateIsOpen = false;
                if (this.localGainNode) {
                  this.localGainNode.gain.value = 0.0;
                }
                this.gateCloseTimer = null;
              }, 200); // 200ms delay
            }
          }
        } else {
          // When muted, close the gate
          this.gateIsOpen = false;
          if (this.localGainNode) {
            this.localGainNode.gain.value = 0.0;
          }
        }

        // Only emit if speaking state changed
        if (wasSpeaking !== currentlySpeaking) {
          this.speakingStates.set(localUserId, currentlySpeaking);
          console.log(`Local speaking state changed: ${currentlySpeaking} for userId: ${localUserId}`);
          this.emit('participant-speaking', {
            userId: localUserId,
            speaking: currentlySpeaking
          });

          // Send speaking status to server with delay for "stopped speaking"
          if (currentlySpeaking) {
            // Cancel any pending "stopped speaking" timer
            if (this.speakingStopTimer) {
              clearTimeout(this.speakingStopTimer);
              this.speakingStopTimer = null;
            }
            // Immediately send "started speaking"
            this.sendSpeakingStatus(true);
          } else {
            // Delay sending "stopped speaking" by 1 second
            this.speakingStopTimer = setTimeout(() => {
              this.sendSpeakingStatus(false);
              this.speakingStopTimer = null;
            }, 1000); // 1 second delay
          }
        }
      }

      // Monitor remote participants
      this.remoteAnalyzers.forEach((analyzer, userId) => {
        const level = this.getAudioLevel(analyzer);
        const isSpeaking = level > -45; // Remote speaking threshold (slightly higher for better detection)

        // Only emit if speaking state changed
        const wasSpeaking = this.speakingStates.get(userId);
        if (wasSpeaking !== isSpeaking) {
          this.speakingStates.set(userId, isSpeaking);
          this.emit('participant-speaking', {
            userId,
            speaking: isSpeaking
          });
        }
      });
    }, 50); // Check every 50ms for faster response
  }

  /**
   * Get audio level in dB from analyzer
   */
  getAudioLevel(analyzer) {
    const dataArray = new Uint8Array(analyzer.fftSize);
    analyzer.getByteTimeDomainData(dataArray);

    // Calculate RMS from time-domain data
    let sum = 0;
    for (let i = 0; i < dataArray.length; i++) {
      // Time domain data is centered at 128, subtract to get amplitude
      const amplitude = (dataArray[i] - 128) / 128;
      sum += amplitude * amplitude;
    }
    const rms = Math.sqrt(sum / dataArray.length);

    // Convert to dB (relative to full scale)
    // Add offset to match Discord's scale (they measure post-AGC, we measure raw input)
    const db = 20 * Math.log10(Math.max(rms, 0.00001)) - 35;
    return db;
  }

  /**
   * Set noise gate threshold
   */
  setNoiseGateThreshold(threshold) {
    this.noiseGateThreshold = threshold;
    console.log('Noise gate threshold set to:', threshold, 'dB');
  }

  /**
   * Setup analyzer for remote participant audio
   */
  setupRemoteAnalyzer(remoteStream, userId) {
    try {
      // Create audio context if not exists
      if (!this.audioContext) {
        this.audioContext = new (window.AudioContext || window.webkitAudioContext)();
      }

      // Create source from remote stream
      const source = this.audioContext.createMediaStreamSource(remoteStream);

      // Create analyzer for level detection
      const analyzer = this.audioContext.createAnalyser();
      analyzer.fftSize = 512;
      analyzer.smoothingTimeConstant = 0.1; // Low value for fast response

      // Connect source to analyzer (don't connect to destination, just analyze)
      source.connect(analyzer);

      // Store analyzer for this user
      this.remoteAnalyzers.set(userId, analyzer);

      console.log(`Setup remote analyzer for user: ${userId}`);
    } catch (error) {
      console.error('Error setting up remote analyzer:', error);
    }
  }

  /**
   * Setup WebRTC peer connection
   */
  async setupPeerConnection() {
    console.log('Setting up peer connection...');

    // Create peer connection
    this.peerConnection = new RTCPeerConnection({
      iceServers: [], // No STUN/TURN for LAN
    });

    console.log('Peer connection created');

    // Add local tracks to peer connection
    if (this.localStream) {
      this.localStream.getTracks().forEach((track) => {
        console.log('Adding track:', track.kind, track.label);
        this.peerConnection.addTrack(track, this.localStream);
      });
    }

    // Handle ICE candidates
    this.peerConnection.onicecandidate = (event) => {
      if (event.candidate) {
        console.log('Sending ICE candidate');
        this.sendMessage({
          type: 'ice-candidate',
          candidate: event.candidate.toJSON(),
        });
      }
    };

    // Handle incoming tracks (other participants' audio)
    this.peerConnection.ontrack = (event) => {
      console.log('━━━ RECEIVED REMOTE TRACK ━━━');
      console.log('Track ID:', event.track.id);
      console.log('Track kind:', event.track.kind);
      console.log('Track label:', event.track.label);
      console.log('Track enabled:', event.track.enabled);
      console.log('Track muted:', event.track.muted);
      console.log('Track readyState:', event.track.readyState);
      console.log('Streams:', event.streams.length);
      console.log('Transceiver:', event.transceiver?.direction);

      const [remoteStream] = event.streams;

      // Extract user ID from stream ID (format: stream-user-xxx)
      const streamId = remoteStream.id;
      const userIdMatch = streamId.match(/stream-(user-[a-z0-9]+)/);
      const userId = userIdMatch ? userIdMatch[1] : null;

      // Create audio element to play the remote stream
      const audio = new Audio();
      audio.srcObject = remoteStream;
      audio.autoplay = true;
      audio.volume = 1.0; // Ensure full volume

      console.log('Created audio element for track:', event.track.id);

      audio.play()
        .then(() => {
          console.log('✓ Audio playing for track:', event.track.id);
        })
        .catch(err => {
          console.error('✗ Failed to play audio for track:', event.track.id, err);
        });

      // Setup analyzer for this remote stream
      if (userId) {
        this.setupRemoteAnalyzer(remoteStream, userId);
      }

      // Store the stream
      const trackId = event.track.id;
      this.remoteStreams.set(trackId, { stream: remoteStream, audio, userId });

      console.log('Total remote streams now:', this.remoteStreams.size);
      console.log('━━━━━━━━━━━━━━━━━━━━━━━━━━');
    };

    // Connection state changes
    this.peerConnection.onconnectionstatechange = () => {
      console.log('Connection state:', this.peerConnection.connectionState);
      if (this.peerConnection.connectionState === 'failed') {
        this.emit('error', { message: 'Peer connection failed' });
      }
    };

    // ICE connection state changes
    this.peerConnection.oniceconnectionstatechange = () => {
      console.log('ICE connection state:', this.peerConnection.iceConnectionState);
    };
  }

  /**
   * Handle signaling messages from server
   */
  async handleSignalingMessage(message) {
    console.log('Received message:', message.type);

    try {
      switch (message.type) {
        case 'joined-room':
          console.log('Successfully joined room:', message.roomId);
          // Add ourselves to the participants list
          this.participants.set(this.config.userId, {
            userId: this.config.userId,
            username: this.config.username,
            isLocal: true,
          });
          this.emit('joined-room', { roomId: message.roomId });

          // Create and send WebRTC offer
          await this.createOffer();
          break;

        case 'offer':
          // Server is sending us an offer (renegotiation - new participant joined)
          if (this.peerConnection) {
            console.log('━━━ RENEGOTIATION (Server Offer) ━━━');
            console.log('Current signaling state:', this.peerConnection.signalingState);
            console.log('Current connection state:', this.peerConnection.connectionState);

            await this.peerConnection.setRemoteDescription({
              type: 'offer',
              sdp: message.sdp,
            });
            console.log('✓ Set remote description from server offer');
            console.log('New signaling state:', this.peerConnection.signalingState);

            // Create and send answer
            const answer = await this.peerConnection.createAnswer();
            await this.peerConnection.setLocalDescription(answer);

            this.sendMessage({
              type: 'answer',
              sdp: answer.sdp,
            });
            console.log('✓ Sent answer for renegotiation');
            console.log('Final signaling state:', this.peerConnection.signalingState);
            console.log('━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━');
          }
          break;

        case 'answer':
          if (this.peerConnection) {
            await this.peerConnection.setRemoteDescription({
              type: 'answer',
              sdp: message.sdp,
            });
            console.log('Set remote description (answer)');
          }
          break;

        case 'ice-candidate':
          if (message.candidate && this.peerConnection) {
            await this.peerConnection.addIceCandidate(
              new RTCIceCandidate(message.candidate)
            );
            console.log('Added ICE candidate');
          }
          break;

        case 'participant-joined':
          console.log('Participant joined:', message.username);
          this.participants.set(message.userId, {
            userId: message.userId,
            username: message.username,
            isLocal: false,
          });
          this.emit('user-joined', {
            userId: message.userId,
            username: message.username,
          });
          break;

        case 'participant-left':
          console.log('Participant left:', message.username);
          this.participants.delete(message.userId);
          this.emit('user-left', {
            userId: message.userId,
            username: message.username,
            reason: message.reason || 'unknown',
          });
          break;

        case 'participant-speaking':
          // Update speaking state for remote participant
          console.log(`Remote speaking state: ${message.isSpeaking} for userId: ${message.userId}, username: ${message.username}`);
          this.speakingStates.set(message.userId, message.isSpeaking);
          this.emit('participant-speaking', {
            userId: message.userId,
            username: message.username,
            speaking: message.isSpeaking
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
    } catch (error) {
      console.error('Error handling message:', error);
      this.emit('error', { message: error.message });
    }
  }

  /**
   * Create and send WebRTC offer
   */
  async createOffer() {
    console.log('createOffer() called');

    if (!this.peerConnection) {
      console.error('Peer connection not initialized!');
      throw new Error('Peer connection not initialized');
    }

    console.log('Peer connection state:', this.peerConnection.connectionState);
    console.log('Signaling state:', this.peerConnection.signalingState);

    try {
      console.log('Creating offer...');
      const offer = await this.peerConnection.createOffer({
        offerToReceiveAudio: true,
        offerToReceiveVideo: false,
      });

      console.log('Offer created:', offer.type);

      console.log('Setting local description...');
      await this.peerConnection.setLocalDescription(offer);
      console.log('Local description set');

      const message = {
        type: 'offer',
        sdp: offer.sdp,
        roomId: this.config.roomId,
      };

      console.log('Sending offer message:', message);
      this.sendMessage(message);

      console.log('✓ WebRTC offer sent successfully');
    } catch (error) {
      console.error('Error creating/sending offer:', error);
      throw error;
    }
  }

  /**
   * Mute/unmute local audio
   */
  setMuted(muted) {
    this.isMuted = muted;
    if (this.localGainNode) {
      // Use gain node to mute
      this.localGainNode.gain.value = muted ? 0.0 : 1.0;
    } else if (this.localStream) {
      // Fallback to track enable/disable
      this.localStream.getAudioTracks().forEach((track) => {
        track.enabled = !muted;
      });
    }
  }

  /**
   * Disconnect from voice server
   */
  disconnect() {
    if (this.ws) {
      this.ws.close();
    }
    this.cleanup();
  }

  /**
   * Send speaking status to server
   */
  sendSpeakingStatus(isSpeaking) {
    this.sendMessage({
      type: 'speaking-status',
      isSpeaking: isSpeaking
    });
  }

  /**
   * Cleanup resources
   */
  cleanup() {
    // Stop audio level monitoring
    if (this.analyzerInterval) {
      clearInterval(this.analyzerInterval);
      this.analyzerInterval = null;
    }

    // Clear gate close timer
    if (this.gateCloseTimer) {
      clearTimeout(this.gateCloseTimer);
      this.gateCloseTimer = null;
    }

    // Clear speaking stop timer
    if (this.speakingStopTimer) {
      clearTimeout(this.speakingStopTimer);
      this.speakingStopTimer = null;
    }

    // Stop local tracks
    if (this.localStream) {
      this.localStream.getTracks().forEach((track) => track.stop());
      this.localStream = null;
    }

    // Close peer connection
    if (this.peerConnection) {
      this.peerConnection.close();
      this.peerConnection = null;
    }

    // Stop audio context
    if (this.audioContext) {
      this.audioContext.close();
      this.audioContext = null;
    }

    // Close all remote audio elements
    this.remoteStreams.forEach(({ audio }) => {
      if (audio) {
        audio.pause();
        audio.srcObject = null;
      }
    });
    this.remoteStreams.clear();

    // Clear analyzers
    this.remoteAnalyzers.clear();
    this.localAnalyzer = null;
    this.localGainNode = null;

    // Clear speaking states
    this.speakingStates.clear();

    // Clear participants
    this.participants.clear();
  }

  /**
   * Get list of participants
   */
  getParticipants() {
    return Array.from(this.participants.values());
  }

  /**
   * Send message to server
   */
  sendMessage(message) {
    if (this.ws && this.ws.readyState === WebSocket.OPEN) {
      console.log('→ Sending message:', message.type);
      this.ws.send(JSON.stringify(message));
    } else {
      console.error('WebSocket not open, cannot send message. State:', this.ws?.readyState);
      console.error('Message that failed to send:', message);
    }
  }

  /**
   * Event emitter
   */
  emit(event, data) {
    if (this.listeners[event]) {
      this.listeners[event].forEach((callback) => {
        try {
          callback(data);
        } catch (error) {
          console.error('Error in event listener:', error);
        }
      });
    }
  }

  on(event, callback) {
    if (!this.listeners[event]) {
      this.listeners[event] = [];
    }
    this.listeners[event].push(callback);
  }

  off(event, callback) {
    if (this.listeners[event]) {
      this.listeners[event] = this.listeners[event].filter(
        (cb) => cb !== callback
      );
    }
  }

  /**
   * Generate a test JWT token (for testing only!)
   * In production, tokens should be generated by the backend
   */
  generateTestToken() {
    const header = {
      alg: 'HS256',
      typ: 'JWT',
    };

    const payload = {
      userId: this.config.userId,
      roomId: this.config.roomId,
      username: this.config.username,
      exp: Math.floor(Date.now() / 1000) + 3600, // 1 hour
    };

    // Base64 encode (note: this is NOT secure, for testing only)
    const base64Header = btoa(JSON.stringify(header));
    const base64Payload = btoa(JSON.stringify(payload));

    // For testing, we'll use a simple token without proper HMAC signature
    // The server must be configured to accept this or you need to provide a real token
    const token = `${base64Header}.${base64Payload}`;

    console.log('Generated test token (use real JWT in production!)');
    return token;
  }
}
