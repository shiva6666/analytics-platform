package server

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

// registerHandler creates a new user
func (s *Server) registerHandler(w http.ResponseWriter, r *http.Request) {
	// Step 1: decode request body
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "bad json", http.StatusBadRequest)
		return
	}
	if body.Email == "" || body.Password == "" {
		http.Error(w, "email and password required", http.StatusBadRequest)
		return
	}

	// Step 2: hash the password — NEVER store plain text passwords
	// bcrypt is a one-way hash — you can verify but never reverse it
	// cost 12 = how hard it is to crack (higher = slower = more secure)
	hash, err := bcrypt.GenerateFromPassword([]byte(body.Password), 12)
	if err != nil {
		http.Error(w, "failed to hash password", http.StatusInternalServerError)
		return
	}

	// Step 3: save to DB
	id, err := s.db.CreateUser(r.Context(), body.Email, string(hash))
	if err != nil {
		// if email already exists postgres returns unique violation
		log.Printf("register: %v", err)
		http.Error(w, "email already exists", http.StatusConflict)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]any{
		"ok": true,
		"id": id,
	})
}

// loginHandler verifies credentials and returns a JWT token
func (s *Server) loginHandler(w http.ResponseWriter, r *http.Request) {
	// Step 1: decode request body
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "bad json", http.StatusBadRequest)
		return
	}

	// Step 2: find user by email
	user, err := s.db.GetUserByEmail(r.Context(), body.Email)
	if err != nil {
		// don't say "user not found" — say "invalid credentials"
		// never tell attackers which part was wrong
		http.Error(w, "invalid credentials", http.StatusUnauthorized)
		return
	}

	// Step 3: compare password with stored hash
	// bcrypt.CompareHashAndPassword does the heavy lifting
	if err := bcrypt.CompareHashAndPassword(
		[]byte(user.PasswordHash),
		[]byte(body.Password),
	); err != nil {
		http.Error(w, "invalid credentials", http.StatusUnauthorized)
		return
	}

	// Step 4: create JWT token
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"user_id": user.ID,
		"email":   user.Email,
		"exp":     time.Now().Add(24 * time.Hour).Unix(), // expires in 24h
	})

	// Step 5: sign token with JWT_SECRET from .env
	secret := os.Getenv("JWT_SECRET")
	tokenString, err := token.SignedString([]byte(secret))
	if err != nil {
		http.Error(w, "failed to create token", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"ok":    true,
		"token": tokenString,
	})
}
