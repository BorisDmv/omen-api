package handlers

import (
	"context"
	"omen-api/internal/config"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// GetFriendInvites returns pending friend invites for the logged-in user
func GetFriendInvites(c *gin.Context) {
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
	rows, err := config.DB.Query(c, `SELECT f.id, f.sender_id, u.username, u.email, f.created_at FROM friendships f JOIN users u ON f.sender_id = u.id WHERE f.receiver_id = $1 AND f.status = 'pending'`, userID)
	if err != nil {
		c.JSON(500, gin.H{"error": "db error"})
		return
	}
	defer rows.Close()
	var invites []gin.H
	for rows.Next() {
		var id, senderID uuid.UUID
		var username, email string
		var createdAt time.Time
		if err := rows.Scan(&id, &senderID, &username, &email, &createdAt); err == nil {
			invites = append(invites, gin.H{
				"id":         id,
				"sender_id":  senderID,
				"username":   username,
				"email":      email,
				"created_at": createdAt,
			})
		}
	}
	c.JSON(200, gin.H{"invites": invites})
}

// SendFriendInvite sends a friend invite to another user
func SendFriendInvite(c *gin.Context) {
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
	var req struct {
		ReceiverID string `json:"receiver_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": "invalid body"})
		return
	}
	receiverID, err := uuid.Parse(req.ReceiverID)
	if err != nil {
		c.JSON(400, gin.H{"error": "invalid receiver_id"})
		return
	}
	// Try to update a declined invite back to pending
	res, err := config.DB.Exec(context.Background(), `UPDATE friendships SET status = 'pending', created_at = $1 WHERE sender_id = $2 AND receiver_id = $3 AND status = 'declined'`, time.Now(), userID, receiverID)
	if err != nil {
		c.JSON(500, gin.H{"error": "db error on update", "details": err.Error()})
		return
	}
	if res.RowsAffected() == 0 {
		// No declined invite, try to insert new
		_, err = config.DB.Exec(context.Background(), `INSERT INTO friendships (id, sender_id, receiver_id, status, created_at) VALUES ($1, $2, $3, 'pending', $4)`, uuid.New(), userID, receiverID, time.Now())
		if err != nil {
			c.JSON(500, gin.H{"error": "db error or already invited", "details": err.Error()})
			return
		}
	}
	c.JSON(200, gin.H{"status": "invite sent"})
}

// AcceptFriendInvite accepts a pending friend invite
func AcceptFriendInvite(c *gin.Context) {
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
	var req struct {
		InviteID string `json:"invite_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": "invalid body"})
		return
	}
	inviteID, err := uuid.Parse(req.InviteID)
	if err != nil {
		c.JSON(400, gin.H{"error": "invalid invite_id"})
		return
	}
	// Only allow accepting if the invite is for this user
	res, err := config.DB.Exec(context.Background(), `UPDATE friendships SET status = 'accepted' WHERE id = $1 AND receiver_id = $2 AND status = 'pending'`, inviteID, userID)
	if err != nil {
		c.JSON(500, gin.H{"error": "db error", "details": err.Error()})
		return
	}
	n := res.RowsAffected()
	if n == 0 {
		c.JSON(403, gin.H{"error": "not allowed or already accepted"})
		return
	}
	c.JSON(200, gin.H{"status": "invite accepted"})
}

// DeclineFriendInvite declines a pending friend invite
func DeclineFriendInvite(c *gin.Context) {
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
	var req struct {
		InviteID string `json:"invite_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": "invalid body"})
		return
	}
	inviteID, err := uuid.Parse(req.InviteID)
	if err != nil {
		c.JSON(400, gin.H{"error": "invalid invite_id"})
		return
	}
	// Only allow declining if the invite is for this user
	res, err := config.DB.Exec(context.Background(), `UPDATE friendships SET status = 'declined' WHERE id = $1 AND receiver_id = $2 AND status = 'pending'`, inviteID, userID)
	if err != nil {
		// Log the error and query details for debugging
		c.JSON(500, gin.H{
			"error":     "db error",
			"details":   err.Error(),
			"invite_id": req.InviteID,
			"user_id":   userID.String(),
		})
		return
	}
	n := res.RowsAffected()
	if n == 0 {
		c.JSON(403, gin.H{
			"error":     "not allowed or already handled",
			"invite_id": req.InviteID,
			"user_id":   userID.String(),
		})
		return
	}
	c.JSON(200, gin.H{"status": "invite declined"})
}
