package handlers

import (
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/lan-nexus/voice-server/auth"
	"github.com/lan-nexus/voice-server/callbacks"
	"github.com/lan-nexus/voice-server/participant"
	"github.com/lan-nexus/voice-server/room"
	"github.com/pion/webrtc/v3"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true // Allow all origins for LAN
	},
}

type SignalingHandler struct {
	roomManager  *room.Manager
	jwtValidator *auth.JWTValidator
	notifier     *callbacks.Notifier
	webrtcAPI    *webrtc.API
	// Map to track local forwarding tracks per participant
	// Key: participantID, Value: map of trackID -> TrackLocal
	forwardingTracks map[string]map[string]*webrtc.TrackLocalStaticRTP
	tracksMu         sync.RWMutex
}

func NewSignalingHandler(roomManager *room.Manager, jwtValidator *auth.JWTValidator, notifier *callbacks.Notifier) *SignalingHandler {
	// Create WebRTC API with media engine
	mediaEngine := &webrtc.MediaEngine{}

	// Register Opus codec
	if err := mediaEngine.RegisterCodec(webrtc.RTPCodecParameters{
		RTPCodecCapability: webrtc.RTPCodecCapability{
			MimeType:     webrtc.MimeTypeOpus,
			ClockRate:    48000,
			Channels:     2,
			SDPFmtpLine:  "minptime=10;useinbandfec=1",
		},
		PayloadType: 111,
	}, webrtc.RTPCodecTypeAudio); err != nil {
		log.Printf("Failed to register Opus codec: %v", err)
	}

	api := webrtc.NewAPI(webrtc.WithMediaEngine(mediaEngine))

	return &SignalingHandler{
		roomManager:      roomManager,
		jwtValidator:     jwtValidator,
		notifier:         notifier,
		webrtcAPI:        api,
		forwardingTracks: make(map[string]map[string]*webrtc.TrackLocalStaticRTP),
	}
}

type SignalingMessage struct {
	Type          string                    `json:"type"`
	RoomID        string                    `json:"roomId,omitempty"`
	SDP           string                    `json:"sdp,omitempty"`
	ParticipantID string                    `json:"participantId,omitempty"`
	Candidate     *webrtc.ICECandidateInit  `json:"candidate,omitempty"`
	UserID        string                    `json:"userId,omitempty"`
	Username      string                    `json:"username,omitempty"`
	Code          string                    `json:"code,omitempty"`
	Message       string                    `json:"message,omitempty"`
	Reason        string                    `json:"reason,omitempty"`
	IsSpeaking    *bool                     `json:"isSpeaking,omitempty"`
}

// HandleSignaling handles WebSocket connections for signaling
func (h *SignalingHandler) HandleSignaling(c *gin.Context) {
	// Get token from query parameter
	token := c.Query("token")
	if token == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "missing token"})
		return
	}

	// Validate JWT
	claims, err := h.jwtValidator.ValidateToken(token)
	if err != nil {
		log.Printf("JWT validation failed: %v", err)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
		return
	}

	// Upgrade to WebSocket
	wsConn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		log.Printf("Failed to upgrade to WebSocket: %v", err)
		return
	}

	log.Printf("WebSocket connection established for user: %s", claims.Username)

	// Create participant
	p := participant.New(claims.UserID, claims.Username, claims.UserID, claims.RoomID, wsConn)

	// Handle the connection
	h.handleConnection(p, claims)
}

