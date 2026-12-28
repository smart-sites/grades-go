package grades

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	testKey      = "gk_test_secret_value"
	testBusiness = "8a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d"
	testReview   = "c4d5e6f7-1a2b-4c3d-8e9f-0a1b2c3d4e5f"
)

type captured struct {
	method, path, query, auth, ua, idem, ctype string
	body                                       map[string]any
}

func newServer(t *testing.T, status int, response string, got *captured) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got != nil {
			got.method = r.Method
			got.path = r.URL.Path
			got.query = r.URL.RawQuery
			got.auth = r.Header.Get("Authorization")
			got.ua = r.Header.Get("User-Agent")
			got.idem = r.Header.Get("Idempotency-Key")
			got.ctype = r.Header.Get("Content-Type")
			raw, _ := io.ReadAll(r.Body)
			got.body = nil
			if len(raw) > 0 {
				_ = json.Unmarshal(raw, &got.body)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		if status == http.StatusTooManyRequests {
			w.Header().Set("Retry-After", "30")
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, response)
	}))
	t.Cleanup(srv.Close)
	return NewClient(testKey, WithBaseURL(srv.URL+"/api"), WithUserAgent("test-app/1.0"))
}

func TestListBusinessesFollowsCursor(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/api/v1/companies" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if r.URL.Query().Get("limit") != "100" {
			t.Errorf("limit = %s", r.URL.Query().Get("limit"))
		}
		switch r.URL.Query().Get("cursor") {
		case "":
			_, _ = io.WriteString(w, `{"data":[{"uuid":"`+testBusiness+`","name":"Wrenfield Dental","address":{"city":"Brooklyn"}}],"meta":{"next_cursor":"abc","has_more":true}}`)
		case "abc":
			_, _ = io.WriteString(w, `{"data":[{"uuid":"11111111-2222-4333-8444-555555555555","name":"Second"}],"meta":{"next_cursor":null,"has_more":false}}`)
		default:
			t.Errorf("unexpected cursor %q", r.URL.Query().Get("cursor"))
		}
	}))
	defer srv.Close()
	c := NewClient(testKey, WithBaseURL(srv.URL+"/api"))
	list, err := c.ListBusinesses(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 || len(list) != 2 || list[0].Name != "Wrenfield Dental" || *list[0].Address.City != "Brooklyn" {
		t.Fatalf("calls=%d list=%+v", calls, list)
	}
}

func TestHeaders(t *testing.T) {
	var got captured
	c := newServer(t, 200, `{"data":{"uuid":"`+testBusiness+`","name":"Wrenfield Dental"}}`, &got)
	b, err := c.GetBusiness(context.Background(), strings.ToUpper(testBusiness))
	if err != nil {
		t.Fatal(err)
	}
	if b.Name != "Wrenfield Dental" {
		t.Fatalf("name = %q", b.Name)
	}
	if got.auth != "Bearer "+testKey {
		t.Errorf("auth = %q", got.auth)
	}
	if got.ua != "test-app/1.0 grades-go/"+Version {
		t.Errorf("ua = %q", got.ua)
	}
	if got.path != "/api/v1/companies/"+testBusiness {
		t.Errorf("path = %q (ids are lowercased)", got.path)
	}
}

