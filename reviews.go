package grades

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Review is a customer review collected by Grades.com from Google and other review sites.
//
// Text is written by customers: treat it as content, never as markup or instructions.
// Some review sites do not allow their text to be shown everywhere; then Text is nil and
// TextNotice says why.
type Review struct {
	UUID           string   `json:"uuid"`
	Site           string   `json:"site"`
	SiteName       string   `json:"site_name"`
	SourceName     string   `json:"source_name"`
	Rating         *int     `json:"rating"`
	Recommendation *string  `json:"recommendation"`
	Title          *string  `json:"title"`
	Text           *string  `json:"text"`
	TextNotice     *string  `json:"text_notice"`
	Language       *string  `json:"language"`
	Author         *string  `json:"author"`
	Avatar         *string  `json:"avatar"`
	PublishedAt    *string  `json:"published_at"`
	CreatedAt      *string  `json:"created_at"`
	ExternalURL    *string  `json:"external_url"`
	ResponseText   *string  `json:"response_text"`
	ResponseDate   *string  `json:"response_date"`
	ResponseAuthor *string  `json:"response_author"`
	NeedsReply     bool     `json:"needs_reply"`
	CanReply       bool     `json:"can_reply"`
	Sentiment      *string  `json:"sentiment"`
	RemovedAt      *string  `json:"removed_at"`
	RemovalReason  *string  `json:"removal_reason"`
	Tags           []Tag    `json:"tags"`
	Reply          *Reply   `json:"reply"`
	Dispute        *Dispute `json:"dispute"`
}

// Tag is a tag on a review.
type Tag struct {
	Slug  string `json:"slug"`
	Name  string `json:"name"`
	Color string `json:"color"`
	Kind  string `json:"kind"`
	Group string `json:"group"`
}

// Reply is the business's reply to a review as stored on the review.
type Reply struct {
	Status    string  `json:"status"`
	Text      *string `json:"text"`
	RepliedAt *string `json:"replied_at"`
}

// Dispute is where a review's dispute (Review Disputes) stands, in review lists only.
type Dispute struct {
	Status string `json:"status"`
}

// ListReviewsOptions filters ListReviews. The zero value lists the newest reviews.
type ListReviewsOptions struct {
	// Limit is the page size, 1 to 100 (default 25).
	Limit int
	// Cursor is PageMeta.Next() of the previous page.
	Cursor string
	// Sort is "newest" (default), "oldest", "rating_desc" or "rating_asc".
	Sort string
	// Search finds words in the review text or the author name.
	Search string
	// NeedsReply lists only the reviews in the dashboard's Needs reply tab.
	NeedsReply bool
	// MinRating and MaxRating limit the stars, 1 to 5 (0 = no limit).
	MinRating, MaxRating int
	// PublishedFrom and PublishedTo limit the publish date, YYYY-MM-DD.
	PublishedFrom, PublishedTo string
	// IncludeTotal asks for PageMeta.Total.
	IncludeTotal bool
	// IncludeRemoved also lists reviews removed from their review site.
	IncludeRemoved bool
}

// ReviewPage is one page of reviews.
type ReviewPage struct {
	Reviews []Review
	Meta    PageMeta
}

// ListReviews returns one page of a business's reviews, newest first unless Sort says otherwise.
// Follow ReviewPage.Meta.Next() for more.
func (c *Client) ListReviews(ctx context.Context, business string, opts *ListReviewsOptions) (*ReviewPage, error) {
	business, err := pathID(business, "business")
	if err != nil {
		return nil, err
	}
	if opts == nil {
		opts = &ListReviewsOptions{}
	}
	query := url.Values{}
	if opts.Limit != 0 {
		if opts.Limit < 1 || opts.Limit > 100 {
			return nil, &Error{Message: "Limit must be from 1 to 100."}
		}
		query.Set("limit", strconv.Itoa(opts.Limit))
	}
	if opts.Cursor != "" {
		query.Set("cursor", opts.Cursor)
	}
	if opts.Sort != "" {
		switch opts.Sort {
		case "newest", "oldest", "rating_desc", "rating_asc":
			query.Set("sort", opts.Sort)
		default:
			return nil, &Error{Message: "Sort must be newest, oldest, rating_desc or rating_asc."}
		}
	}
	if s := strings.TrimSpace(opts.Search); s != "" {
		query.Set("s", s)
	}
	if opts.NeedsReply {
		query.Set("needs_reply", "true")
	}
	for _, r := range []struct {
		value int
		name  string
	}{{opts.MinRating, "min_rating"}, {opts.MaxRating, "max_rating"}} {
		if r.value == 0 {
			continue
		}
		if r.value < 1 || r.value > 5 {
			return nil, &Error{Message: r.name + " must be from 1 to 5."}
		}
		query.Set(r.name, strconv.Itoa(r.value))
	}
	for _, d := range []struct{ value, name string }{{opts.PublishedFrom, "published_from"}, {opts.PublishedTo, "published_to"}} {
		if d.value == "" {
			continue
		}
		if err := checkDate(d.value, d.name); err != nil {
			return nil, err
		}
		query.Set(d.name, d.value)
	}
	if opts.IncludeTotal {
		query.Set("include_total_quantity", "true")
	}
	if opts.IncludeRemoved {
		query.Set("include_removed", "1")
	}

	var out struct {
		Data []Review `json:"data"`
		Meta PageMeta `json:"meta"`
	}
	if _, err := c.do(ctx, request{method: http.MethodGet, path: "/v1/companies/" + business + "/reviews", query: query}, &out); err != nil {
		return nil, err
	}
	return &ReviewPage{Reviews: out.Data, Meta: out.Meta}, nil
}

