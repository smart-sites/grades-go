package grades_test

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"

	grades "github.com/smart-sites/grades-go"
)

// Print the rating, review count and unanswered reviews of every business the key can reach.
func Example() {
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
		rating := "no rating yet"
		if stats.AverageRating != nil {
			rating = fmt.Sprintf("%.1f stars", *stats.AverageRating)
		}
		fmt.Printf("%s: %s, %d reviews, %d need a reply\n", b.Name, rating, stats.Total, unanswered)
	}
}

// List the newest low-star reviews that still need a reply.
func ExampleClient_ListReviews() {
	ctx := context.Background()
	client := grades.NewClient(os.Getenv("GRADES_API_KEY"))

	page, err := client.ListReviews(ctx, "8a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d", &grades.ListReviewsOptions{
		NeedsReply: true,
		MaxRating:  3,
		Limit:      10,
	})
	if err != nil {
		log.Fatal(err)
	}
	for _, r := range page.Reviews {
		text := ""
		if r.Text != nil {
			text = *r.Text
		} else if r.TextNotice != nil {
			text = *r.TextNotice
		}
		fmt.Println(r.SourceName, r.UUID, text)
	}
	if next := page.Meta.Next(); next != "" {
		fmt.Println("more reviews: pass Cursor", next)
	}
}

// Check the signature of a webhook delivery before trusting it.
func ExampleVerifySignature() {
	secret := os.Getenv("GRADES_WEBHOOK_SECRET")
	http.HandleFunc("/grades", func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			http.Error(w, "bad body", http.StatusBadRequest)
			return
		}
		if err := grades.VerifySignature(secret, r.Header.Get(grades.SignatureHeader), body, 0); err != nil {
			http.Error(w, "bad signature", http.StatusUnauthorized)
			return
		}
		// Decode body (event, data) and handle it.
		w.WriteHeader(http.StatusNoContent)
	})
}