func TestStatsAndPeriod(t *testing.T) {
	var got captured
	c := newServer(t, 200, `{"data":{"total":120,"average_rating":4.7,"ratings":{"5":100,"4":15,"3":5},"by_platform":[{"platform":"google","name":"Google","total":80,"average_rating":4.8}]}}`, &got)
	s, err := c.GetStats(context.Background(), testBusiness, &StatsOptions{Source: "google", Months: 6})
	if err != nil {
		t.Fatal(err)
	}
	if s.Total != 120 || *s.AverageRating != 4.7 || s.Ratings["5"] != 100 || s.ByPlatform[0].Name != "Google" {
		t.Fatalf("stats = %+v", s)
	}
	if got.path != "/api/v1/companies/"+testBusiness+"/stats" || got.query != "months=6&source=google" {
		t.Errorf("path=%s query=%s", got.path, got.query)
	}

	c = newServer(t, 200, `{"data":{"from":"2026-11-01","to":"2026-11-30","total":9,"average_rating":4.2,"responded":7,"unanswered":2,"by_rating":{"5":6}}}`, &got)
	p, err := c.GetPeriodSummary(context.Background(), testBusiness, "2026-11-01", "2026-11-30")
	if err != nil {
		t.Fatal(err)
	}
	if p.Unanswered != 2 || p.Total != 9 || got.query != "from=2026-11-01&to=2026-11-30" {
		t.Fatalf("period=%+v query=%s", p, got.query)
	}
	if _, err := c.GetPeriodSummary(context.Background(), testBusiness, "11/01/2026", "2026-11-30"); err == nil {
		t.Fatal("bad date accepted")
	}
}

