package handlers

import (
	"context"
	"net/http"
	"omen-api/internal/config"
	"omen-api/internal/models"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type RegisterInput struct {
	Username string `json:"username" binding:"required"`
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,min=6"`
}

type LoginInput struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

// Me returns the current user's username and email
func Me(c *gin.Context) {
	tokenString := c.GetHeader("Authorization")
	if tokenString == "" {
		c.JSON(401, gin.H{"error": "missing token"})
		return
	}
	// Support "Bearer ..."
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
	// Set user online in DB
	_, _ = config.DB.Exec(c, `UPDATE users SET is_online = TRUE WHERE id = $1`, userID)
	var user models.User
	err = config.DB.QueryRow(c, `SELECT id, username, email FROM users WHERE id=$1`, userID).Scan(&user.ID, &user.Username, &user.Email)
	if err != nil {
		c.JSON(404, gin.H{"error": "user not found"})
		return
	}
	c.JSON(200, gin.H{
		"id":       user.ID.String(),
		"username": user.Username,
		"email":    user.Email,
	})
}

// ListFriends returns all accepted friends for the logged-in user
func ListFriends(c *gin.Context) {
	tokenString := c.GetHeader("Authorization")
	if tokenString == "" {
		c.JSON(401, gin.H{"error": "missing token"})
		return
	}
	// Support "Bearer ..."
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
	// Query all accepted friends, including online status
	rows, err := config.DB.Query(c, `
		SELECT u.id, u.username, u.email, u.is_online FROM users u
		JOIN friendships f ON (
			(f.sender_id = $1 AND f.receiver_id = u.id)
			OR (f.receiver_id = $1 AND f.sender_id = u.id)
		)
		WHERE f.status = 'accepted'
	`, userID)
	if err != nil {
		c.JSON(500, gin.H{"error": "db error"})
		return
	}
	defer rows.Close()
	var friends []gin.H
	for rows.Next() {
		var id uuid.UUID
		var username, email string
		var isOnline bool
		if err := rows.Scan(&id, &username, &email, &isOnline); err == nil {
			friends = append(friends, gin.H{
				"id":        id,
				"username":  username,
				"email":     email,
				"is_online": isOnline,
			})
		}
	}
	c.JSON(200, gin.H{"friends": friends})
}

func Register(c *gin.Context) {
	var input RegisterInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	// Hash password
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to hash password"})
		return
	}
	user := models.User{
		ID:           uuid.New(),
		Username:     input.Username,
		Email:        input.Email,
		PasswordHash: string(hashedPassword),
		IsOnline:     false,
		LastSeen:     time.Now(),
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
	}
	_, err = config.DB.Exec(context.Background(),
		`INSERT INTO users (id, username, email, password_hash, is_online, last_seen, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		user.ID, user.Username, user.Email, user.PasswordHash, user.IsOnline, user.LastSeen, user.CreatedAt, user.UpdatedAt,
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to register user"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "registered"})
}

func Login(c *gin.Context) {
	var input LoginInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	var user models.User
	err := config.DB.QueryRow(context.Background(),
		`SELECT id, username, email, password_hash, is_online, last_seen, created_at, updated_at FROM users WHERE email=$1`,
		input.Email,
	).Scan(&user.ID, &user.Username, &user.Email, &user.PasswordHash, &user.IsOnline, &user.LastSeen, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid credentials"})
		return
	}
	// Check password hash
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(input.Password)); err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid credentials"})
		return
	}

	// JWT secret from env or fallback
	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		secret = "supersecretkey"
	}

	// Create JWT token (valid for 30 days)
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"user_id": user.ID.String(),
		"email":   user.Email,
		"exp":     time.Now().Add(30 * 24 * time.Hour).Unix(),
	})
	tokenString, err := token.SignedString([]byte(secret))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate token"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "logged in",
		"token":  tokenString,
		"user": gin.H{
			"id":       user.ID,
			"username": user.Username,
			"email":    user.Email,
		},
	})
}
