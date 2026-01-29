package handlers

import (
	"log"
	"net/http"
	"omen-api/internal/config"
	"os"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

var presenceUpgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

// HandlePresenceWebSocket manages the global user presence connection
func HandlePresenceWebSocket(c *gin.Context) {
	tokenString := c.Query("token")
	if tokenString == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "token required"})
		return
	}
	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		secret = "supersecretkey"
	}
	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	})
	if err != nil || !token.Valid {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
		return
	}
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid claims"})
		return
	}
	userIDStr, ok := claims["user_id"].(string)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "user_id missing in token"})
		return
	}
	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid user_id"})
		return
	}
	ws, err := presenceUpgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		log.Println("Presence WebSocket upgrade error:", err)
		return
	}
	// Set user online in DB
	_, err = config.DB.Exec(c, `UPDATE users SET is_online = TRUE WHERE id = $1`, userID)
	if err != nil {
		log.Println("DB error setting user online (presence):", err)
	}
	defer func() {
		ws.Close()
		// Set user offline in DB
		_, err := config.DB.Exec(c, `UPDATE users SET is_online = FALSE WHERE id = $1`, userID)
		if err != nil {
			log.Println("DB error setting user offline (presence):", err)
		}
	}()
	// Keep connection open until client disconnects
	for {
		_, _, err := ws.ReadMessage()
		if err != nil {
			break
		}
	}
}