func (h *SignalingHandler) handleConnection(p *participant.Participant, claims *auth.Claims) {
	defer func() {
		p.Close()
		log.Printf("Connection closed for user: %s", p.Username)
	}()

	var currentRoom *room.Room
	var mu sync.Mutex

	for {
		var msg SignalingMessage
		if err := p.WSConn.ReadJSON(&msg); err != nil {
			log.Printf("Error reading message from %s: %v", p.Username, err)

			// Clean up if in a room
			mu.Lock()
			if currentRoom != nil {
				currentRoom.RemoveParticipant(p.ID)
				h.notifier.NotifyUserLeft(currentRoom.CallbackURL, currentRoom.ID, p.UserID, "disconnected")

				// Notify other participants
				h.broadcastToRoom(currentRoom, SignalingMessage{
					Type:     "participant-left",
					UserID:   p.UserID,
					Username: p.Username,
					Reason:   "disconnected",
				}, p.ID)

				// Check if room is empty
				if currentRoom.IsEmpty() {
					h.notifier.NotifyRoomEmpty(currentRoom.CallbackURL, currentRoom.ID)
				}
			}
			mu.Unlock()
			break
		}

		log.Printf("Received message type '%s' from %s", msg.Type, p.Username)

		switch msg.Type {
		case "join-room":
			mu.Lock()
			if err := h.handleJoinRoom(p, &msg, &currentRoom); err != nil {
				log.Printf("Error handling join-room: %v", err)
				h.sendError(p, "JOIN_FAILED", err.Error())
			}
			mu.Unlock()

		case "offer":
			if err := h.handleOffer(p, &msg, currentRoom); err != nil {
				log.Printf("Error handling offer: %v", err)
				h.sendError(p, "OFFER_FAILED", err.Error())
			}

		case "answer":
			if err := h.handleAnswer(p, &msg); err != nil {
				log.Printf("Error handling answer: %v", err)
				h.sendError(p, "ANSWER_FAILED", err.Error())
			}

		case "ice-candidate":
			if err := h.handleICECandidate(p, &msg); err != nil {
				log.Printf("Error handling ICE candidate: %v", err)
			}

		case "speaking-status":
			h.handleSpeakingStatus(p, &msg)

		default:
			log.Printf("Unknown message type: %s", msg.Type)
		}
	}
}

func (h *SignalingHandler) handleJoinRoom(p *participant.Participant, msg *SignalingMessage, currentRoom **room.Room) error {
	room, err := h.roomManager.GetRoom(msg.RoomID)
	if err != nil {
		return err
	}

	if err := room.AddParticipant(p); err != nil {
		return err
	}

	*currentRoom = room
	p.RoomID = room.ID

	log.Printf("User %s joined room %s", p.Username, room.ID)

	// Notify backend
	h.notifier.NotifyUserJoined(room.CallbackURL, room.ID, p.UserID, p.Username)

	// Send success response
	h.sendMessage(p, SignalingMessage{
		Type:   "joined-room",
		RoomID: room.ID,
	})

	// Notify other participants
	h.broadcastToRoom(room, SignalingMessage{
		Type:     "participant-joined",
		UserID:   p.UserID,
		Username: p.Username,
	}, p.ID)

	// Send list of existing participants to the new user
	participants := room.GetParticipants()
	for _, existingP := range participants {
		if existingP.ID != p.ID {
			h.sendMessage(p, SignalingMessage{
				Type:     "participant-joined",
				UserID:   existingP.UserID,
				Username: existingP.Username,
			})
		}
	}

	return nil
}

