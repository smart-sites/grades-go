package grades

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// SignatureHeader is the header that carries the signature of a webhook delivery.
const SignatureHeader = "X-Grades-Signature"

// Webhook is a webhook endpoint. Secret is set only in the answer of CreateWebhook.
type Webhook struct {
	ID              string   `json:"id"`
	URL             string   `json:"url"`
	Events          []string `json:"events"`
	Company         *string  `json:"company"`
	Scope           string   `json:"scope"`
	Active          bool     `json:"active"`
	Description     *string  `json:"description"`
	FailureCount    int64    `json:"failure_count"`
	DisabledAt      *string  `json:"disabled_at"`
	LastDeliveredAt *string  `json:"last_delivered_at"`
	CreatedAt       string   `json:"created_at"`
	Secret          *string  `json:"secret"`
}

// WebhookInput is the body of CreateWebhook.
type WebhookInput struct {
	// URL is an https address on a public host.
	URL string `json:"url"`
	// Events such as "review.created" and "review.replied"; empty means all events.
	Events []string `json:"events,omitempty"`
	// Company is the uuid of the business whose events the endpoint gets.
	Company     string `json:"company"`
	Description string `json:"description,omitempty"`
}

// ListWebhooks returns the caller's webhook endpoints.
func (c *Client) ListWebhooks(ctx context.Context) ([]Webhook, error) {
	var out struct {
		Data []Webhook `json:"data"`
	}
	if _, err := c.do(ctx, request{method: http.MethodGet, path: "/v1/webhooks"}, &out); err != nil {
		return nil, err
	}
	return out.Data, nil
}

// CreateWebhook registers an endpoint. Keep the returned Secret: it is shown only once and
// verifies deliveries (VerifySignature). existing is true when the caller already had an
// endpoint for the same business, URL and events; then there is no Secret.
func (c *Client) CreateWebhook(ctx context.Context, in WebhookInput) (hook *Webhook, existing bool, err error) {
	if !strings.HasPrefix(in.URL, "https://") {
		return nil, false, &Error{Message: "The webhook URL must start with https://."}
	}
	if _, err := pathID(in.Company, "company"); err != nil {
		return nil, false, err
	}
	var out struct {
		Data Webhook `json:"data"`
		Meta struct {
			Existing bool `json:"existing"`
		} `json:"meta"`
	}
	status, err := c.do(ctx, request{method: http.MethodPost, path: "/v1/webhooks", body: in}, &out)
	if err != nil {
		return nil, false, err
	}
	return &out.Data, status == http.StatusOK || out.Meta.Existing, nil
}

// DeleteWebhook deletes an endpoint and its delivery log.
func (c *Client) DeleteWebhook(ctx context.Context, id string) error {
	id, err := pathID(id, "webhook")
	if err != nil {
		return err
	}
	_, err = c.do(ctx, request{method: http.MethodDelete, path: "/v1/webhooks/" + id}, nil)
	return err
}

// Errors returned by VerifySignature.
var (
	ErrSignatureMissing  = errors.New("grades: webhook signature header is missing or malformed")
	ErrSignatureMismatch = errors.New("grades: webhook signature does not match")
	ErrSignatureExpired  = errors.New("grades: webhook signature timestamp is outside the tolerance")
)

// DefaultTolerance is how far a delivery's timestamp may be from now in VerifySignature.
const DefaultTolerance = 5 * time.Minute

// VerifySignature checks the X-Grades-Signature header of a webhook delivery against the
// raw request body and the endpoint's secret. The header has the form
// "t=<unix seconds>,v1=<hex HMAC-SHA256(secret, "<t>.<body>")>".
//
// tolerance limits replay: a timestamp further than tolerance from now is refused
// (0 means DefaultTolerance, a negative value skips the check). Pass the body exactly as
// received, before any JSON decoding.
func VerifySignature(secret string, header string, body []byte, tolerance time.Duration) error {
	return verifySignatureAt(secret, header, body, tolerance, time.Now())
}

func verifySignatureAt(secret, header string, body []byte, tolerance time.Duration, now time.Time) error {
	if secret == "" {
		return ErrSignatureMismatch
	}
	var ts string
	var sigs []string
	for _, part := range strings.Split(header, ",") {
		key, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		switch key {
		case "t":
			ts = value
		case "v1":
			sigs = append(sigs, value)
		}
	}
	if ts == "" || len(sigs) == 0 {
		return ErrSignatureMissing
	}
	unix, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return ErrSignatureMissing
	}
	if tolerance == 0 {
		tolerance = DefaultTolerance
	}
	if tolerance > 0 {
		diff := now.Sub(time.Unix(unix, 0))
		if diff < 0 {
			diff = -diff
		}
		if diff > tolerance {
			return ErrSignatureExpired
		}
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts))
	mac.Write([]byte("."))
	mac.Write(body)
	want := mac.Sum(nil)
	for _, sig := range sigs {
		got, err := hex.DecodeString(sig)
		if err == nil && hmac.Equal(got, want) {
			return nil
		}
	}
	return ErrSignatureMismatch
}
