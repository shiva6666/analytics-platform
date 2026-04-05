package database

import "context"

func (s *service) CreateUser(ctx context.Context, email, passwordHash string) (int64, error) {
	const q = `
        INSERT INTO users (email, password_hash)
        VALUES ($1, $2)
        RETURNING id`
	var id int64
	err := s.db.QueryRowContext(ctx, q, email, passwordHash).Scan(&id)
	return id, err
}

func (s *service) GetUserByEmail(ctx context.Context, email string) (User, error) {
	const q = `
        SELECT id, email, password_hash
        FROM users
        WHERE email = $1`
	var u User
	err := s.db.QueryRowContext(ctx, q, email).Scan(&u.ID, &u.Email, &u.PasswordHash)
	return u, err
}
