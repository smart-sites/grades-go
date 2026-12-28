// Package grades is a Go client for the Grades.com Reviews API.
//
// It reads the reviews, ratings and review statistics of the businesses an API key can reach,
// replies to reviews, writes AI reply drafts, sends review requests (Review Generation),
// manages webhook endpoints and saved review widgets, and verifies webhook signatures.
//
// Create an API key in the Grades.com dashboard at https://my.grades.com/connect.
// The full API reference is https://app.grades.com/openapi.json.
//
//	client := grades.NewClient(os.Getenv("GRADES_API_KEY"))
//	businesses, err := client.ListBusinesses(ctx)
package grades

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Version is the version of this module, sent in the User-Agent header.
const Version = "0.1.0"

// DefaultBaseURL is the Grades.com API. Request paths start with /v1.
const DefaultBaseURL = "https://app.grades.com/api"

// KeyMessage tells the user where API keys come from.
const KeyMessage = "Add a valid Grades.com API key. Create one at https://my.grades.com/connect."

const maxBody = 10 << 20

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// IsUUID reports whether s is a UUID such as the ids Grades.com returns.
func IsUUID(s string) bool { return uuidPattern.MatchString(s) }

// Client calls the Grades.com API with a secret API key or an OAuth access token.
// A Client is safe for concurrent use.
type Client struct {
	baseURL   string
	apiKey    string
	userAgent string
	http      *http.Client
}

// Option changes a Client.
type Option func(*Client)

// WithBaseURL points the client at another API root (for tests). The default is DefaultBaseURL.
func WithBaseURL(baseURL string) Option {
	return func(c *Client) { c.baseURL = strings.TrimRight(baseURL, "/") }
}

// WithHTTPClient sets the HTTP client. The client should not follow redirects: an API answer
// is never a redirect, and following one could send the key elsewhere.
func WithHTTPClient(h *http.Client) Option {
	return func(c *Client) { c.http = h }
}

// WithUserAgent prefixes the User-Agent header, for example "my-app/1.2".
func WithUserAgent(ua string) Option {
	return func(c *Client) {
		if ua = strings.TrimSpace(ua); ua != "" {
			c.userAgent = ua + " " + c.userAgent
		}
	}
}

// NewClient returns a client for the API key.
func NewClient(apiKey string, opts ...Option) *Client {
	c := &Client{
		baseURL:   DefaultBaseURL,
		apiKey:    strings.TrimSpace(apiKey),
		userAgent: "grades-go/" + Version,
		http: &http.Client{
			Timeout: 60 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// Error is an answer from Grades.com that is not a success, or a problem found before sending.
// Message is safe to show to a person; it never contains the API key.
type Error struct {
	// Status is the HTTP status, 0 when the request was not sent.
	Status int
	// Code is the machine-readable code of the problem, such as "plan_upgrade_required", when given.
	Code string
	// Message is the human-readable explanation.
	Message string
	// RetryAfter is the Retry-After header of a 429 or 409 answer, empty otherwise.
	RetryAfter string
}

func (e *Error) Error() string {
	if e.Status == 0 {
		return e.Message
	}
	return fmt.Sprintf("%s (Grades.com, error %d)", e.Message, e.Status)
}

// IsNotFound reports whether err is a 404 from Grades.com.
func IsNotFound(err error) bool { return statusOf(err) == http.StatusNotFound }

// IsUnauthorized reports whether err is a 401 from Grades.com (missing, wrong or revoked key).
func IsUnauthorized(err error) bool { return statusOf(err) == http.StatusUnauthorized }

// IsRateLimited reports whether err is a 429 from Grades.com.
func IsRateLimited(err error) bool { return statusOf(err) == http.StatusTooManyRequests }

func statusOf(err error) int {
	var apiErr *Error
	if errors.As(err, &apiErr) {
		return apiErr.Status
	}
	return 0
}

type request struct {
	method         string
	path           string
	query          url.Values
	body           any
	idempotencyKey string
}

func (c *Client) do(ctx context.Context, r request, out any) (int, error) {
	if c.apiKey == "" || strings.ContainsAny(c.apiKey, " \t\r\n") {
		return 0, &Error{Message: KeyMessage}
	}

	target := c.baseURL + r.path
	if len(r.query) > 0 {
		target += "?" + r.query.Encode()
	}

	var reader io.Reader
	if r.body != nil {
		raw, err := json.Marshal(r.body)
		if err != nil {
			return 0, err
		}
		reader = bytes.NewReader(raw)
	}

	req, err := http.NewRequestWithContext(ctx, r.method, target, reader)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.userAgent)
	if r.body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if r.idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", r.idempotencyKey)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		return 0, &Error{Message: "Could not reach Grades.com: " + scrub(err.Error(), c.apiKey)}
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return resp.StatusCode, &Error{Status: resp.StatusCode, Message: "Could not read the answer from Grades.com."}
	}

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		if out != nil && len(bytes.TrimSpace(raw)) > 0 {
			if err := json.Unmarshal(raw, out); err != nil {
				return resp.StatusCode, &Error{Status: resp.StatusCode, Message: "Grades.com sent an answer this client could not read."}
			}
		}
		return resp.StatusCode, nil
	}

	var problem struct {
		Title  string              `json:"title"`
		Detail string              `json:"detail"`
		Code   string              `json:"code"`
		Errors map[string][]string `json:"errors"`
	}
	_ = json.Unmarshal(raw, &problem)

	message := problem.Detail
	if message == "" {
		message = problem.Title
	}
	for field, list := range problem.Errors {
		if len(list) > 0 {
			message = strings.TrimSpace(message + " " + field + ": " + strings.Join(list, " "))
		}
	}
	switch {
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		message = "Grades.com answered with a redirect, which this client does not follow."
	case message == "" && resp.StatusCode == http.StatusUnauthorized:
		message = KeyMessage
	case message == "":
		message = "The request did not work."
	}
	retryAfter := ""
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusConflict {
		retryAfter = resp.Header.Get("Retry-After")
		if retryAfter != "" && resp.StatusCode == http.StatusTooManyRequests {
			message += " Try again in " + retryAfter + " seconds."
		}
	}
	if len(message) > 1000 {
		message = message[:1000]
	}

	return resp.StatusCode, &Error{
		Status:     resp.StatusCode,
		Code:       problem.Code,
		Message:    scrub(message, c.apiKey),
		RetryAfter: retryAfter,
	}
}

func scrub(s, secret string) string {
	if secret == "" {
		return s
	}
	return strings.ReplaceAll(s, secret, "***")
}

func pathID(value, what string) (string, error) {
	if !IsUUID(value) {
		return "", &Error{Message: fmt.Sprintf("%s must be an ID such as 8a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d, got %q.", what, value)}
	}
	return strings.ToLower(value), nil
}

// PageMeta is the paging information of a list answer.
type PageMeta struct {
	Limit      int     `json:"limit"`
	NextCursor *string `json:"next_cursor"`
	HasMore    bool    `json:"has_more"`
	// Total is set only when the request asked for it (IncludeTotal).
	Total *int64 `json:"total"`
}

// Next returns the cursor of the next page, or "" when this is the last page.
func (m PageMeta) Next() string {
	if m.NextCursor == nil {
		return ""
	}
	return *m.NextCursor
}
