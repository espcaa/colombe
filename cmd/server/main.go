package main

import (
	"context"
	"encoding/hex"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/duvlsag-mail/webmail/db"
	"github.com/duvlsag-mail/webmail/db/sqlc"
	"github.com/duvlsag-mail/webmail/internal/auth"
	"github.com/duvlsag-mail/webmail/internal/handlers"
	"github.com/duvlsag-mail/webmail/internal/mail"
	"github.com/duvlsag-mail/webmail/static"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/joho/godotenv"
)

func main() {
	// load .env config
	godotenv.Load()

	imapEncryptionKey, err := hex.DecodeString(os.Getenv("IMAP_ENCRYPTION_KEY"))

	if err != nil {
		log.Fatalf("failed to decode IMAP_ENCRYPTION_KEY: %v", err)
	}

	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = "data/colombe.db"
	}
	database, err := db.Open(dbPath)
	if err != nil {
		log.Fatalf("failed to open the database: %v", err)
	}
	defer database.Close()

	queries := sqlc.New(database)

	// http routing
	r := chi.NewRouter()

	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(http.NewCrossOriginProtection().Handler) // other websites can't submit forms and do things like send emails as the user

	// static files
	files := http.StripPrefix(static.Path(""), http.FileServerFS(static.Files))
	r.Handle(static.Path("*"), middleware.SetHeader("Cache-Control", "public, max-age=31536000, immutable")(files))

	// create the pool
	imapPool := mail.NewPool(auth.NewIMAPCredsLoader(queries, imapEncryptionKey), 5*time.Minute)
	go imapPool.Run(context.Background())
	// conversations have their own connections, so loading one doesn't block switching to another email
	threadPool := mail.NewPool(auth.NewIMAPCredsLoader(queries, imapEncryptionKey), 5*time.Minute)
	go threadPool.Run(context.Background())

	authService := auth.NewAuthService(queries, imapEncryptionKey, imapPool)
	// delete expired sessions once a day
	go authService.CleanSessions(context.Background())

	authHandler := handlers.NewAuthHandler(authService, imapPool, threadPool)
	authHandler.RegisterRoutes(r) // public routes

	mailHandler := handlers.NewMailHandler(imapPool, threadPool, queries)
	r.Group(func(r chi.Router) {
		r.Use(handlers.RequireAuth(authService))
		mailHandler.RegisterRoutes(r)
	})

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	log.Printf("-----------")
	log.Printf("starting server on port %s", port)
	if err := http.ListenAndServe(":"+port, r); err != nil {
		log.Fatalf("server stopped: %v", err)
	}
}
