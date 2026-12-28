# Changelog

## v0.1.0 (2026-12-28)

First release.

- Businesses: `ListBusinesses`, `GetBusiness`.
- Ratings: `GetStats`, `GetPeriodSummary`, `CountNeedsReply`.
- Reviews: `ListReviews` (filters, cursor paging), `GetReview`, `ReplyToReview`, `DraftReply`.
- Review Generation: `SendReviewRequest` (email by default, idempotent per `ExternalRef`).
- Webhooks: `ListWebhooks`, `CreateWebhook`, `DeleteWebhook`, `VerifySignature`.
- Review widgets: `ListWidgets`, `CreateWidget`, `GetWidget`, `UpdateWidget`, `DeleteWidget`.
