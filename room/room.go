package room

import (
	"errors"
	"sync"
	"time"

	"github.com/lan-nexus/voice-server/participant"
)

var (
	ErrRoomFull        = errors.New("room is full")
	ErrParticipantExists = errors.New("participant already in room")
)

type Room struct {
	ID              string
	GameSessionID   string
	MaxParticipants int
	CallbackURL     string
	CreatedAt       time.Time
	participants    map[string]*participant.Participant
	mu              sync.RWMutex
}

func New(id, gameSessionID string, maxParticipants int, callbackURL string) *Room {
	return &Room{
		ID:              id,
		GameSessionID:   gameSessionID,
		MaxParticipants: maxParticipants,
		CallbackURL:     callbackURL,
		CreatedAt:       time.Now(),
		participants:    make(map[string]*participant.Participant),
	}
}

func (r *Room) AddParticipant(p *participant.Participant) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if len(r.participants) >= r.MaxParticipants {
		return ErrRoomFull
	}

	if _, exists := r.participants[p.ID]; exists {
		return ErrParticipantExists
	}

	r.participants[p.ID] = p
	return nil
}

func (r *Room) RemoveParticipant(participantID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.participants, participantID)
}

func (r *Room) GetParticipant(participantID string) (*participant.Participant, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, exists := r.participants[participantID]
	return p, exists
}

func (r *Room) GetParticipants() []*participant.Participant {
	r.mu.RLock()
	defer r.mu.RUnlock()

	participants := make([]*participant.Participant, 0, len(r.participants))
	for _, p := range r.participants {
		participants = append(participants, p)
	}
	return participants
}

func (r *Room) ParticipantCount() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.participants)
}

func (r *Room) IsEmpty() bool {
	return r.ParticipantCount() == 0
}

func (r *Room) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, p := range r.participants {
		p.Close()
	}
	r.participants = make(map[string]*participant.Participant)
}
