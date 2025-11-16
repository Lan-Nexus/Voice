package room

import (
	"errors"
	"sync"
)

var (
	ErrRoomNotFound     = errors.New("room not found")
	ErrRoomAlreadyExists = errors.New("room already exists")
)

type Manager struct {
	rooms map[string]*Room
	mu    sync.RWMutex
}

func NewManager() *Manager {
	return &Manager{
		rooms: make(map[string]*Room),
	}
}

func (m *Manager) CreateRoom(id, gameSessionID string, maxParticipants int, callbackURL string) (*Room, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.rooms[id]; exists {
		return nil, ErrRoomAlreadyExists
	}

	room := New(id, gameSessionID, maxParticipants, callbackURL)
	m.rooms[id] = room
	return room, nil
}

func (m *Manager) GetRoom(id string) (*Room, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	room, exists := m.rooms[id]
	if !exists {
		return nil, ErrRoomNotFound
	}
	return room, nil
}

func (m *Manager) DeleteRoom(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	room, exists := m.rooms[id]
	if !exists {
		return ErrRoomNotFound
	}

	room.Close()
	delete(m.rooms, id)
	return nil
}

func (m *Manager) ListRooms() []*Room {
	m.mu.RLock()
	defer m.mu.RUnlock()

	rooms := make([]*Room, 0, len(m.rooms))
	for _, room := range m.rooms {
		rooms = append(rooms, room)
	}
	return rooms
}

func (m *Manager) RoomExists(id string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	_, exists := m.rooms[id]
	return exists
}
