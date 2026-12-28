package grades

import (
	"context"
	"net/http"
	"net/mail"
	"strings"
)

// Contact is the customer a review request goes to.
type Contact struct {
	Email string `json:"email,omitempty"`
	Name  string `json:"name,omitempty"`
	Phone string `json:"phone,omitempty"`
}

// ReviewRequestInput is the body of SendReviewRequest (Review Generation).
//
// Ask every customer the same way: never send requests only to customers you expect to be
// happy, and never offer anything in return for a review.
type ReviewRequestInput struct {
	// Contact is the customer. Email is required for the email channel.
	Contact Contact `json:"contact"`
	// Channels is "email" (default) and/or "sms". Texts need the customer's recorded consent
	// and a plan that includes them.
	Channels []string `json:"channels,omitempty"`
	// Campaign is a campaign uuid or "default".
	Campaign string `json:"campaign,omitempty"`
	// ExternalRef is a stable reference such as an order or job number, at most 100
	// characters. The same reference never sends twice.
	ExternalRef string `json:"external_ref,omitempty"`
	// DelayMinutes waits before sending, 0 to 43200 (30 days).
	DelayMinutes int `json:"delay_minutes,omitempty"`
	// IdempotencyKey makes a retry safe (24 hours). Use a new UUID per send.
	IdempotencyKey string `json:"-"`
}

// ReviewRequest is a review request and where it stands.
type ReviewRequest struct {
	ID          string   `json:"id"`
	Status      string   `json:"status"`
	Held        bool     `json:"held"`
	HeldReason  *string  `json:"held_reason"`
	HeldMessage *string  `json:"held_message"`
	StopReason  *string  `json:"stop_reason"`
	Channels    []string `json:"channels"`
	ExternalRef *string  `json:"external_ref"`
	NextSendAt  *string  `json:"next_send_at"`
	ClickedAt   *string  `json:"clicked_at"`
	ReviewedAt  *string  `json:"reviewed_at"`
	CreatedAt   *string  `json:"created_at"`
	Contact     *struct {
		ID    string  `json:"id"`
		Name  *string `json:"name"`
		Email *string `json:"email"`
		Phone *string `json:"phone"`
	} `json:"contact"`
}

// SentReviewRequest is the answer of SendReviewRequest.
type SentReviewRequest struct {
	Request ReviewRequest
	// Existing is true when ExternalRef was already used: nothing new was sent.
	Existing bool
}

// SendReviewRequest asks one real customer of the business to leave a review, by email
// unless Channels says otherwise. This sends a real message: call it only when a person
// asked to send it to this customer.
func (c *Client) SendReviewRequest(ctx context.Context, business string, in ReviewRequestInput) (*SentReviewRequest, error) {
	business, err := pathID(business, "business")
	if err != nil {
		return nil, err
	}
	in.Contact.Email = strings.TrimSpace(in.Contact.Email)
	in.Contact.Name = strings.TrimSpace(in.Contact.Name)
	in.Contact.Phone = strings.TrimSpace(in.Contact.Phone)
	if len(in.Channels) == 0 {
		in.Channels = []string{"email"}
	}
	for _, ch := range in.Channels {
		switch ch {
		case "email":
			if addr, err := mail.ParseAddress(in.Contact.Email); err != nil || addr.Address != in.Contact.Email || len(in.Contact.Email) > 254 {
				return nil, &Error{Message: "Enter the customer's email address."}
			}
		case "sms":
			if in.Contact.Phone == "" {
				return nil, &Error{Message: "Enter the customer's phone number for a text."}
			}
		default:
			return nil, &Error{Message: "Channels must be email or sms."}
		}
	}
	if len(in.ExternalRef) > 100 {
		return nil, &Error{Message: "ExternalRef can have at most 100 characters."}
	}
	if in.DelayMinutes < 0 || in.DelayMinutes > 43200 {
		return nil, &Error{Message: "DelayMinutes must be from 0 to 43200."}
	}
	var out struct {
		Data ReviewRequest `json:"data"`
		Meta struct {
			Existing bool `json:"existing"`
		} `json:"meta"`
	}
	r := request{method: http.MethodPost, path: "/v1/companies/" + business + "/review-requests", body: in, idempotencyKey: in.IdempotencyKey}
	if _, err := c.do(ctx, r, &out); err != nil {
		return nil, err
	}
	return &SentReviewRequest{Request: out.Data, Existing: out.Meta.Existing}, nil
}