func (h *SignalingHandler) handleOffer(p *participant.Participant, msg *SignalingMessage, currentRoom *room.Room) error {
	if currentRoom == nil {
		return room.ErrRoomNotFound
	}

	// Create peer connection
	peerConnection, err := h.webrtcAPI.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		return err
	}

	p.SetPeerConnection(peerConnection)

	// Handle incoming tracks
	peerConnection.OnTrack(func(track *webrtc.TrackRemote, receiver *webrtc.RTPReceiver) {
		log.Printf("Received track from %s: %s", p.Username, track.Kind())
		p.AddTrack(track)

		// Forward track to all other participants in the room
		go h.forwardTrack(track, currentRoom, p.ID)
	})

	// Handle ICE candidates
	peerConnection.OnICECandidate(func(candidate *webrtc.ICECandidate) {
		if candidate == nil {
			return
		}

		candidateJSON := candidate.ToJSON()
		h.sendMessage(p, SignalingMessage{
			Type:      "ice-candidate",
			Candidate: &candidateJSON,
		})
	})

	// Set remote description (offer)
	if err := peerConnection.SetRemoteDescription(webrtc.SessionDescription{
		Type: webrtc.SDPTypeOffer,
		SDP:  msg.SDP,
	}); err != nil {
		return err
	}

	// Add existing participants' tracks to this new participant
	h.tracksMu.RLock()
	existingParticipants := currentRoom.GetParticipants()
	log.Printf("═══════════════════════════════════════════")
	log.Printf("New participant %s joining room with %d existing participants", p.Username, len(existingParticipants)-1)
	log.Printf("Current forwarding tracks map size: %d", len(h.forwardingTracks))
	for pid := range h.forwardingTracks {
		log.Printf("  - Participant %s has %d tracks", pid, len(h.forwardingTracks[pid]))
	}

	trackCount := 0
	for _, existingP := range existingParticipants {
		if existingP.ID == p.ID {
			continue // Skip self
		}

		log.Printf("Checking participant %s (ID: %s) for tracks...", existingP.Username, existingP.ID)

		// Get tracks for this existing participant
		if trackMap, ok := h.forwardingTracks[existingP.ID]; ok {
			log.Printf("✓ Found %d tracks for existing participant %s", len(trackMap), existingP.Username)
			for trackID, localTrack := range trackMap {
				log.Printf("Adding track %s from %s to %s", trackID, existingP.Username, p.Username)
				sender, err := peerConnection.AddTrack(localTrack)
				if err != nil {
					log.Printf("Error adding existing track %s to new participant %s: %v", trackID, p.Username, err)
					continue
				}

				log.Printf("✓ Successfully added track from %s to %s", existingP.Username, p.Username)
				trackCount++

				// Read RTCP packets for this sender
				go func(s *webrtc.RTPSender, fromUser, toUser string) {
					rtcpBuf := make([]byte, 1500)
					for {
						if _, _, rtcpErr := s.Read(rtcpBuf); rtcpErr != nil {
							return
						}
					}
				}(sender, existingP.Username, p.Username)
			}
		} else {
			log.Printf("✗ No tracks found for participant %s (ID: %s) - OnTrack may not have fired yet!", existingP.Username, existingP.ID)
		}
	}
	h.tracksMu.RUnlock()

	log.Printf("Added %d total tracks to new participant %s", trackCount, p.Username)
	log.Printf("═══════════════════════════════════════════")

	// Create answer
	answer, err := peerConnection.CreateAnswer(nil)
	if err != nil {
		return err
	}

	if err := peerConnection.SetLocalDescription(answer); err != nil {
		return err
	}

	// Send answer back
	h.sendMessage(p, SignalingMessage{
		Type: "answer",
		SDP:  answer.SDP,
	})

	// If we added existing tracks, trigger renegotiation to properly set them up
	if trackCount > 0 {
		go func() {
			// Wait for the initial offer/answer to complete
			time.Sleep(200 * time.Millisecond)

			log.Printf("Starting renegotiation for %s to add %d existing tracks", p.Username, trackCount)

			// Create new offer that includes the existing tracks
			offer, err := peerConnection.CreateOffer(nil)
			if err != nil {
				log.Printf("Error creating renegotiation offer for %s: %v", p.Username, err)
				return
			}

			if err := peerConnection.SetLocalDescription(offer); err != nil {
				log.Printf("Error setting local description for %s: %v", p.Username, err)
				return
			}

			// Send offer to participant
			h.sendMessage(p, SignalingMessage{
				Type: "offer",
				SDP:  offer.SDP,
			})

			log.Printf("✓ Sent renegotiation offer to %s for %d existing tracks", p.Username, trackCount)
		}()
	}

	return nil
}

func (h *SignalingHandler) handleAnswer(p *participant.Participant, msg *SignalingMessage) error {
	pc := p.GetPeerConnection()
	if pc == nil {
		return nil // No peer connection yet
	}

	return pc.SetRemoteDescription(webrtc.SessionDescription{
		Type: webrtc.SDPTypeAnswer,
		SDP:  msg.SDP,
	})
}

func (h *SignalingHandler) handleICECandidate(p *participant.Participant, msg *SignalingMessage) error {
	pc := p.GetPeerConnection()
	if pc == nil {
		return nil // No peer connection yet
	}

	if msg.Candidate != nil {
		return pc.AddICECandidate(*msg.Candidate)
	}

	return nil
}