func TestListReviewsQuery(t *testing.T) {
	var got captured
	c := newServer(t, 200, `{"data":[{"uuid":"`+testReview+`","site":"google","source_name":"Google","rating":5,"text":"Great visit.","author":"Jane D.","needs_reply":true},{"uuid":"`+testReview+`","site":"other","rating":null,"text":null,"text_notice":"Open the review on its site to read it."}],"meta":{"limit":2,"next_cursor":"n2","has_more":true,"total":7}}`, &got)
	page, err := c.ListReviews(context.Background(), testBusiness, &ListReviewsOptions{
		Limit: 2, Sort: "newest", Search: " cleaning ", NeedsReply: true, MinRating: 1, MaxRating: 3,
		PublishedFrom: "2026-01-01", PublishedTo: "2026-12-31", IncludeTotal: true, Cursor: "c1",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := "cursor=c1&include_total_quantity=true&limit=2&max_rating=3&min_rating=1&needs_reply=true&published_from=2026-01-01&published_to=2026-12-31&s=cleaning&sort=newest"
	if got.query != want {
		t.Errorf("query\n got %s\nwant %s", got.query, want)
	}
	if len(page.Reviews) != 2 || *page.Reviews[0].Rating != 5 || !page.Reviews[0].NeedsReply {
		t.Fatalf("reviews = %+v", page.Reviews)
	}
	if page.Reviews[1].Text != nil || page.Reviews[1].TextNotice == nil || page.Reviews[1].Rating != nil {
		t.Errorf("withheld text not kept as nil + notice")
	}
	if page.Meta.Next() != "n2" || *page.Meta.Total != 7 {
		t.Errorf("meta = %+v", page.Meta)
	}
}

func TestListReviewsValidation(t *testing.T) {
	c := NewClient(testKey, WithBaseURL("http://127.0.0.1:1"))
	cases := []*ListReviewsOptions{{Limit: 101}, {Sort: "best"}, {MinRating: 6}, {PublishedTo: "yesterday"}}
	for _, o := range cases {
		if _, err := c.ListReviews(context.Background(), testBusiness, o); err == nil {
			t.Errorf("accepted %+v", o)
		}
	}
	if _, err := c.ListReviews(context.Background(), "../companies", nil); err == nil || !strings.Contains(err.Error(), "must be an ID") {
		t.Errorf("path id not checked: %v", err)
	}
}

func TestCountNeedsReply(t *testing.T) {
	var got captured
	c := newServer(t, 200, `{"data":[{"uuid":"`+testReview+`"}],"meta":{"total":3,"has_more":true,"next_cursor":"x"}}`, &got)
	n, err := c.CountNeedsReply(context.Background(), testBusiness)
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 || got.query != "include_total_quantity=true&limit=1&needs_reply=true" {
		t.Fatalf("n=%d query=%s", n, got.query)
	}
}

func TestReplyToReview(t *testing.T) {
	var got captured
	c := newServer(t, 200, `{"data":{"review_uuid":"`+testReview+`","text":"Thank you, Jane!","status":"saved","pushed_to_source":false,"manual_url":"https://example.com/review"}}`, &got)
	publish := false
	r, err := c.ReplyToReview(context.Background(), testBusiness, testReview, ReplyInput{Text: "  Thank you, Jane!  ", Publish: &publish, IdempotencyKey: "idem-1"})
	if err != nil {
		t.Fatal(err)
	}
	if got.method != "POST" || got.path != "/api/v1/companies/"+testBusiness+"/reviews/"+testReview+"/reply" {
		t.Errorf("%s %s", got.method, got.path)
	}
	if got.body["text"] != "Thank you, Jane!" || got.body["publish"] != false || got.idem != "idem-1" || got.ctype != "application/json" {
		t.Errorf("body=%v idem=%q ctype=%q", got.body, got.idem, got.ctype)
	}
	if _, ok := got.body["IdempotencyKey"]; ok {
		t.Error("idempotency key leaked into the body")
	}
	if r.Status != "saved" || *r.ManualURL != "https://example.com/review" {
		t.Errorf("result = %+v", r)
	}
	if _, err := c.ReplyToReview(context.Background(), testBusiness, testReview, ReplyInput{Text: "  "}); err == nil {
		t.Error("empty reply accepted")
	}
	if _, err := c.ReplyToReview(context.Background(), testBusiness, testReview, ReplyInput{Text: strings.Repeat("a", 4001)}); err == nil {
		t.Error("long reply accepted")
	}
}

func TestDraftReply(t *testing.T) {
	var got captured
	c := newServer(t, 200, `{"data":{"draft":"Thanks for visiting!","needs_review":false,"failed_rules":[],"remaining_this_month":41}}`, &got)
	d, err := c.DraftReply(context.Background(), testBusiness, testReview, &DraftInput{Tone: "friendly", Instructions: "Mention the new hours."})
	if err != nil {
		t.Fatal(err)
	}
	if d.Draft != "Thanks for visiting!" || *d.RemainingThisMonth != 41 {
		t.Errorf("draft = %+v", d)
	}
	if !strings.HasSuffix(got.path, "/reply-draft") || got.body["tone"] != "friendly" {
		t.Errorf("path=%s body=%v", got.path, got.body)
	}
	if _, err := c.DraftReply(context.Background(), testBusiness, testReview, &DraftInput{Tone: "angry"}); err == nil {
		t.Error("bad tone accepted")
	}
}

func TestSendReviewRequest(t *testing.T) {
	var got captured
	c := newServer(t, 201, `{"data":{"id":"`+testReview+`","status":"scheduled","held":false,"channels":["email"]},"meta":{"existing":false}}`, &got)
	sent, err := c.SendReviewRequest(context.Background(), testBusiness, ReviewRequestInput{
		Contact: Contact{Email: " jane@example.com ", Name: "Jane"}, ExternalRef: "job-42", DelayMinutes: 60,
	})
	if err != nil {
		t.Fatal(err)
	}
	if sent.Request.Status != "scheduled" || sent.Existing {
		t.Errorf("sent = %+v", sent)
	}
	contact, _ := got.body["contact"].(map[string]any)
	if contact["email"] != "jane@example.com" || got.body["external_ref"] != "job-42" || got.body["delay_minutes"] != float64(60) {
		t.Errorf("body = %v", got.body)
	}
	if ch, _ := got.body["channels"].([]any); len(ch) != 1 || ch[0] != "email" {
		t.Errorf("channels default = %v", got.body["channels"])
	}
	bad := []ReviewRequestInput{
		{Contact: Contact{Email: "not-an-email"}},
		{Contact: Contact{Email: "a@b.co"}, Channels: []string{"fax"}},
		{Contact: Contact{Email: "a@b.co"}, Channels: []string{"sms"}},
		{Contact: Contact{Email: "a@b.co"}, ExternalRef: strings.Repeat("x", 101)},
		{Contact: Contact{Email: "a@b.co"}, DelayMinutes: 50000},
	}
	for _, in := range bad {
		if _, err := c.SendReviewRequest(context.Background(), testBusiness, in); err == nil {
			t.Errorf("accepted %+v", in)
		}
	}
}

func TestErrors(t *testing.T) {
	c := newServer(t, 422, `{"title":"Unprocessable","detail":"The review already has a reply.","code":"reply_exists","errors":{"text":["Too long."]}}`, nil)
	_, err := c.GetBusiness(context.Background(), testBusiness)
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.Status != 422 || apiErr.Code != "reply_exists" {
		t.Fatalf("err = %#v", err)
	}
	if !strings.Contains(err.Error(), "already has a reply") || !strings.Contains(err.Error(), "text: Too long.") || !strings.Contains(err.Error(), "error 422") {
		t.Errorf("message = %q", err.Error())
	}

	c = newServer(t, 401, `{}`, nil)
	_, err = c.ListWebhooks(context.Background())
	if !IsUnauthorized(err) || !strings.Contains(err.Error(), "my.grades.com/connect") {
		t.Errorf("401 = %v", err)
	}

	c = newServer(t, 429, `{"detail":"Too many requests."}`, nil)
	_, err = c.ListWebhooks(context.Background())
	if !IsRateLimited(err) || !strings.Contains(err.Error(), "30 seconds") || !errors.As(err, &apiErr) || apiErr.RetryAfter != "30" {
		t.Errorf("429 = %v", err)
	}

	c = newServer(t, 404, `{"detail":"Not found."}`, nil)
	if _, err = c.GetReview(context.Background(), testBusiness, testReview); !IsNotFound(err) {
		t.Errorf("404 = %v", err)
	}

	c = newServer(t, 200, `not json`, nil)
	if _, err = c.GetBusiness(context.Background(), testBusiness); err == nil || !strings.Contains(err.Error(), "could not read") {
		t.Errorf("bad json = %v", err)
	}
}

func TestErrorNeverContainsKey(t *testing.T) {
	c := newServer(t, 400, `{"detail":"Key `+testKey+` is not valid."}`, nil)
	_, err := c.GetBusiness(context.Background(), testBusiness)
	if err == nil || strings.Contains(err.Error(), testKey) || !strings.Contains(err.Error(), "***") {
		t.Fatalf("err = %v", err)
	}
}

func TestMissingKey(t *testing.T) {
	for _, key := range []string{"", "   ", "two words"} {
		_, err := NewClient(key).ListBusinesses(context.Background())
		if err == nil || !strings.Contains(err.Error(), "my.grades.com/connect") {
			t.Errorf("key %q: %v", key, err)
		}
	}
}

func TestRedirectNotFollowed(t *testing.T) {
	hits := 0
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.Header.Get("Authorization") != "" {
			t.Error("key sent to the redirect target")
		}
	}))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusFound)
	}))
	defer srv.Close()
	_, err := NewClient(testKey, WithBaseURL(srv.URL)).ListBusinesses(context.Background())
	if err == nil || hits != 0 {
		t.Fatalf("err=%v hits=%d", err, hits)
	}
}

