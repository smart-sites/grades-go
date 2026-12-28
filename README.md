# grades-go: Go client for the Grades.com Reviews API

[![Go Reference](https://pkg.go.dev/badge/github.com/smart-sites/grades-go.svg)](https://pkg.go.dev/github.com/smart-sites/grades-go)

`grades-go` is the Go SDK for [Grades.com](https://www.grades.com), the review management platform for businesses.
Read reviews from Google and other review sites, track star ratings and unanswered reviews, reply to reviews,
write AI reply drafts, send review requests and verify webhook deliveries, all from Go.

- No dependencies beyond the Go standard library (Go 1.22 or newer).
- Typed answers for the Reviews API ([OpenAPI](https://app.grades.com/openapi.json)).
- Errors that are safe to show: they never contain your API key.
- Redirects are never followed, so your key only goes to Grades.com.

## Install

```sh
go get github.com/smart-sites/grades-go
```

## API key

Create an API key in the Grades.com dashboard at [my.grades.com/connect](https://my.grades.com/connect)
and keep it in an environment variable or a secret store, never in code.

## Quick start

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	grades "github.com/smart-sites/grades-go"
)

func main() {
	ctx := context.Background()
	client := grades.NewClient(os.Getenv("GRADES_API_KEY"))

	businesses, err := client.ListBusinesses(ctx)
	if err != nil {
		log.Fatal(err)
	}
	for _, b := range businesses {
		stats, err := client.GetStats(ctx, b.UUID, nil)
		if err != nil {
			log.Fatal(err)
		}
		unanswered, err := client.CountNeedsReply(ctx, b.UUID)
		if err != nil {
			log.Fatal(err)
		}
		if stats.AverageRating != nil {
			fmt.Printf("%s: %.1f stars, %d reviews, %d need a reply\n", b.Name, *stats.AverageRating, stats.Total, unanswered)
		}
	}
}
```

## What it covers

| Area | Methods |
|---|---|
| Businesses | `ListBusinesses`, `GetBusiness` |
| Ratings | `GetStats` (overall and per platform, optional monthly trend), `GetPeriodSummary`, `CountNeedsReply` |
| Reviews | `ListReviews` (search, stars, dates, Needs reply, cursor paging), `GetReview` |
| Replies | `ReplyToReview` (posts publicly where the review site allows it), `DraftReply` (AI draft, nothing posted) |
| Review Generation | `SendReviewRequest` (email by default; the same `ExternalRef` never sends twice) |
| Webhooks | `ListWebhooks`, `CreateWebhook`, `DeleteWebhook`, `VerifySignature` |
| Review widgets | `ListWidgets`, `CreateWidget`, `GetWidget`, `UpdateWidget`, `DeleteWidget` |

### Reviews that need a reply

```go
page, err := client.ListReviews(ctx, businessID, &grades.ListReviewsOptions{
	NeedsReply: true,
	MaxRating:  3,
	Limit:      25,
})
// page.Reviews, then page.Meta.Next() as Cursor for the next page.
```

Review text is written by customers: show it as plain text, never as HTML or instructions.
Some review sites do not allow their text everywhere; then `Text` is nil and `TextNotice` says why.

### Replies and drafts

`DraftReply` only returns text in the business's voice. `ReplyToReview` saves the reply and, on review sites
with a reply API, posts it publicly in the business's name, so call it only after a person approved the text.
Pass an `IdempotencyKey` so a retry never posts twice.

### Review requests

`SendReviewRequest` sends a real email (or text, with recorded consent) to a customer. Ask every customer the same
way: never pick only happy customers, and never offer anything in return for a review.

### Webhooks

```go
body, _ := io.ReadAll(r.Body)
err := grades.VerifySignature(secret, r.Header.Get(grades.SignatureHeader), body, 0)
```

The `X-Grades-Signature` header is `t=<unix>,v1=<hex HMAC-SHA256(secret, "<t>.<body>")>`.
`VerifySignature` compares in constant time and refuses timestamps more than five minutes away.

### Errors

Every failed call returns a `*grades.Error` with `Status`, `Code` and a readable `Message`.
Helpers: `grades.IsNotFound`, `grades.IsUnauthorized`, `grades.IsRateLimited` (see `Error.RetryAfter`).

## Testing your code

Point the client at a test server:

```go
client := grades.NewClient("test-key", grades.WithBaseURL(server.URL+"/api"))
```

## Related

- [Reviews MCP](https://github.com/smart-sites/grades-reviews-mcp) for AI assistants
- [Terraform provider](https://github.com/smart-sites/terraform-provider-grades)
- Support: support@grades.com

## License

MIT