func (h *SignalingHandler) forwardTrack(track *webrtc.TrackRemote, currentRoom *room.Room, senderID string) {
	log.Printf("Starting track forwarding from participant %s in room %s", senderID, currentRoom.ID)

	// Get all other participants in the room
	participants := currentRoom.GetParticipants()

	// Create a local track to forward to other participants
	// Use unique IDs to avoid SDP duplicate msid errors
	trackID := fmt.Sprintf("track-%s-%s", senderID, track.ID())
	streamID := fmt.Sprintf("stream-%s", senderID)

	localTrack, err := webrtc.NewTrackLocalStaticRTP(track.Codec().RTPCodecCapability, trackID, streamID)
	if err != nil {
		log.Printf("Error creating local track: %v", err)
		return
	}

	// Store the local track in our map for future participants
	h.tracksMu.Lock()
	if h.forwardingTracks[senderID] == nil {
		h.forwardingTracks[senderID] = make(map[string]*webrtc.TrackLocalStaticRTP)
	}
	h.forwardingTracks[senderID][trackID] = localTrack
	h.tracksMu.Unlock()

	log.Printf("Stored forwarding track %s (stream: %s) for participant %s", trackID, streamID, senderID)

	// Cleanup when this function exits
	defer func() {
		h.tracksMu.Lock()
		if trackMap, ok := h.forwardingTracks[senderID]; ok {
			delete(trackMap, trackID)
			if len(trackMap) == 0 {
				delete(h.forwardingTracks, senderID)
			}
		}
		h.tracksMu.Unlock()
		log.Printf("Cleaned up forwarding track %s for participant %s", trackID, senderID)
	}()

	// Add this track to all other participants' peer connections
	for _, p := range participants {
		if p.ID != senderID {
			pc := p.GetPeerConnection()
			if pc != nil {
				sender, err := pc.AddTrack(localTrack)
				if err != nil {
					log.Printf("Error adding track to participant %s: %v", p.Username, err)
					continue
				}

				// Read RTCP packets (for connection quality)
				go func(s *webrtc.RTPSender) {
					rtcpBuf := make([]byte, 1500)
					for {
						if _, _, rtcpErr := s.Read(rtcpBuf); rtcpErr != nil {
							return
						}
					}
				}(sender)

				log.Printf("Added track from %s to %s (signaling state: %s)", senderID, p.Username, pc.SignalingState())

				// Trigger renegotiation - create new offer and send to participant
				go func(participant *participant.Participant, peerConn *webrtc.PeerConnection, fromUser string) {
					// Wait a bit to allow any in-flight negotiations to complete
					// This prevents conflicts when multiple tracks are added quickly
					time.Sleep(100 * time.Millisecond)

					log.Printf("Starting renegotiation for %s (current state: %s)", participant.Username, peerConn.SignalingState())

					offer, err := peerConn.CreateOffer(nil)
					if err != nil {
						log.Printf("Error creating renegotiation offer for %s: %v", participant.Username, err)
						return
					}

					if err := peerConn.SetLocalDescription(offer); err != nil {
						log.Printf("Error setting local description for %s: %v", participant.Username, err)
						return
					}

					// Send offer to participant
					h.sendMessage(participant, SignalingMessage{
						Type: "offer",
						SDP:  offer.SDP,
					})

					log.Printf("✓ Sent renegotiation offer to %s (new track from %s)", participant.Username, fromUser)
				}(p, pc, senderID)
			}
		}
	}

	// Forward RTP packets from sender to all receivers
	for {
		rtp, _, err := track.ReadRTP()
		if err != nil {
			log.Printf("Error reading RTP from %s: %v", senderID, err)
			return
		}

		// Write to local track (which forwards to all participants)
		if err := localTrack.WriteRTP(rtp); err != nil {
			log.Printf("Error writing RTP: %v", err)
			return
		}
	}
}

func (h *SignalingHandler) broadcastToRoom(room *room.Room, msg SignalingMessage, excludeID string) {
	participants := room.GetParticipants()
	for _, p := range participants {
		if p.ID != excludeID {
			h.sendMessage(p, msg)
		}
	}
}

func (h *SignalingHandler) sendMessage(p *participant.Participant, msg SignalingMessage) {
	if err := p.WSConn.WriteJSON(msg); err != nil {
		log.Printf("Error sending message to %s: %v", p.Username, err)
	}
}

func (h *SignalingHandler) sendError(p *participant.Participant, code, message string) {
	h.sendMessage(p, SignalingMessage{
		Type:    "error",
		Code:    code,
		Message: message,
	})
}

func (h *SignalingHandler) handleSpeakingStatus(p *participant.Participant, msg *SignalingMessage) {
	if msg.IsSpeaking != nil {
		log.Printf("Participant %s speaking status: %v", p.Username, *msg.IsSpeaking)
		p.SetSpeaking(*msg.IsSpeaking)
		
		// Get the room this participant is in
		room, err := h.roomManager.GetRoom(p.RoomID)
		if err != nil {
			log.Printf("Error getting room for speaking status broadcast: %v", err)
			return
		}
		
		// Broadcast speaking status to other participants in the room
		h.broadcastToRoom(room, SignalingMessage{
			Type:          "participant-speaking",
			ParticipantID: p.ID,
			UserID:        p.UserID,
			Username:      p.Username,
			IsSpeaking:    msg.IsSpeaking,
		}, p.ID) // Exclude sender
	}
}
