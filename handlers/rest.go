package handlers

import (
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/lan-nexus/voice-server/callbacks"
	"github.com/lan-nexus/voice-server/config"
	"github.com/lan-nexus/voice-server/room"
)

type RESTHandler struct {
	roomManager *room.Manager
	notifier    *callbacks.Notifier
	config      *config.Config
}

func NewRESTHandler(roomManager *room.Manager, notifier *callbacks.Notifier, cfg *config.Config) *RESTHandler {
	return &RESTHandler{
		roomManager: roomManager,
		notifier:    notifier,
		config:      cfg,
	}
}

type CreateRoomRequest struct {
	RoomID          string `json:"roomId" binding:"required"`
	GameSessionID   string `json:"gameSessionId" binding:"required"`
	MaxParticipants int    `json:"maxParticipants"`
	CallbackURL     string `json:"callbackUrl" binding:"required"`
}

type CreateRoomResponse struct {
	RoomID string `json:"roomId"`
	Status string `json:"status"`
}

type ParticipantInfo struct {
	UserID   string `json:"userId"`
	Username string `json:"username"`
	JoinedAt string `json:"joinedAt"`
}

type GetParticipantsResponse struct {
	Participants []ParticipantInfo `json:"participants"`
}

// CreateRoom handles POST /api/rooms
func (h *RESTHandler) CreateRoom(c *gin.Context) {
	var req CreateRoomRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Use default max participants if not specified
	maxParticipants := req.MaxParticipants
	if maxParticipants == 0 {
		maxParticipants = h.config.Rooms.MaxParticipants
	}

	createdRoom, err := h.roomManager.CreateRoom(req.RoomID, req.GameSessionID, maxParticipants, req.CallbackURL)
	if err != nil {
		if err == room.ErrRoomAlreadyExists {
			c.JSON(http.StatusConflict, gin.H{"error": "room already exists"})
			return
		}
		log.Printf("Failed to create room: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create room"})
		return
	}

	log.Printf("Created room: %s (game session: %s)", createdRoom.ID, createdRoom.GameSessionID)

	c.JSON(http.StatusCreated, CreateRoomResponse{
		RoomID: createdRoom.ID,
		Status: "active",
	})
}

// GetRoom handles GET /api/rooms/:roomId
func (h *RESTHandler) GetRoom(c *gin.Context) {
	roomID := c.Param("roomId")

	r, err := h.roomManager.GetRoom(roomID)
	if err != nil {
		if err == room.ErrRoomNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "room not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get room"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"roomId":          r.ID,
		"gameSessionId":   r.GameSessionID,
		"maxParticipants": r.MaxParticipants,
		"participantCount": r.ParticipantCount(),
		"createdAt":       r.CreatedAt,
	})
}

// GetParticipants handles GET /api/rooms/:roomId/participants
func (h *RESTHandler) GetParticipants(c *gin.Context) {
	roomID := c.Param("roomId")

	r, err := h.roomManager.GetRoom(roomID)
	if err != nil {
		if err == room.ErrRoomNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "room not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get room"})
		return
	}

	participants := r.GetParticipants()
	participantInfos := make([]ParticipantInfo, len(participants))

	for i, p := range participants {
		participantInfos[i] = ParticipantInfo{
			UserID:   p.UserID,
			Username: p.Username,
			JoinedAt: p.JoinedAt.Format("2006-01-02T15:04:05Z07:00"),
		}
	}

	c.JSON(http.StatusOK, GetParticipantsResponse{
		Participants: participantInfos,
	})
}

// DeleteRoom handles DELETE /api/rooms/:roomId
func (h *RESTHandler) DeleteRoom(c *gin.Context) {
	roomID := c.Param("roomId")

	if err := h.roomManager.DeleteRoom(roomID); err != nil {
		if err == room.ErrRoomNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "room not found"})
			return
		}
		log.Printf("Failed to delete room: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete room"})
		return
	}

	log.Printf("Deleted room: %s", roomID)

	c.Status(http.StatusNoContent)
}

// ListRooms handles GET /api/rooms
func (h *RESTHandler) ListRooms(c *gin.Context) {
	rooms := h.roomManager.ListRooms()

	roomInfos := make([]gin.H, len(rooms))
	for i, r := range rooms {
		roomInfos[i] = gin.H{
			"roomId":          r.ID,
			"gameSessionId":   r.GameSessionID,
			"maxParticipants": r.MaxParticipants,
			"participantCount": r.ParticipantCount(),
			"createdAt":       r.CreatedAt,
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"rooms": roomInfos,
	})
}

// HealthCheck handles GET /health
func (h *RESTHandler) HealthCheck(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status": "healthy",
		"rooms":  len(h.roomManager.ListRooms()),
	})
}

// KickParticipant handles DELETE /api/rooms/:roomId/participants/:participantId
func (h *RESTHandler) KickParticipant(c *gin.Context) {
	roomID := c.Param("roomId")
	participantID := c.Param("participantId")

	r, err := h.roomManager.GetRoom(roomID)
	if err != nil {
		if err == room.ErrRoomNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "room not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get room"})
		return
	}

	p, exists := r.GetParticipant(participantID)
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "participant not found"})
		return
	}

	// Close participant connection
	if err := p.Close(); err != nil {
		log.Printf("Error closing participant connection: %v", err)
	}

	// Remove from room
	r.RemoveParticipant(participantID)

	log.Printf("Kicked participant %s (%s) from room %s", p.Username, participantID, roomID)

	c.JSON(http.StatusOK, gin.H{
		"status":  "kicked",
		"message": "participant removed from room",
	})
}
