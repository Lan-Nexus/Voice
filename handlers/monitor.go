package handlers

import (
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/lan-nexus/voice-server/room"
)

var monitorUpgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true // Allow all origins for monitoring
	},
}

type MonitorHandler struct {
	roomManager *room.Manager
	clients     map[*websocket.Conn]bool
	clientsMu   sync.RWMutex
	broadcast   chan MonitorStats
	stopCh      chan struct{}
	startTime   time.Time
}

func NewMonitorHandler(roomManager *room.Manager) *MonitorHandler {
	h := &MonitorHandler{
		roomManager: roomManager,
		clients:     make(map[*websocket.Conn]bool),
		broadcast:   make(chan MonitorStats, 10),
		stopCh:      make(chan struct{}),
		startTime:   time.Now(),
	}
	
	// Start the broadcaster goroutine
	go h.broadcaster()
	
	// Start the stats updater goroutine
	go h.statsUpdater()
	
	return h
}

type MonitorStats struct {
	TotalRooms        int          `json:"totalRooms"`
	TotalParticipants int          `json:"totalParticipants"`
	Rooms             []RoomStats  `json:"rooms"`
	Timestamp         string       `json:"timestamp"`
	ServerUptimeMs    int64        `json:"serverUptimeMs,omitempty"`
}

type RoomStats struct {
	RoomID          string              `json:"roomId"`
	GameSessionID   string              `json:"gameSessionId"`
	ParticipantCount int                `json:"participantCount"`
	MaxParticipants  int                `json:"maxParticipants"`
	CreatedAt       string              `json:"createdAt"`
	Participants    []ParticipantStats  `json:"participants"`
}

type ParticipantStats struct {
	ID            string  `json:"id"`
	Username      string  `json:"username"`
	UserID        string  `json:"userId"`
	JoinedAt      string  `json:"joinedAt"`
	Duration      string  `json:"duration"`
	HasTracks     bool    `json:"hasTracks"`
	TrackCount    int     `json:"trackCount"`
	IsSpeaking    bool    `json:"isSpeaking"`
	BytesSent     uint64  `json:"bytesSent"`
	BytesReceived uint64  `json:"bytesReceived"`
	UploadKbps    float64 `json:"uploadKbps"`
	DownloadKbps  float64 `json:"downloadKbps"`
}

// GetStats returns monitoring statistics
func (h *MonitorHandler) GetStats(c *gin.Context) {
	stats := h.getStats()
	c.JSON(http.StatusOK, stats)
}

// HandleMonitorWebSocket handles WebSocket connections for real-time monitoring
func (h *MonitorHandler) HandleMonitorWebSocket(c *gin.Context) {
	conn, err := monitorUpgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		log.Printf("Failed to upgrade monitor connection: %v", err)
		return
	}

	// Register new client
	h.clientsMu.Lock()
	h.clients[conn] = true
	h.clientsMu.Unlock()

	log.Printf("Monitor client connected. Total clients: %d", len(h.clients))

	// Send initial stats immediately with server uptime
	stats := h.getStats()
	stats.ServerUptimeMs = time.Since(h.startTime).Milliseconds()
	if err := conn.WriteJSON(stats); err != nil {
		log.Printf("Error sending initial stats: %v", err)
		h.removeClient(conn)
		return
	}

	// Keep connection alive and handle disconnection
	defer h.removeClient(conn)

	for {
		// Read messages (ping/pong to keep alive)
		_, _, err := conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Printf("Monitor client error: %v", err)
			}
			break
		}
	}
}

func (h *MonitorHandler) removeClient(conn *websocket.Conn) {
	h.clientsMu.Lock()
	delete(h.clients, conn)
	clientCount := len(h.clients)
	h.clientsMu.Unlock()
	
	conn.Close()
	log.Printf("Monitor client disconnected. Remaining clients: %d", clientCount)
}

func (h *MonitorHandler) broadcaster() {
	for {
		select {
		case stats := <-h.broadcast:
			h.clientsMu.RLock()
			for client := range h.clients {
				err := client.WriteJSON(stats)
				if err != nil {
					log.Printf("Error broadcasting to client: %v", err)
					client.Close()
					h.clientsMu.RUnlock()
					h.removeClient(client)
					h.clientsMu.RLock()
				}
			}
			h.clientsMu.RUnlock()
		case <-h.stopCh:
			return
		}
	}
}

