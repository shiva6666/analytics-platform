package database

import "context"

// CollectEvent is a row stored from POST /v1/collect.
type CollectEvent struct {
	ID        int64  `json:"id,omitempty"`
	Domain    string `json:"domain"`
	URL       string `json:"url"`
	Referrer  string `json:"referrer"`
	UserAgent string `json:"user_agent"`
	Browser   string `json:"browser"`
	OS        string `json:"os"`
	ClientIP  string `json:"client_ip"`
	EventType string `json:"event_type"`
}

func (s *service) InsertCollectEvent(ctx context.Context, ev CollectEvent) (int64, error) {
	eventType := ev.EventType
	if eventType == "" {
		eventType = "pageview"
	}
	const q = `
		INSERT INTO collect_events (domain, url, referrer, user_agent, browser, os, client_ip, event_type)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id`
	var id int64
	err := s.db.QueryRowContext(ctx, q,
		ev.Domain,
		ev.URL,
		ev.Referrer,
		ev.UserAgent,
		ev.Browser,
		ev.OS,
		ev.ClientIP,
		eventType,
	).Scan(&id)
	return id, err
}
func (s *service) GetCollectEvents(ctx context.Context, ev CollectEvent) ([]CollectEvent, error) {
	const q = `
		SELECT id, domain, url, referrer, user_agent, browser, os, client_ip, event_type
		FROM collect_events
		WHERE domain = $1
		ORDER BY id DESC`
	rows, err := s.db.QueryContext(ctx, q, ev.Domain)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	events := make([]CollectEvent, 0)
	for rows.Next() {
		var e CollectEvent
		if err := rows.Scan(&e.ID, &e.Domain, &e.URL, &e.Referrer, &e.UserAgent, &e.Browser, &e.OS, &e.ClientIP, &e.EventType); err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, rows.Err()
}