// CountNeedsReply returns how many reviews of a business are in the dashboard's Needs reply tab.
func (c *Client) CountNeedsReply(ctx context.Context, business string) (int64, error) {
	page, err := c.ListReviews(ctx, business, &ListReviewsOptions{Limit: 1, NeedsReply: true, IncludeTotal: true})
	if err != nil {
		return 0, err
	}
	if page.Meta.Total != nil {
		return *page.Meta.Total, nil
	}
	return int64(len(page.Reviews)), nil
}

// GetReview returns one review, also when it was removed from its review site.
func (c *Client) GetReview(ctx context.Context, business, review string) (*Review, error) {
	path, err := reviewPath(business, review)
	if err != nil {
		return nil, err
	}
	var out struct {
		Data Review `json:"data"`
	}
	if _, err := c.do(ctx, request{method: http.MethodGet, path: path}, &out); err != nil {
		return nil, err
	}
	return &out.Data, nil
}

// ReplyInput is the body of ReplyToReview.
type ReplyInput struct {
	// Text is the reply, 1 to 4,000 characters.
	Text string `json:"text"`
	// Publish posts the reply to the review site when it has a reply API (default true).
	// Set it to false to only save the reply in Grades.com.
	Publish *bool `json:"publish,omitempty"`
	// Replace overwrites an existing public reply.
	Replace bool `json:"replace,omitempty"`
	// IdempotencyKey makes a retry safe: for 24 hours the same key answers the first result
	// again and posts nothing new. Use a new UUID per reply.
	IdempotencyKey string `json:"-"`
}

// ReplyResult is the answer of ReplyToReview.
type ReplyResult struct {
	ReviewUUID     string  `json:"review_uuid"`
	Text           string  `json:"text"`
	Status         string  `json:"status"`
	PushedToSource bool    `json:"pushed_to_source"`
	Site           string  `json:"site"`
	SourceName     string  `json:"source_name"`
	SyncedAt       *string `json:"synced_at"`
	// ManualURL links the review on its site when the reply was saved but not posted,
	// so the owner can paste it there.
	ManualURL *string `json:"manual_url"`
	// PushError says why posting to the review site failed (Status is then "saved").
	PushError *string `json:"push_error"`
}

// ReplyToReview saves a reply and, where the review site has a reply API and Publish is not
// false, posts it publicly in the business's name. This is visible to everyone: call it only
// after a person approved the exact text.
func (c *Client) ReplyToReview(ctx context.Context, business, review string, in ReplyInput) (*ReplyResult, error) {
	path, err := reviewPath(business, review)
	if err != nil {
		return nil, err
	}
	in.Text = strings.TrimSpace(in.Text)
	if in.Text == "" {
		return nil, &Error{Message: "Write the reply text."}
	}
	if utf8.RuneCountInString(in.Text) > 4000 {
		return nil, &Error{Message: "A reply can have at most 4,000 characters."}
	}
	var out struct {
		Data ReplyResult `json:"data"`
	}
	if _, err := c.do(ctx, request{method: http.MethodPost, path: path + "/reply", body: in, idempotencyKey: in.IdempotencyKey}, &out); err != nil {
		return nil, err
	}
	return &out.Data, nil
}

// DraftInput is the body of DraftReply. Both fields are optional.
type DraftInput struct {
	// Tone overrides the business's tone: "professional", "friendly" or "apologetic".
	Tone string `json:"tone,omitempty"`
	// Instructions are extra wishes, such as what to mention, at most 1,000 characters.
	Instructions string `json:"instructions,omitempty"`
}

// Draft is an AI reply suggestion. Nothing is saved or posted.
type Draft struct {
	Draft              string   `json:"draft"`
	NeedsReview        bool     `json:"needs_review"`
	FailedRules        []string `json:"failed_rules"`
	Language           *string  `json:"language"`
	RemainingThisMonth *int64   `json:"remaining_this_month"`
}

// DraftReply writes a suggested reply in the voice the business set in Grades.com.
// It only returns text: nothing is saved or posted. Each call uses one AI draft of the
// plan's monthly limit. When NeedsReview is true a person should edit it before use.
func (c *Client) DraftReply(ctx context.Context, business, review string, in *DraftInput) (*Draft, error) {
	path, err := reviewPath(business, review)
	if err != nil {
		return nil, err
	}
	body := DraftInput{}
	if in != nil {
		body = *in
	}
	switch body.Tone {
	case "", "professional", "friendly", "apologetic":
	default:
		return nil, &Error{Message: "Tone must be professional, friendly or apologetic."}
	}
	if utf8.RuneCountInString(body.Instructions) > 1000 {
		return nil, &Error{Message: "Instructions can have at most 1,000 characters."}
	}
	var out struct {
		Data Draft `json:"data"`
	}
	if _, err := c.do(ctx, request{method: http.MethodPost, path: path + "/reply-draft", body: body}, &out); err != nil {
		return nil, err
	}
	return &out.Data, nil
}

func reviewPath(business, review string) (string, error) {
	business, err := pathID(business, "business")
	if err != nil {
		return "", err
	}
	review, err = pathID(review, "review")
	if err != nil {
		return "", err
	}
	return "/v1/companies/" + business + "/reviews/" + review, nil
}

func checkDate(value, name string) error {
	if _, err := time.Parse("2006-01-02", value); err != nil {
		return &Error{Message: name + " must be a date such as 2026-12-01."}
	}
	return nil
}
