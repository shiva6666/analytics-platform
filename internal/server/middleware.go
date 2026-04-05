package server

import (
	"context"
	"net/http"
	"os"
	"strings"

	"github.com/golang-jwt/jwt/v5"
)

// key type for context — prevents key collisions
type contextKey string

const userIDKey contextKey = "user_id"

// jwtMiddleware protects routes — checks Authorization header
func (s *Server) jwtMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

		// Step 1: get Authorization header
		// should look like: "Bearer eyJhbGc..."
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			http.Error(w, "missing authorization header", http.StatusUnauthorized)
			return
		}

		// Step 2: split "Bearer <token>" → get just the token part
		parts := strings.Split(authHeader, " ")
		if len(parts) != 2 || parts[0] != "Bearer" {
			http.Error(w, "invalid authorization format", http.StatusUnauthorized)
			return
		}
		tokenString := parts[1]

		// Step 3: verify the token signature using JWT_SECRET
		secret := os.Getenv("JWT_SECRET")
		token, err := jwt.Parse(tokenString, func(token *jwt.Token) (any, error) {
			return []byte(secret), nil
		})
		if err != nil || !token.Valid {
			http.Error(w, "invalid token", http.StatusUnauthorized)
			return
		}

		// Step 4: extract user_id from token claims
		claims := token.Claims.(jwt.MapClaims)
		userID := claims["user_id"]

		// Step 5: attach user_id to request context
		// so handlers can access it via r.Context().Value(userIDKey)
		ctx := context.WithValue(r.Context(), userIDKey, userID)

		// Step 6: call the next handler with updated context
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
