package config

import (
	"fmt"
	"os"
	"strconv"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server    ServerConfig    `yaml:"server"`
	JWT       JWTConfig       `yaml:"jwt"`
	Rooms     RoomsConfig     `yaml:"rooms"`
	WebRTC    WebRTCConfig    `yaml:"webrtc"`
	Callbacks CallbacksConfig `yaml:"callbacks"`
	Logging   LoggingConfig   `yaml:"logging"`
}

type ServerConfig struct {
	Host          string `yaml:"host"`
	Port          int    `yaml:"port"`
	SignalingPort int    `yaml:"signaling_port"`
}

type JWTConfig struct {
	Secret string `yaml:"secret"`
}

type RoomsConfig struct {
	MaxParticipants int `yaml:"max_participants"`
	IdleTimeout     int `yaml:"idle_timeout"`
}

type WebRTCConfig struct {
	ICEServers []string `yaml:"ice_servers"`
}

type CallbacksConfig struct {
	Enabled       bool `yaml:"enabled"`
	RetryAttempts int  `yaml:"retry_attempts"`
	RetryDelay    int  `yaml:"retry_delay"`
}

type LoggingConfig struct {
	Level string `yaml:"level"`
}

// Load reads configuration from file and environment variables
func Load(configPath string) (*Config, error) {
	cfg := &Config{
		Server: ServerConfig{
			Host:          "0.0.0.0", // Listen on all interfaces
			Port:          8080,
			SignalingPort: 8080,
		},
		JWT: JWTConfig{
			Secret: "default-secret-change-me",
		},
		Rooms: RoomsConfig{
			MaxParticipants: 20,
			IdleTimeout:     300,
		},
		WebRTC: WebRTCConfig{
			ICEServers: []string{},
		},
		Callbacks: CallbacksConfig{
			Enabled:       false, // Disabled by default - enable when backend is ready
			RetryAttempts: 3,
			RetryDelay:    1000,
		},
		Logging: LoggingConfig{
			Level: "info",
		},
	}

	// Try to load from file if provided
	if configPath != "" {
		data, err := os.ReadFile(configPath)
		if err == nil {
			if err := yaml.Unmarshal(data, cfg); err != nil {
				return nil, fmt.Errorf("failed to parse config file: %w", err)
			}
		}
	}

	// Override with environment variables
	if host := os.Getenv("VOICE_SERVER_HOST"); host != "" {
		cfg.Server.Host = host
	}

	if port := os.Getenv("VOICE_SERVER_PORT"); port != "" {
		if p, err := strconv.Atoi(port); err == nil {
			cfg.Server.Port = p
			cfg.Server.SignalingPort = p
		}
	}

	if secret := os.Getenv("JWT_SECRET"); secret != "" {
		cfg.JWT.Secret = secret
	}

	if callbacks := os.Getenv("CALLBACKS_ENABLED"); callbacks != "" {
		cfg.Callbacks.Enabled = callbacks == "true" || callbacks == "1"
	}

	return cfg, nil
}