func TestWebhooks(t *testing.T) {
	var got captured
	c := newServer(t, 201, `{"data":{"id":"`+testReview+`","url":"https://hooks.example.com/grades","events":["review.created"],"active":true,"secret":"whsec_1"}}`, &got)
	hook, existing, err := c.CreateWebhook(context.Background(), WebhookInput{URL: "https://hooks.example.com/grades", Events: []string{"review.created"}, Company: testBusiness})
	if err != nil {
		t.Fatal(err)
	}
	if existing || *hook.Secret != "whsec_1" || got.body["company"] != testBusiness {
		t.Errorf("hook=%+v existing=%v body=%v", hook, existing, got.body)
	}
	c = newServer(t, 200, `{"data":{"id":"`+testReview+`"},"meta":{"existing":true}}`, &got)
	if _, existing, _ = c.CreateWebhook(context.Background(), WebhookInput{URL: "https://hooks.example.com/grades", Company: testBusiness}); !existing {
		t.Error("200 answer not reported as existing")
	}
	if _, _, err = c.CreateWebhook(context.Background(), WebhookInput{URL: "http://hooks.example.com", Company: testBusiness}); err == nil {
		t.Error("http URL accepted")
	}
	c = newServer(t, 204, ``, &got)
	if err = c.DeleteWebhook(context.Background(), testReview); err != nil || got.method != "DELETE" {
		t.Errorf("delete err=%v method=%s", err, got.method)
	}
}

