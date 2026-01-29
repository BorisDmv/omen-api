package handlers

import (
	"context"
	"errors"
	"omen-api/internal/config"
	"omen-api/internal/models"
	"time"

	"github.com/google/uuid"
)

// SaveMessage inserts a new message into the database
func SaveMessage(ctx context.Context, msg *models.Message) error {
	query := `INSERT INTO messages (id, sender_id, content, created_at, conversation_id) VALUES ($1, $2, $3, $4, $5)`
	if msg.ID == uuid.Nil {
		msg.ID = uuid.New()
	}
	if msg.CreatedAt.IsZero() {
		msg.CreatedAt = NowUTC()
	}
	_, err := config.DB.Exec(ctx, query, msg.ID, msg.SenderID, msg.Content, msg.CreatedAt, msg.ConversationID)
	return err
}

// GetOrCreateConversation returns the conversation_id for two users, creating it if needed
func GetOrCreateConversation(ctx context.Context, user1, user2 uuid.UUID) (uuid.UUID, error) {
	// Check if a conversation exists between these two users (not group)
	row := config.DB.QueryRow(ctx, `
		SELECT c.id FROM conversations c
		JOIN participants p1 ON c.id = p1.conversation_id AND p1.user_id = $1
		JOIN participants p2 ON c.id = p2.conversation_id AND p2.user_id = $2
		WHERE c.is_group = false
		LIMIT 1
	`, user1, user2)
	var convID uuid.UUID
	if err := row.Scan(&convID); err == nil {
		return convID, nil
	}
	// Check friendship exists and is accepted
	row = config.DB.QueryRow(ctx, `
		SELECT 1 FROM friendships WHERE 
		((sender_id=$1 AND receiver_id=$2) OR (sender_id=$2 AND receiver_id=$1))
		AND status='accepted'`, user1, user2)
	var dummy int
	if err := row.Scan(&dummy); err != nil {
		return uuid.Nil, errors.New("users are not friends")
	}
	// Create conversation
	convID = uuid.New()
	_, err := config.DB.Exec(ctx, `INSERT INTO conversations (id, is_group, created_at) VALUES ($1, false, $2)`, convID, NowUTC())
	if err != nil {
		return uuid.Nil, err
	}
	// Add both as participants
	_, err = config.DB.Exec(ctx, `INSERT INTO participants (conversation_id, user_id) VALUES ($1, $2), ($1, $3)` , convID, user1, user2)
	if err != nil {
		return uuid.Nil, err
	}
	return convID, nil
}

// NowUTC returns the current UTC time (helper for models)
func NowUTC() time.Time {
	return time.Now().UTC()
}
