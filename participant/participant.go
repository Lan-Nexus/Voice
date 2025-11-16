package participant

import (
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/pion/webrtc/v3"
)

type Participant struct {
	ID         string
	Username   string
	UserID     string
	RoomID     string
	PeerConn   *webrtc.PeerConnection
	WSConn     *websocket.Conn
	Tracks     []*webrtc.TrackRemote
	JoinedAt   time.Time
	mu         sync.RWMutex
}

func New(id, username, userID, roomID string, wsConn *websocket.Conn) *Participant {
	return &Participant{
		ID:       id,
		Username: username,
		UserID:   userID,
		RoomID:   roomID,
		WSConn:   wsConn,
		Tracks:   make([]*webrtc.TrackRemote, 0),
		JoinedAt: time.Now(),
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