func (h *MonitorHandler) statsUpdater() {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()
	
	uptimeCounter := 0

	for {
		select {
		case <-ticker.C:
			h.clientsMu.RLock()
			hasClients := len(h.clients) > 0
			h.clientsMu.RUnlock()

			if hasClients {
				stats := h.getStats()
				
				// Only send uptime every 60 seconds (on the first update and every minute)
				if uptimeCounter == 0 {
					stats.ServerUptimeMs = time.Since(h.startTime).Milliseconds()
				}
				
				uptimeCounter++
				if uptimeCounter >= 60 {
					uptimeCounter = 0
				}
				
				select {
				case h.broadcast <- stats:
				default:
					// Channel full, skip this update
				}
			}
		case <-h.stopCh:
			return
		}
	}
}

func (h *MonitorHandler) getStats() MonitorStats {
	rooms := h.roomManager.ListRooms()
	
	roomStats := make([]RoomStats, 0, len(rooms))
	totalParticipants := 0

	for _, r := range rooms {
		participants := r.GetParticipants()
		totalParticipants += len(participants)

		participantStats := make([]ParticipantStats, 0, len(participants))
		for _, p := range participants {
			duration := time.Since(p.JoinedAt)
			tracks := p.GetTracks()
			isSpeaking, _ := p.GetSpeakingStatus()
			
			// Update and get bandwidth stats
			p.UpdateStats()
			bytesSent, bytesReceived, _ := p.GetBandwidthStats()
			uploadKbps, downloadKbps := p.GetBandwidthRate()
			
			log.Printf("Monitor: Participant %s - speaking: %v, upload: %.2f Kbps, download: %.2f Kbps", 
				p.Username, isSpeaking, uploadKbps, downloadKbps)
			
			participantStats = append(participantStats, ParticipantStats{
				ID:            p.ID,
				Username:      p.Username,
				UserID:        p.UserID,
				JoinedAt:      p.JoinedAt.Format(time.RFC3339),
				Duration:      formatDuration(duration),
				HasTracks:     len(tracks) > 0,
				TrackCount:    len(tracks),
				IsSpeaking:    isSpeaking,
				BytesSent:     bytesSent,
				BytesReceived: bytesReceived,
				UploadKbps:    uploadKbps,
				DownloadKbps:  downloadKbps,
			})
		}

		roomStats = append(roomStats, RoomStats{
			RoomID:          r.ID,
			GameSessionID:   r.GameSessionID,
			ParticipantCount: len(participants),
			MaxParticipants:  r.MaxParticipants,
			CreatedAt:       r.CreatedAt.Format(time.RFC3339),
			Participants:    participantStats,
		})
	}

	return MonitorStats{
		TotalRooms:        len(rooms),
		TotalParticipants: totalParticipants,
		Rooms:             roomStats,
		Timestamp:         time.Now().Format(time.RFC3339),
	}
}

// Stop cleanup
func (h *MonitorHandler) Stop() {
	close(h.stopCh)
	h.clientsMu.Lock()
	for client := range h.clients {
		client.Close()
	}
	h.clients = make(map[*websocket.Conn]bool)
	h.clientsMu.Unlock()
}

// ServeMonitorUI serves the monitoring web interface
func (h *MonitorHandler) ServeMonitorUI(c *gin.Context) {
	c.Header("Content-Type", "text/html; charset=utf-8")
	c.String(http.StatusOK, monitorHTML)
}

func formatDuration(d time.Duration) string {
	d = d.Round(time.Second)
	h := d / time.Hour
	d -= h * time.Hour
	m := d / time.Minute
	d -= m * time.Minute
	s := d / time.Second
	
	if h > 0 {
		return formatTime(int(h), int(m), int(s))
	}
	if m > 0 {
		return formatTimeMinutes(int(m), int(s))
	}
	return formatTimeSeconds(int(s))
}

func formatTime(h, m, s int) string {
	return formatHour(h) + formatMinute(m) + formatSecond(s)
}

func formatTimeMinutes(m, s int) string {
	return formatMinute(m) + formatSecond(s)
}

func formatTimeSeconds(s int) string {
	return formatSecond(s)
}