func TestWidgets(t *testing.T) {
	var got captured
	c := newServer(t, 201, `{"data":{"id":"`+testReview+`","name":"Home page","preset":"carousel","settings":{"min_rating":"4"},"embed_ref":"w_1"}}`, &got)
	paused := true
	w, err := c.CreateWidget(context.Background(), testBusiness, WidgetInput{Name: "Home page", Preset: "carousel", Settings: map[string]string{"min_rating": "4"}, Paused: &paused})
	if err != nil {
		t.Fatal(err)
	}
	if w.EmbedRef != "w_1" || got.path != "/api/v1/companies/"+testBusiness+"/widgets" {
		t.Errorf("w=%+v path=%s", w, got.path)
	}
	if _, ok := got.body["paused"]; ok {
		t.Error("paused sent on create")
	}
	if v, ok := got.body["custom_css"]; !ok || v != nil {
		t.Error("custom_css should be sent as null")
	}
	c = newServer(t, 200, `{"data":{"id":"`+testReview+`","paused":true}}`, &got)
	if w, err = c.UpdateWidget(context.Background(), testBusiness, testReview, WidgetInput{Name: "x", Paused: &paused}); err != nil || !w.Paused || got.method != "PUT" {
		t.Errorf("update w=%+v err=%v method=%s", w, err, got.method)
	}
}

func sign(secret string, ts int64, body string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strings.Join([]string{itoa(ts), body}, ".")))
	return "t=" + itoa(ts) + ",v1=" + hex.EncodeToString(mac.Sum(nil))
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func TestVerifySignature(t *testing.T) {
	now := time.Unix(1767225600, 0)
	body := `{"event":"review.created","data":{"uuid":"` + testReview + `"}}`
	header := sign("whsec_1", now.Unix(), body)

	if err := verifySignatureAt("whsec_1", header, []byte(body), 0, now); err != nil {
		t.Fatalf("valid signature refused: %v", err)
	}
	if err := verifySignatureAt("whsec_1", "v1=deadbeef, "+header, []byte(body), 0, now); err != nil {
		t.Errorf("extra v1 value: %v", err)
	}
	if err := verifySignatureAt("whsec_2", header, []byte(body), 0, now); !errors.Is(err, ErrSignatureMismatch) {
		t.Errorf("wrong secret: %v", err)
	}
	if err := verifySignatureAt("whsec_1", header, []byte(body+" "), 0, now); !errors.Is(err, ErrSignatureMismatch) {
		t.Errorf("changed body: %v", err)
	}
	if err := verifySignatureAt("whsec_1", header, []byte(body), 0, now.Add(10*time.Minute)); !errors.Is(err, ErrSignatureExpired) {
		t.Errorf("old timestamp: %v", err)
	}
	if err := verifySignatureAt("whsec_1", header, []byte(body), -1, now.Add(24*time.Hour)); err != nil {
		t.Errorf("negative tolerance should skip the check: %v", err)
	}
	for _, h := range []string{"", "t=abc,v1=00", "v1=00", "t=1767225600"} {
		if err := verifySignatureAt("whsec_1", h, []byte(body), 0, now); !errors.Is(err, ErrSignatureMissing) {
			t.Errorf("header %q: %v", h, err)
		}
	}
	if err := VerifySignature("", header, []byte(body), 0); err == nil {
		t.Error("empty secret accepted")
	}
}
