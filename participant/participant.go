package participant

import (
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/pion/webrtc/v3"
)

type Participant struct {
	ID                string
	Username          string
	UserID            string
	RoomID            string
	PeerConn          *webrtc.PeerConnection
	WSConn            *websocket.Conn
	Tracks            []*webrtc.TrackRemote
	JoinedAt          time.Time
	IsSpeaking        bool
	LastSpoke         time.Time
	BytesSent         uint64
	BytesReceived     uint64
	LastBytesSent     uint64
	LastBytesReceived uint64
	LastStatsTime     time.Time
	mu                sync.RWMutex
}

func New(id, username, userID, roomID string, wsConn *websocket.Conn) *Participant {
	return &Participant{
		ID:            id,
		Username:      username,
		UserID:        userID,
		RoomID:        roomID,
		WSConn:        wsConn,
		Tracks:        make([]*webrtc.TrackRemote, 0),
		JoinedAt:      time.Now(),
		LastStatsTime: time.Now(),
	}
}

func (p *Participant) AddTrack(track *webrtc.TrackRemote) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.Tracks = append(p.Tracks, track)
}

func (p *Participant) GetTracks() []*webrtc.TrackRemote {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.Tracks
}

func (p *Participant) SetPeerConnection(pc *webrtc.PeerConnection) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.PeerConn = pc
}

func (p *Participant) GetPeerConnection() *webrtc.PeerConnection {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.PeerConn
}

func (p *Participant) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.PeerConn != nil {
		if err := p.PeerConn.Close(); err != nil {
			return err
		}
	}

	if p.WSConn != nil {
		if err := p.WSConn.Close(); err != nil {
			return err
		}
	}

	return nil
}

func (p *Participant) SetSpeaking(speaking bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.IsSpeaking = speaking
	if speaking {
		p.LastSpoke = time.Now()
	}
}

func (p *Participant) GetSpeakingStatus() (isSpeaking bool, lastSpoke time.Time) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.IsSpeaking, p.LastSpoke
}

func (p *Participant) UpdateStats() (bytesSent, bytesReceived uint64, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.PeerConn == nil {
		return 0, 0, nil
	}

	statsReport := p.PeerConn.GetStats()
	var totalSent, totalReceived uint64

	// StatsReport is a map[string]webrtc.Stats
	for _, stat := range statsReport {
		switch s := stat.(type) {
		case webrtc.TransportStats:
			totalSent += s.BytesSent
			totalReceived += s.BytesReceived
		case webrtc.OutboundRTPStreamStats:
			totalSent += s.BytesSent
		case webrtc.InboundRTPStreamStats:
			totalReceived += s.BytesReceived
		case webrtc.ICECandidatePairStats:
			if s.BytesSent > 0 || s.BytesReceived > 0 {
				totalSent += s.BytesSent
				totalReceived += s.BytesReceived
			}
		}
	}

	// Store previous values for delta calculation
	p.LastBytesSent = p.BytesSent
	p.LastBytesReceived = p.BytesReceived
	
	// Update current values
	p.BytesSent = totalSent
	p.BytesReceived = totalReceived
	
	// Update timestamp AFTER we've stored previous values
	// Note: Don't update LastStatsTime here - it should only be updated
	// after GetBandwidthRate() has been called to calculate the rate
	// based on the time since the last update

	return totalSent, totalReceived, nil
}

func (p *Participant) GetBandwidthStats() (bytesSent, bytesReceived uint64, lastUpdate time.Time) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.BytesSent, p.BytesReceived, p.LastStatsTime
}

func (p *Participant) GetBandwidthRate() (uploadKbps, downloadKbps float64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	
	// Calculate time since last update
	now := time.Now()
	timeDelta := now.Sub(p.LastStatsTime).Seconds()
	
	// Need valid time delta
	if timeDelta <= 0 || timeDelta > 5 {
		return 0, 0
	}
	
	// Calculate bytes transferred since last update
	bytesSentDelta := int64(p.BytesSent) - int64(p.LastBytesSent)
	bytesReceivedDelta := int64(p.BytesReceived) - int64(p.LastBytesReceived)
	
	// Prevent negative deltas
	if bytesSentDelta < 0 {
		bytesSentDelta = 0
	}
	if bytesReceivedDelta < 0 {
		bytesReceivedDelta = 0
	}
	
	// Convert to Kbps: (bytes * 8 bits/byte) / 1000 / seconds
	uploadKbps = float64(bytesSentDelta) * 8 / 1000 / timeDelta
	downloadKbps = float64(bytesReceivedDelta) * 8 / 1000 / timeDelta
	
	// Update the last stats time after calculation
	p.LastStatsTime = now
	
	return uploadKbps, downloadKbps
}
