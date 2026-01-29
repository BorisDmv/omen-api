package handlers

import (
	"log"
	"net/http"
	"omen-api/internal/config"
	"omen-api/internal/models"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

type wsClient struct {
	conn   *websocket.Conn
	userID uuid.UUID
	roomID uuid.UUID
}

var rooms = make(map[uuid.UUID]map[*wsClient]bool) // roomID -> clients

// StartChat returns the conversation_id for the logged-in user and a friend, creating it if needed
func StartChat(c *gin.Context) {
	// Parse JWT from Authorization header
	tokenString := c.GetHeader("Authorization")
	if tokenString == "" {
		c.JSON(401, gin.H{"error": "missing token"})
		return
	}
	if len(tokenString) > 7 && tokenString[:7] == "Bearer " {
		tokenString = tokenString[7:]
	}
	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		secret = "supersecretkey"
	}
	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	})
	if err != nil || !token.Valid {
		c.JSON(401, gin.H{"error": "invalid token"})
		return
	}
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		c.JSON(401, gin.H{"error": "invalid claims"})
		return
	}
	userIDStr, ok := claims["user_id"].(string)
	if !ok {
		c.JSON(401, gin.H{"error": "user_id missing in token"})
		return
	}
	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		c.JSON(401, gin.H{"error": "invalid user_id"})
		return
	}
	// Parse request body
	var req struct {
		FriendID string `json:"friend_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": "invalid body"})
		return
	}
	friendID, err := uuid.Parse(req.FriendID)
	if err != nil {
		c.JSON(400, gin.H{"error": "invalid friend_id"})
		return
	}
	convID, err := GetOrCreateConversation(c, userID, friendID)
	if err != nil {
		c.JSON(403, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"conversation_id": convID})
}

// SendMessage handles posting a message to a conversation (room)
func SendMessage(c *gin.Context) {
	// Parse JWT from Authorization header
	tokenString := c.GetHeader("Authorization")
	if tokenString == "" {
		c.JSON(401, gin.H{"error": "missing token"})
		return
	}
	if len(tokenString) > 7 && tokenString[:7] == "Bearer " {
		tokenString = tokenString[7:]
	}
	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		secret = "supersecretkey"
	}
	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	})
	if err != nil || !token.Valid {
		c.JSON(401, gin.H{"error": "invalid token"})
		return
	}
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		c.JSON(401, gin.H{"error": "invalid claims"})
		return
	}
	userIDStr, ok := claims["user_id"].(string)
	if !ok {
		c.JSON(401, gin.H{"error": "user_id missing in token"})
		return
	}
	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		c.JSON(401, gin.H{"error": "invalid user_id"})
		return
	}
	// Parse request body
	var req struct {
		ConversationID string `json:"conversation_id"`
		Content        string `json:"content"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": "invalid body"})
		return
	}
	convID, err := uuid.Parse(req.ConversationID)
	if err != nil {
		c.JSON(400, gin.H{"error": "invalid conversation_id"})
		return
	}
	msg := models.Message{
		ID:             uuid.New(),
		SenderID:       userID,
		Content:        strings.TrimSpace(req.Content),
		CreatedAt:      time.Now().UTC(),
		ConversationID: convID,
	}
	if err := SaveMessage(c, &msg); err != nil {
		c.JSON(500, gin.H{"error": "db error"})
		return
	}
	c.JSON(200, gin.H{"status": "sent", "message": msg})
}

// HandleWebSocket manages the real-time connection
func HandleWebSocket(c *gin.Context) {
	tokenString := c.Query("token")
	roomIDStr := c.Query("room")
	if tokenString == "" || roomIDStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "token and room required"})
		return
	}
	// Parse JWT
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
	roomID, err := uuid.Parse(roomIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid room id"})
		return
	}
	ws, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		log.Println("WebSocket upgrade error:", err)
		return
	}
	// Set user online in DB
	_, err = config.DB.Exec(c, `UPDATE users SET is_online = TRUE WHERE id = $1`, userID)
	if err != nil {
		log.Println("DB error setting user online:", err)
	}
	client := &wsClient{conn: ws, userID: userID, roomID: roomID}
	// Register client
	if rooms[roomID] == nil {
		rooms[roomID] = make(map[*wsClient]bool)
	}
	rooms[roomID][client] = true
	defer func() {
		ws.Close()
		delete(rooms[roomID], client)
		if len(rooms[roomID]) == 0 {
			delete(rooms, roomID)
		}
		// Set user offline in DB
		_, err := config.DB.Exec(c, `UPDATE users SET is_online = FALSE WHERE id = $1`, userID)
		if err != nil {
			log.Println("DB error setting user offline:", err)
		}
	}()
	// Listen for messages
	for {
		var msg struct {
			Content string `json:"content"`
		}
		err := ws.ReadJSON(&msg)
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Println("WebSocket read error:", err)
			}
			break
		}
		// Save message to DB
		m := models.Message{
			ID:             uuid.New(),
			SenderID:       userID,
			Content:        strings.TrimSpace(msg.Content),
			CreatedAt:      time.Now().UTC(),
			ConversationID: roomID,
		}
		_, dberr := config.DB.Exec(c, `INSERT INTO messages (id, sender_id, content, created_at, conversation_id) VALUES ($1, $2, $3, $4, $5)`, m.ID, m.SenderID, m.Content, m.CreatedAt, m.ConversationID)
		if dberr != nil {
			log.Println("DB error saving message:", dberr)
		}
		// Broadcast to all in room
		for cli := range rooms[roomID] {
			if cli != client {
				cli.conn.WriteJSON(gin.H{
					"sender_id":  m.SenderID,
					"content":    m.Content,
					"created_at": m.CreatedAt,
				})
			}
		}
	}
}

// GetChatHistory fetches old messages from your DB
func GetChatHistory(c *gin.Context) {
	roomIDStr := c.Query("room")
	if roomIDStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "room required"})
		return
	}
	roomID, err := uuid.Parse(roomIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid room id"})
		return
	}
	rows, err := config.DB.Query(c, `SELECT id, sender_id, content, created_at FROM messages WHERE conversation_id=$1 ORDER BY created_at ASC LIMIT 50`, roomID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
		return
	}
	defer rows.Close()
	var history []gin.H
	for rows.Next() {
		var id, senderID uuid.UUID
		var content string
		var createdAt time.Time
		if err := rows.Scan(&id, &senderID, &content, &createdAt); err == nil {
			history = append(history, gin.H{
				"id":         id,
				"sender_id":  senderID,
				"content":    content,
				"created_at": createdAt,
			})
		}
	}
	c.JSON(http.StatusOK, gin.H{"history": history})
}
