package router

import (
	"omen-api/internal/handlers"
	"os"
	"strings"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

func SetupRouter() *gin.Engine {
	r := gin.Default()

	// Global Middleware (Logger, Recovery, CORS)
	r.Use(gin.Logger())
	r.Use(gin.Recovery())
	// Read allowed origins from environment variable
	allowOrigins := strings.Split(os.Getenv("CORS_ALLOW_ORIGINS"), ",")
	r.Use(cors.New(cors.Config{
		AllowOrigins:     allowOrigins,
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "Authorization"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
		MaxAge:           12 * 60 * 60,
	}))

	// API Groups
	v1 := r.Group("/api/v1")
	{
		// Presence WebSocket (global user presence)
		v1.GET("/presence/socket", handlers.HandlePresenceWebSocket)

		// Chat Routes
		chat := v1.Group("/chat")
		{
			chat.GET("/socket", handlers.HandleWebSocket)
			chat.GET("/history", handlers.GetChatHistory)
			chat.POST("/message", handlers.SendMessage)
			chat.POST("/start", handlers.StartChat)
		}

		// User Routes (example of complexity)
		user := v1.Group("/user")
		{
			user.POST("/login", handlers.Login)
			user.POST("/register", handlers.Register)
			user.GET("/friends", handlers.ListFriends)
			user.GET("/me", handlers.Me)

			// Friend invite endpoints
			user.GET("/invites", handlers.GetFriendInvites)
			user.POST("/invite", handlers.SendFriendInvite)
			user.POST("/invite/accept", handlers.AcceptFriendInvite)
			user.POST("/invite/decline", handlers.DeclineFriendInvite)
		}
	}

	return r
}
