package database

import (
	"context"
	"time"
)

// Stats holds aggregated analytics for one domain.
type Stats struct {
	Domain         string         `json:"domain"`
	TotalPageviews int            `json:"total_pageviews"`
	UniqueVisitors int            `json:"unique_visitors"` // ← add this
	TopPages       []PageStat     `json:"top_pages"`
	TopReferrers   []ReferrerStat `json:"top_referrers"`
	Browsers       []BrowserStat  `json:"browsers"`
	OSList         []OSStat       `json:"os_list"`
	DailyVisitors  []DailyStat    `json:"daily_visitors"`
}

type DailyStat struct {
	Date           string `json:"date"`
	Visitors       int    `json:"visitors"`
	UniqueVisitors int    `json:"unique_visitors"`
}
type PageStat struct {
	URL   string `json:"url"`
	Views int    `json:"views"`
}

type ReferrerStat struct {
	Referrer string `json:"referrer"`
	Count    int    `json:"count"`
}

type BrowserStat struct {
	Browser string `json:"browser"`
	Count   int    `json:"count"`
}

type OSStat struct {
	OS    string `json:"os"`
	Count int    `json:"count"`
}

func (s *service) GetStats(ctx context.Context, domain string, from, to time.Time) (Stats, error) {
	result := Stats{Domain: domain}

	// 1. Total pageviews
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM collect_events
		 WHERE domain = $1 AND created_at >= $2 AND created_at <= $3`,
		domain, from, to,
	).Scan(&result.TotalPageviews)
	if err != nil {
		return result, err
	}

	// 2. Unique visitors (distinct IPs)
	err = s.db.QueryRowContext(ctx,
		`SELECT COUNT(DISTINCT client_ip)
     FROM collect_events
     WHERE domain = $1
     AND created_at >= $2 AND created_at <= $3`,
		domain, from, to,
	).Scan(&result.UniqueVisitors)
	if err != nil {
		return result, err
	}

	// 2. Top pages
	rows, err := s.db.QueryContext(ctx, `
		SELECT url, COUNT(*) AS views
		FROM collect_events
		WHERE domain = $1 AND created_at >= $2 AND created_at <= $3
		GROUP BY url
		ORDER BY views DESC
		LIMIT 10`, domain, from, to)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var p PageStat
		if err := rows.Scan(&p.URL, &p.Views); err != nil {
			return result, err
		}
		result.TopPages = append(result.TopPages, p)
	}

	// 3. Top referrers
	rows2, err := s.db.QueryContext(ctx, `
		SELECT referrer, COUNT(*) AS count
		FROM collect_events
		WHERE domain = $1 AND referrer != ''
		AND created_at >= $2 AND created_at <= $3
		GROUP BY referrer
		ORDER BY count DESC
		LIMIT 10`, domain, from, to)
	if err != nil {
		return result, err
	}
	defer rows2.Close()
	for rows2.Next() {
		var r ReferrerStat
		if err := rows2.Scan(&r.Referrer, &r.Count); err != nil {
			return result, err
		}
		result.TopReferrers = append(result.TopReferrers, r)
	}

	// 4. Browsers
	rows3, err := s.db.QueryContext(ctx, `
		SELECT browser, COUNT(*) AS count
		FROM collect_events
		WHERE domain = $1 AND browser != ''
		AND created_at >= $2 AND created_at <= $3
		GROUP BY browser
		ORDER BY count DESC`, domain, from, to)
	if err != nil {
		return result, err
	}
	defer rows3.Close()
	for rows3.Next() {
		var b BrowserStat
		if err := rows3.Scan(&b.Browser, &b.Count); err != nil {
			return result, err
		}
		result.Browsers = append(result.Browsers, b)
	}

	// 5. OS
	rows4, err := s.db.QueryContext(ctx, `
		SELECT os, COUNT(*) AS count
		FROM collect_events
		WHERE domain = $1 AND os != ''
		AND created_at >= $2 AND created_at <= $3
		GROUP BY os
		ORDER BY count DESC`, domain, from, to)
	if err != nil {
		return result, err
	}
	defer rows4.Close()
	for rows4.Next() {
		var o OSStat
		if err := rows4.Scan(&o.OS, &o.Count); err != nil {
			return result, err
		}
		result.OSList = append(result.OSList, o)
	}
	// 6. Daily visitor counts
	rows5, err := s.db.QueryContext(ctx, `
    SELECT
        TO_CHAR(DATE(created_at), 'YYYY-MM-DD') AS day,
        COUNT(*) AS pageviews,
        COUNT(DISTINCT client_ip) AS unique_visitors
    FROM collect_events
    WHERE domain = $1
    AND created_at >= $2 AND created_at <= $3
    GROUP BY day
    ORDER BY day ASC`, domain, from, to)
	defer rows5.Close()
	for rows5.Next() {
		var d DailyStat
		if err := rows5.Scan(&d.Date, &d.Visitors, &d.UniqueVisitors); err != nil {
			return result, err
		}
		result.DailyVisitors = append(result.DailyVisitors, d)
	}

	return result, nil
}
