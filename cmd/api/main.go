package main

import (
	"fmt"
	"log"
	"net/http"
	"omen-api/internal/config"
	"omen-api/internal/router"
	"time"

	"github.com/joho/godotenv"
)

func main() {
	// Load .env file
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found or error loading .env file:", err)
	}
	// Initialize DB
	if err := config.InitDB(); err != nil {
		log.Fatalf("Database connection failed: %v", err)
	}
	port := ":8080"
	r := router.SetupRouter()

	srv := &http.Server{
		Addr:         port,
		Handler:      r,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
	}

	// This is the "Main Point" you requested:
	fmt.Println("-------------------------------------------")
	fmt.Printf("🚀 OMEN API IS RUNNING\n")
	fmt.Printf("📡 Port: %s\n", port)
	fmt.Printf("🌐 URL:  http://localhost%s/api/v1/chat/history\n", port)
	fmt.Println("-------------------------------------------")

	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("Listen and Serve error: %s\n", err)
	}
}
