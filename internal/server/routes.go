package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"strings"
	"time"

	"analytics-platform/internal/database"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/gorilla/websocket"
	"github.com/mileusna/useragent"
)

func (s *Server) RegisterRoutes() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Logger)

	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"https://*", "http://*"},
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS", "PATCH"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	r.Get("/", s.HelloWorldHandler)

	// public routes — no auth needed
	r.Post("/auth/register", s.registerHandler)
	r.Post("/auth/login", s.loginHandler)

	// protected routes — JWT required
	r.Group(func(r chi.Router) {
		r.Use(s.jwtMiddleware) // apply middleware to this group
		r.Get("/v1/stats", s.getStatsHandler)
		r.Get("/v1/collect", s.getCollectEventsHandler)
	})

	r.Get("/health", s.healthHandler)
	r.Get("/db/version", s.dbVersionHandler)
	r.Post("/v1/collect", s.collectionHandler)
	r.Get("/ws", s.websocketHandler)
	return r
}

func (s *Server) HelloWorldHandler(w http.ResponseWriter, r *http.Request) {
	resp := make(map[string]string)
	resp["message"] = "Hello World"

	jsonResp, err := json.Marshal(resp)
	if err != nil {
		log.Fatalf("error handling JSON marshal. Err: %v", err)
	}

	_, _ = w.Write(jsonResp)
}

func (s *Server) healthHandler(w http.ResponseWriter, r *http.Request) {
	jsonResp, _ := json.Marshal(s.db.Health())
	_, _ = w.Write(jsonResp)
}

func (s *Server) dbVersionHandler(w http.ResponseWriter, r *http.Request) {
	version, err := s.db.Version(r.Context())
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(err.Error()))
		return
	}

	resp := map[string]string{"version": version}
	jsonResp, err := json.Marshal(resp)
	if err != nil {
		log.Printf("error handling JSON marshal. Err: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	_, _ = w.Write(jsonResp)
}

func (s *Server) collectionHandler(w http.ResponseWriter, r *http.Request) {
	var collection struct {
		Domain    string `json:"domain"`
		URL       string `json:"url"`
		Referrer  string `json:"referrer"`
		UserAgent string `json:"user_agent"`
		Browser   string `json:"browser"`
		OS        string `json:"os"`
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&collection); err != nil {
		http.Error(w, "bad json", http.StatusBadRequest)
		return
	}
	if collection.Domain == "" {
		http.Error(w, "domain required", http.StatusBadRequest)
		return
	}

	ua := useragent.Parse(collection.UserAgent)
	browser := ua.Name
	osName := ua.OS
	if collection.Browser != "" {
		browser = collection.Browser
	}
	if collection.OS != "" {
		osName = collection.OS
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	id, err := s.db.InsertCollectEvent(ctx, database.CollectEvent{
		Domain:    collection.Domain,
		URL:       collection.URL,
		Referrer:  collection.Referrer,
		UserAgent: collection.UserAgent,
		Browser:   browser,
		OS:        osName,
		ClientIP:  clientIP(r),
		EventType: "pageview",
	})
	if err != nil {
		log.Printf("collect: insert: %v", err)
		http.Error(w, "failed to save event", http.StatusInternalServerError)
		return
	}

	log.Printf("collect: id=%d domain=%q url=%q", id, collection.Domain, collection.URL)
	// broadcast updated live visitor count to all WebSocket clients
	// this runs in a goroutine so it never slows down the collect response
	go func() {
		count := s.hub.Count()
		msg := fmt.Sprintf(`{"live_visitors": %d}`, count)
		s.hub.broadcast <- []byte(msg)
	}()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(map[string]any{
		"ok":      true,
		"handler": "v1/collect",
		"id":      id,
		"echo": map[string]string{
			"domain":     collection.Domain,
			"url":        collection.URL,
			"referrer":   collection.Referrer,
			"user_agent": collection.UserAgent,
			"browser":    browser,
			"os":         osName,
		},
	}); err != nil {
		log.Printf("collect: encode response: %v", err)
	}
}

func (s *Server) getCollectEventsHandler(w http.ResponseWriter, r *http.Request) {
	domain := strings.TrimSpace(r.URL.Query().Get("domain"))
	if domain == "" {
		http.Error(w, "query parameter domain is required", http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	events, err := s.db.GetCollectEvents(ctx, database.CollectEvent{
		Domain: domain,
	})
	if err != nil {
		log.Printf("collect: get events: %v", err)
		http.Error(w, "failed to get events", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	jsonResp, err := json.Marshal(events)
	if err != nil {
		log.Printf("collect: marshal response: %v", err)
		http.Error(w, "failed to marshal response", http.StatusInternalServerError)
		return
	}

	_, _ = w.Write(jsonResp)
}

func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		return strings.TrimSpace(strings.Split(xff, ",")[0])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
func (s *Server) getStatsHandler(w http.ResponseWriter, r *http.Request) {
	domain := strings.TrimSpace(r.URL.Query().Get("domain"))
	if domain == "" {
		http.Error(w, "domain is required", http.StatusBadRequest)
		return
	}

	// Default: last 30 days
	now := time.Now().UTC()
	from := now.AddDate(0, 0, -30)
	to := now

	// Parse ?from= if provided (format: 2026-01-01)
	if f := r.URL.Query().Get("from"); f != "" {
		parsed, err := time.Parse("2006-01-02", f)
		if err != nil {
			http.Error(w, "invalid from date, use YYYY-MM-DD", http.StatusBadRequest)
			return
		}
		from = parsed.UTC()
	}

	// Parse ?to= if provided
	if t := r.URL.Query().Get("to"); t != "" {
		parsed, err := time.Parse("2006-01-02", t)
		if err != nil {
			http.Error(w, "invalid to date, use YYYY-MM-DD", http.StatusBadRequest)
			return
		}
		// end of that day
		to = parsed.UTC().Add(24*time.Hour - time.Second)
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	stats, err := s.db.GetStats(ctx, domain, from, to)
	if err != nil {
		log.Printf("stats: %v", err)
		http.Error(w, "failed to get stats", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(stats)
}

// upgrader converts a regular HTTP connection into a WebSocket connection
// CheckOrigin: always return true during dev (allows all origins)
var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true // in production check r.Header.Get("Origin")
	},
}

func (s *Server) websocketHandler(w http.ResponseWriter, r *http.Request) {
	// upgrade the HTTP connection to WebSocket
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("websocket upgrade: %v", err)
		return
	}

	// create a new client for this browser connection
	client := &Client{
		hub:  s.hub,
		conn: conn,
		send: make(chan []byte, 256),
	}

	// register this client with the hub
	client.hub.register <- client

	// start read and write pumps in separate goroutines
	// each browser connection gets 2 goroutines — one reading, one writing
	go client.writePump() // goroutine 1: sends messages to browser
	go client.readPump()  // goroutine 2: reads messages from browser

	// send current visitor count immediately on connect
	count := s.hub.Count()
	msg := fmt.Sprintf(`{"live_visitors": %d}`, count)
	client.send <- []byte(msg)
}
