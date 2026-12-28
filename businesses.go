package grades

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
)

// Business is a business location in Grades.com (a "company" in the API).
type Business struct {
	UUID             string  `json:"uuid"`
	Name             string  `json:"name"`
	LocationNickname *string `json:"location_nickname"`
	Slug             string  `json:"slug"`
	Website          *string `json:"website"`
	Phone            *string `json:"phone"`
	Timezone         *string `json:"timezone"`
	Role             *string `json:"role"`
	LocationsCount   int64   `json:"locations_count"`
	Address          *struct {
		Line1   *string `json:"line1"`
		Line2   *string `json:"line2"`
		Unit    *string `json:"unit"`
		City    *string `json:"city"`
		State   *string `json:"state"`
		Zip     *string `json:"zip"`
		Country *string `json:"country"`
	} `json:"address"`
	HQCompany *struct {
		UUID string `json:"uuid"`
		Name string `json:"name"`
	} `json:"hq_company"`
}

// ListBusinesses returns every business the key can reach (GET /v1/companies, all pages).
func (c *Client) ListBusinesses(ctx context.Context) ([]Business, error) {
	var all []Business
	cursor := ""
	for page := 0; page < 100; page++ {
		query := url.Values{"limit": {"100"}}
		if cursor != "" {
			query.Set("cursor", cursor)
		}
		var out struct {
			Data []Business `json:"data"`
			Meta PageMeta   `json:"meta"`
		}
		if _, err := c.do(ctx, request{method: http.MethodGet, path: "/v1/companies", query: query}, &out); err != nil {
			return nil, err
		}
		all = append(all, out.Data...)
		next := out.Meta.Next()
		if next == "" || next == cursor {
			break
		}
		cursor = next
	}
	return all, nil
}

// GetBusiness returns one business (GET /v1/companies/{company}).
func (c *Client) GetBusiness(ctx context.Context, business string) (*Business, error) {
	business, err := pathID(business, "business")
	if err != nil {
		return nil, err
	}
	var out struct {
		Data Business `json:"data"`
	}
	if _, err := c.do(ctx, request{method: http.MethodGet, path: "/v1/companies/" + business}, &out); err != nil {
		return nil, err
	}
	return &out.Data, nil
}

// RatingStats is a review count with the average rating and the count per star ("1" to "5").
type RatingStats struct {
	Total         int64            `json:"total"`
	AverageRating *float64         `json:"average_rating"`
	Ratings       map[string]int64 `json:"ratings"`
}

// PlatformStats is the rating of one review platform, such as Google.
type PlatformStats struct {
	RatingStats
	Platform     string   `json:"platform"`
	Name         string   `json:"name"`
	Sources      []string `json:"sources"`
	ReviewsTotal int64    `json:"reviews_total"`
}

// TrendMonth is the rating of one calendar month.
type TrendMonth struct {
	Month         string   `json:"month"`
	Total         int64    `json:"total"`
	AverageRating *float64 `json:"average_rating"`
}

// Stats is the overall rating of a business (GET /v1/companies/{company}/stats).
type Stats struct {
	RatingStats
	ReviewsTotal int64           `json:"reviews_total"`
	ComputedAt   *string         `json:"computed_at"`
	Timezone     string          `json:"timezone"`
	ByPlatform   []PlatformStats `json:"by_platform"`
	Trend        []TrendMonth    `json:"trend"`
}

// StatsOptions narrows GetStats. The zero value asks for all platforms and no trend.
type StatsOptions struct {
	// Source limits the numbers to one review platform, such as "google".
	Source string
	// Months adds a monthly trend of this many months (0 = no trend).
	Months int
}

// GetStats returns the overall rating, review count and per-platform ratings of a business.
func (c *Client) GetStats(ctx context.Context, business string, opts *StatsOptions) (*Stats, error) {
	business, err := pathID(business, "business")
	if err != nil {
		return nil, err
	}
	query := url.Values{}
	if opts != nil {
		if opts.Source != "" {
			query.Set("source", opts.Source)
		}
		if opts.Months > 0 {
			query.Set("months", strconv.Itoa(opts.Months))
		}
	}
	var out struct {
		Data Stats `json:"data"`
	}
	if _, err := c.do(ctx, request{method: http.MethodGet, path: "/v1/companies/" + business + "/stats", query: query}, &out); err != nil {
		return nil, err
	}
	return &out.Data, nil
}

// PeriodPlatform is one review platform in a PeriodSummary.
type PeriodPlatform struct {
	Platform      string   `json:"platform"`
	Name          string   `json:"name"`
	Sources       []string `json:"sources"`
	Count         int64    `json:"count"`
	AverageRating *float64 `json:"average_rating"`
	Responded     int64    `json:"responded"`
	Unanswered    int64    `json:"unanswered"`
}

// PeriodSummary is what a business got in a period (GET /v1/companies/{company}/stats/period).
type PeriodSummary struct {
	From          string           `json:"from"`
	To            string           `json:"to"`
	Timezone      string           `json:"timezone"`
	Total         int64            `json:"total"`
	AverageRating *float64         `json:"average_rating"`
	Responded     int64            `json:"responded"`
	Unanswered    int64            `json:"unanswered"`
	ByRating      map[string]int64 `json:"by_rating"`
	ByPlatform    []PeriodPlatform `json:"by_platform"`
}

// GetPeriodSummary returns the reviews published from one day to another (YYYY-MM-DD, both
// included, at most 366 days, in the business's time zone): count, average, count per star,
// replied and unanswered.
func (c *Client) GetPeriodSummary(ctx context.Context, business, from, to string) (*PeriodSummary, error) {
	business, err := pathID(business, "business")
	if err != nil {
		return nil, err
	}
	if err := checkDate(from, "from"); err != nil {
		return nil, err
	}
	if err := checkDate(to, "to"); err != nil {
		return nil, err
	}
	var out struct {
		Data PeriodSummary `json:"data"`
	}
	query := url.Values{"from": {from}, "to": {to}}
	if _, err := c.do(ctx, request{method: http.MethodGet, path: "/v1/companies/" + business + "/stats/period", query: query}, &out); err != nil {
		return nil, err
	}
	return &out.Data, nil
}
