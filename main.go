package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"os"

	"github.com/gin-gonic/gin"
	"github.com/lan-nexus/voice-server/auth"
	"github.com/lan-nexus/voice-server/callbacks"
	"github.com/lan-nexus/voice-server/config"
	"github.com/lan-nexus/voice-server/handlers"
	"github.com/lan-nexus/voice-server/room"
)

func main() {
	// Parse command line flags
	configPath := flag.String("config", "", "Path to config file")
	flag.Parse()

	// Load configuration
	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("Failed to load configuration: %v", err)
	}

	// Set log level
	if cfg.Logging.Level == "debug" {
		gin.SetMode(gin.DebugMode)
	} else {
		gin.SetMode(gin.ReleaseMode)
	}

	log.Printf("Starting voice server on port %d", cfg.Server.Port)
	log.Printf("JWT secret configured: %v", cfg.JWT.Secret != "")
	log.Printf("Max participants per room: %d", cfg.Rooms.MaxParticipants)

	// Initialize components
	roomManager := room.NewManager()
	jwtValidator := auth.NewJWTValidator(cfg.JWT.Secret)
	notifier := callbacks.NewNotifier(cfg.Callbacks.Enabled, cfg.Callbacks.RetryAttempts, cfg.Callbacks.RetryDelay)

	if cfg.Callbacks.Enabled {
		log.Printf("Backend callbacks: ENABLED")
	} else {
		log.Printf("Backend callbacks: DISABLED (set callbacks.enabled=true in config to enable)")
	}

	// Create handlers
	restHandler := handlers.NewRESTHandler(roomManager, notifier, cfg)
	signalingHandler := handlers.NewSignalingHandler(roomManager, jwtValidator, notifier)
	monitorHandler := handlers.NewMonitorHandler(roomManager)

	// Setup router
	router := gin.Default()

	// Health check
	router.GET("/health", restHandler.HealthCheck)

	// Monitor UI
	router.GET("/monitor", monitorHandler.ServeMonitorUI)

	// REST API endpoints
	api := router.Group("/api")
	{
		api.POST("/rooms", restHandler.CreateRoom)
		api.GET("/rooms", restHandler.ListRooms)
		api.GET("/rooms/:roomId", restHandler.GetRoom)
		api.DELETE("/rooms/:roomId", restHandler.DeleteRoom)
		api.GET("/rooms/:roomId/participants", restHandler.GetParticipants)
		api.DELETE("/rooms/:roomId/participants/:participantId", restHandler.KickParticipant)
		
		// Monitor API
		monitor := api.Group("/monitor")
		{
			monitor.GET("/stats", monitorHandler.GetStats)
			monitor.GET("/ws", monitorHandler.HandleMonitorWebSocket)
		}
	}

	// WebSocket signaling endpoint
	router.GET("/signaling", signalingHandler.HandleSignaling)

	// Start server
	addr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
	log.Printf("Server listening on %s", addr)
	log.Printf("")

	// Get local IP addresses
	localIPs := getLocalIPs()

	log.Printf("=== Connection URLs ===")
	log.Printf("")
	log.Printf("Localhost (same machine):")
	log.Printf("  Monitor UI:     http://localhost:%d/monitor", cfg.Server.Port)
	log.Printf("  REST API:       http://localhost:%d/api", cfg.Server.Port)
	log.Printf("  WebSocket:      ws://localhost:%d/signaling?token=<JWT>", cfg.Server.Port)
	log.Printf("  Health Check:   http://localhost:%d/health", cfg.Server.Port)

	if len(localIPs) > 0 {
		log.Printf("")
		log.Printf("LAN Access (from other devices):")
		for _, ip := range localIPs {
			log.Printf("  Monitor UI:     http://%s:%d/monitor", ip, cfg.Server.Port)
			log.Printf("  REST API:       http://%s:%d/api", ip, cfg.Server.Port)
			log.Printf("  WebSocket:      ws://%s:%d/signaling?token=<JWT>", ip, cfg.Server.Port)
			log.Printf("  Health Check:   http://%s:%d/health", ip, cfg.Server.Port)
			log.Printf("")
		}
	}

	log.Printf("=======================")

	if err := router.Run(addr); err != nil {
		log.Fatalf("Failed to start server: %v", err)
		os.Exit(1)
	}
}

// getLocalIPs returns all local IP addresses
func getLocalIPs() []string {
	var ips []string

	interfaces, err := net.Interfaces()
	if err != nil {
		return ips
	}

	for _, iface := range interfaces {
		// Skip down interfaces
		if iface.Flags&net.FlagUp == 0 {
			continue
		}

		// Skip loopback
		if iface.Flags&net.FlagLoopback != 0 {
			continue
		}

		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}

		for _, addr := range addrs {
			var ip net.IP
			switch v := addr.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}

			// Skip loopback and IPv6 addresses
			if ip == nil || ip.IsLoopback() || ip.To4() == nil {
				continue
			}

			ips = append(ips, ip.String())
		}
	}

	return ips
}