func formatHour(h int) string {
	if h == 1 {
		return "1h "
	}
	return formatInt(h) + "h "
}

func formatMinute(m int) string {
	if m == 1 {
		return "1m "
	}
	return formatInt(m) + "m "
}

func formatSecond(s int) string {
	if s == 1 {
		return "1s"
	}
	return formatInt(s) + "s"
}

func formatInt(n int) string {
	if n < 10 {
		return "0" + string(rune('0'+n))
	}
	return string(rune('0'+n/10)) + string(rune('0'+n%10))
}

const monitorHTML = `<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Voice Server Monitor</title>
    <style>
        * { margin: 0; padding: 0; box-sizing: border-box; }
        body {
            font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, Oxygen, Ubuntu, Cantarell, sans-serif;
            background: linear-gradient(135deg, #667eea 0%, #764ba2 100%);
            min-height: 100vh;
            padding: 20px;
        }
        .container {
            max-width: 1400px;
            margin: 0 auto;
        }
        .header {
            background: white;
            border-radius: 12px;
            padding: 30px;
            margin-bottom: 20px;
            box-shadow: 0 10px 30px rgba(0,0,0,0.1);
        }
        .header h1 {
            color: #333;
            font-size: 32px;
            margin-bottom: 10px;
        }
        .header .subtitle {
            color: #666;
            font-size: 14px;
        }
        .stats-grid {
            display: grid;
            grid-template-columns: repeat(auto-fit, minmax(200px, 1fr));
            gap: 20px;
            margin-bottom: 20px;
        }
        .stat-card {
            background: white;
            border-radius: 12px;
            padding: 25px;
            box-shadow: 0 4px 15px rgba(0,0,0,0.1);
            transition: transform 0.2s;
        }
        .stat-card:hover {
            transform: translateY(-5px);
        }
        .stat-card .label {
            color: #888;
            font-size: 13px;
            text-transform: uppercase;
            letter-spacing: 1px;
            margin-bottom: 10px;
        }
        .stat-card .value {
            color: #667eea;
            font-size: 36px;
            font-weight: bold;
        }
        .rooms-container {
            display: grid;
            gap: 20px;
        }
        .room-card {
            background: white;
            border-radius: 12px;
            padding: 25px;
            box-shadow: 0 4px 15px rgba(0,0,0,0.1);
        }
        .room-header {
            display: flex;
            justify-content: space-between;
            align-items: center;
            margin-bottom: 20px;
            padding-bottom: 15px;
            border-bottom: 2px solid #f0f0f0;
        }
        .room-id {
            font-size: 20px;
            font-weight: bold;
            color: #333;
        }
        .room-badge {
            background: #667eea;
            color: white;
            padding: 6px 15px;
            border-radius: 20px;
            font-size: 13px;
            font-weight: 600;
        }
        .room-info {
            display: grid;
            grid-template-columns: repeat(auto-fit, minmax(200px, 1fr));
            gap: 15px;
            margin-bottom: 20px;
        }
        .room-info-item {
            color: #666;
            font-size: 14px;
        }
        .room-info-item strong {
            color: #333;
            font-weight: 600;
        }
        .participants-title {
            font-size: 16px;
            font-weight: 600;
            color: #333;
            margin-bottom: 15px;
        }
        .participant {
            background: #f8f9ff;
            border-radius: 8px;
            padding: 15px;
            margin-bottom: 10px;
            display: grid;
            grid-template-columns: 1fr auto;
            gap: 15px;
            align-items: center;
        }
        .participant-info {
            display: flex;
            flex-direction: column;
            gap: 5px;
        }
        .participant-name {
            font-weight: 600;
            color: #333;
            font-size: 15px;
            display: flex;
            align-items: center;
            gap: 8px;
        }
        .speaking-indicator {
            font-size: 14px;
            animation: pulse 1s ease-in-out infinite;
        }
        @keyframes pulse {
            0%, 100% { opacity: 1; transform: scale(1); }
            50% { opacity: 0.6; transform: scale(1.1); }
        }
        .participant-details {
            font-size: 13px;
            color: #666;
        }
        .participant-bandwidth {
            font-size: 12px;
            color: #888;
            margin-top: 3px;
            font-family: monospace;
        }
        .participant-status {
            display: flex;
            gap: 10px;
            align-items: center;
        }
        .status-badge {
            padding: 4px 10px;
            border-radius: 12px;
            font-size: 12px;
            font-weight: 600;
        }
        .status-talking {
            background: #10b981;
            color: white;
        }
        .status-connected {
            background: #f59e0b;
            color: white;
        }
        .status-silent {
            background: #e5e7eb;
            color: #6b7280;
        }
        .kick-btn {
            background: #ef4444;
            color: white;
            border: none;
            padding: 8px 16px;
            border-radius: 6px;
            font-size: 13px;
            font-weight: 600;
            cursor: pointer;
            transition: background 0.2s;
        }
        .kick-btn:hover {
            background: #dc2626;
        }
        .kick-btn:active {
            transform: scale(0.95);
        }
        .empty-state {
            text-align: center;
            padding: 60px 20px;
            color: #999;
        }
        .empty-state svg {
            width: 80px;
            height: 80px;
            margin-bottom: 20px;
            opacity: 0.3;
        }
        .loading {
            text-align: center;
            padding: 40px;
            color: white;
            font-size: 18px;
        }
        .error {
            background: #fee;
            color: #c33;
            padding: 15px;
            border-radius: 8px;
            margin-bottom: 20px;
        }
        @keyframes pulse {
            0%, 100% { opacity: 1; }
            50% { opacity: 0.5; }
        }
        .pulse {
            animation: pulse 2s cubic-bezier(0.4, 0, 0.6, 1) infinite;
        }
    </style>
</head>
<body>
    <div class="container">
        <div class="header">
            <h1>🎙️ Voice Server Monitor</h1>
            <div class="subtitle">Real-time monitoring dashboard | Last update: <span id="lastUpdate">-</span></div>
        </div>

        <div class="stats-grid">
            <div class="stat-card">
                <div class="label">Total Rooms</div>
                <div class="value" id="totalRooms">0</div>
            </div>
            <div class="stat-card">
                <div class="label">Total Participants</div>
                <div class="value" id="totalParticipants">0</div>
            </div>
            <div class="stat-card">
                <div class="label">Server Uptime</div>
                <div class="value" id="uptime" style="font-size: 24px;">-</div>
            </div>
        </div>

        <div id="error" class="error" style="display: none;"></div>
        <div id="roomsContainer" class="rooms-container"></div>
    </div>

    <script>
        let serverStartTime = null;
        let localStartOffset = 0;
        let ws = null;
        let reconnectTimer = null;

        function updateUptime() {
            if (serverStartTime === null) {
                document.getElementById('uptime').textContent = '-';
                return;
            }
            
            // Calculate elapsed time from server start
            const elapsed = Math.floor((Date.now() - serverStartTime + localStartOffset) / 1000);
            const hours = Math.floor(elapsed / 3600);
            const minutes = Math.floor((elapsed % 3600) / 60);
            const seconds = elapsed % 60;
            
            let uptime = '';
            if (hours > 0) uptime += hours + 'h ';
            if (minutes > 0) uptime += minutes + 'm ';
            uptime += seconds + 's';
            
            document.getElementById('uptime').textContent = uptime;
        }

        function connectWebSocket() {
            const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
            const wsUrl = protocol + '//' + window.location.host + '/api/monitor/ws';
            
            console.log('Connecting to WebSocket:', wsUrl);
            ws = new WebSocket(wsUrl);

            ws.onopen = () => {
                console.log('WebSocket connected');
                document.getElementById('error').style.display = 'none';
                if (reconnectTimer) {
                    clearTimeout(reconnectTimer);
                    reconnectTimer = null;
                }
            };

            ws.onmessage = (event) => {
                try {
                    const data = JSON.parse(event.data);
                    
                    // Update server uptime if provided (sent every 60 seconds)
                    if (data.serverUptimeMs) {
                        serverStartTime = Date.now() - data.serverUptimeMs;
                        localStartOffset = 0;
                    }
                    
                    updateUI(data);
                } catch (error) {
                    console.error('Error parsing WebSocket message:', error);
                }
            };

            ws.onerror = (error) => {
                console.error('WebSocket error:', error);
                document.getElementById('error').textContent = 'Connection error - attempting to reconnect...';
                document.getElementById('error').style.display = 'block';
            };

            ws.onclose = () => {
                console.log('WebSocket disconnected');
                document.getElementById('error').textContent = 'Disconnected - reconnecting...';
                document.getElementById('error').style.display = 'block';
                
                // Attempt to reconnect after 2 seconds
                reconnectTimer = setTimeout(() => {
                    connectWebSocket();
                }, 2000);
            };
        }

        function updateUI(data) {
            document.getElementById('totalRooms').textContent = data.totalRooms;
            document.getElementById('totalParticipants').textContent = data.totalParticipants;
            
            const updateTime = new Date(data.timestamp);
            document.getElementById('lastUpdate').textContent = updateTime.toLocaleTimeString();

            const container = document.getElementById('roomsContainer');
            
            if (data.rooms.length === 0) {
                container.innerHTML = '<div class="room-card empty-state"><h2>No Active Rooms</h2><p>Rooms will appear here when participants connect</p></div>';
                return;
            }

            // Sort rooms alphabetically by roomId
            const sortedRooms = [...data.rooms].sort((a, b) => a.roomId.localeCompare(b.roomId));

            container.innerHTML = sortedRooms.map(room => ` + "`" + `
                <div class="room-card">
                    <div class="room-header">
                        <div class="room-id">Room: ` + "${escapeHtml(room.roomId)}" + `</div>
                        <div class="room-badge">` + "${room.participantCount}/${room.maxParticipants}" + ` participants</div>
                    </div>
                    <div class="room-info">
                        <div class="room-info-item"><strong>Game Session:</strong> ` + "${escapeHtml(room.gameSessionId)}" + `</div>
                        <div class="room-info-item"><strong>Created:</strong> ` + "${formatTime(room.createdAt)}" + `</div>
                    </div>
                    ` + "${room.participants.length > 0 ? `" + `
                        <div class="participants-title">👥 Participants</div>
                        ` + "${room.participants.map(p => `" + `
                            <div class="participant">
                                <div class="participant-info">
                                    <div class="participant-name">
                                        ${escapeHtml(p.username)}
                                        ${p.isSpeaking ? '<span class="speaking-indicator">🎤</span>' : ''}
                                    </div>
                                    <div class="participant-details">
                                        ID: ${escapeHtml(p.userId)} | Connected: ${p.duration}
                                    </div>
                                    <div class="participant-bandwidth">
                                        ↑ ${formatBandwidth(p.uploadKbps)} | ↓ ${formatBandwidth(p.downloadKbps)}
                                    </div>
                                </div>
                                <div class="participant-status">
                                    <button class="kick-btn" onclick="kickParticipant('${escapeHtml(room.roomId)}', '${escapeHtml(p.id)}', '${escapeHtml(p.username)}')">🚫 Kick</button>
                                </div>
                            </div>
                        ` + "`).join('')}" + `
                    ` + "` : '<p style=\"color: #999; text-align: center; padding: 20px;\">No participants yet</p>'}" + `
                </div>
            ` + "`).join('');" + `
        }

        function formatBandwidth(kbps) {
            if (kbps < 1) return '0 Kbps';
            if (kbps < 1000) return kbps.toFixed(1) + ' Kbps';
            return (kbps / 1000).toFixed(2) + ' Mbps';
        }

        function escapeHtml(text) {
            const div = document.createElement('div');
            div.textContent = text;
            return div.innerHTML;
        }

        function formatTime(isoString) {
            const date = new Date(isoString);
            return date.toLocaleString();
        }

        async function kickParticipant(roomId, participantId, username) {
            if (!confirm('Are you sure you want to kick ' + username + '?')) {
                return;
            }

            try {
                const response = await fetch('/api/rooms/' + roomId + '/participants/' + participantId, {
                    method: 'DELETE'
                });

                if (response.ok) {
                    console.log('Kicked participant ' + username + ' (' + participantId + ')');
                } else {
                    const error = await response.json();
                    alert('Failed to kick participant: ' + (error.error || 'Unknown error'));
                }
            } catch (error) {
                console.error('Error kicking participant:', error);
                alert('Failed to kick participant: Network error');
            }
        }

        // Connect to WebSocket and update uptime
        connectWebSocket();
        setInterval(updateUptime, 1000); // Update uptime every second
    </script>
</body>
</html>`
