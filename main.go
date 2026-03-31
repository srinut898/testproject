package main

import (
	"config-api/handlers"
	"config-api/logger"
	"config-api/models"
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

func main() {
	// Initialize logger
	log, err := logger.NewLogger()
	if err != nil {
		fmt.Printf("Failed to initialize logger: %v\n", err)
		os.Exit(1)
	}
	defer log.Sync()

	log.Info("Starting Config API Server")

	// Initialize database
	dbConfig := models.GetDBConfig()
	db, err := models.InitDB(dbConfig)
	if err != nil {
		log.Fatal("Failed to initialize database", zap.Error(err))
	}
	defer db.Close()

	log.Info("Database connection established")

	// Ensure tables exist
	if err := models.MigrateTables(db); err != nil {
		log.Fatal("Failed to run migrations", zap.Error(err))
	}

	log.Info("Database migrations completed")

	// Initialize Gin router
	gin.SetMode(getGinMode())
	router := gin.New()

	// Middleware
	router.Use(gin.LoggerWithFormatter(func(param gin.LogFormatterParams) string {
		return fmt.Sprintf("[%s] %s %s %s - %d %s\n",
			param.TimeStamp.Format(time.RFC3339),
			param.ClientIP,
			param.Method,
			param.Path,
			param.StatusCode,
			param.ErrorMessage,
		)
	}))
	router.Use(gin.Recovery())

	// Health check endpoint
	router.GET("/ping", func(c *gin.Context) {
		c.JSON(200, gin.H{
			"message": "pong",
		})
	})

	// Config endpoints
	configHandler := handlers.NewConfigHandler(db, log)
	router.GET("/configs/:id", configHandler.GetConfig)
	router.POST("/configs", configHandler.CreateOrUpdateConfig)
	router.GET("/health", configHandler.HealthCheck)

	// Start server
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	server := &gin.Engine{}
	server = router

	// Graceful shutdown
	go func() {
		log.Info("Server starting on port", zap.String("port", port))
		if err := router.Run(":" + port); err != nil {
			log.Error("Server error", zap.Error(err))
		}
	}()

	// Wait for interrupt signal
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	<-sigChan

	log.Info("Shutdown signal received")

	// Graceful shutdown with timeout
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Close database
	db.Close()
	log.Info("Database connection closed")
	log.Info("Server shutdown complete")
}

func getGinMode() string {
	mode := os.Getenv("GIN_MODE")
	if mode == "" {
		mode = "debug"
	}
	return mode
}
