// The workflows example runs entirely against synthetic responses.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"

	"github.com/zellwo/zellwo-go"
)

type response struct {
	method, path, body string
	status             int
}

type replay []response

func (transport *replay) RoundTrip(request *http.Request) (*http.Response, error) {
	if len(*transport) == 0 {
		return nil, errors.New("unexpected request")
	}
	next := (*transport)[0]
	if request.Method != next.method || request.URL.Path != next.path {
		return nil, errors.New("unexpected API operation")
	}
	*transport = (*transport)[1:]
	return &http.Response{StatusCode: next.status, Body: io.NopCloser(strings.NewReader(next.body))}, nil
}

func syncContact(ctx context.Context, client *zellwo.Client) (string, error) {
	contact, err := client.Contacts.Upsert(ctx, zellwo.ContactInput{
		ExternalID: zellwo.Value("shop-42"), Email: zellwo.Value("alex@example.com"), EmailVerified: zellwo.Bool(false),
	})
	if err != nil {
		return "", err
	}
	if contact.ExternalID == nil {
		return "", errors.New("contact has no external ID")
	}
	id := *contact.ExternalID
	err = client.Events.LogBatch(ctx, []zellwo.Event{
		{Event: "pageview", ExternalID: zellwo.Value(id)},
		{Event: "purchase", ExternalID: zellwo.Value(id), Extra: map[string]any{"order_id": "order-93", "amount": 49.95, "currency": "EUR"}},
	})
	return id, err
}

func syncCatalogue(ctx context.Context, client *zellwo.Client) error {
	if _, err := client.Companies.Upsert(ctx, zellwo.CompanyIn{ExternalID: "shop", Name: "Example Shop"}); err != nil {
		return err
	}
	_, err := client.Products.Upsert(ctx, zellwo.ProductUpsertIn{
		SKU: "shirt-s", Title: zellwo.Value("Blue shirt"), Price: zellwo.Value(zellwo.DecimalString("49.90")),
	})
	return err
}

func recordForm(ctx context.Context, client *zellwo.Client) error {
	record, err := client.Conversations.Record(ctx, zellwo.RecordConversationIn{
		Contact:           zellwo.ContactRef{ExternalID: zellwo.Value("shop-42")},
		ExternalReference: zellwo.Ptr("ORDER-123"),
		Subject:           zellwo.Ptr("Change collection date"),
		InternalNote:      zellwo.Value("Current booking is Thursday."),
		Message:           zellwo.Value(zellwo.RecordedMessageIn{Body: "Please collect on Friday."}),
		IdempotencyKey:    zellwo.Value("form-981"),
	})
	if err != nil {
		return err
	}
	fmt.Println("Form recorded on conversation", record.Conversation.Number)
	return nil
}

func saveArticle(ctx context.Context, client *zellwo.Client) error {
	article, err := client.Articles.Upsert(ctx, zellwo.ArticleIn{
		ExternalID: "collection",
		Title:      zellwo.Ptr("Change a collection"),
		Content:    zellwo.Ptr("Choose a new date in My Orders."),
		Language:   zellwo.Ptr("en"),
		Published:  zellwo.Bool(false),
	})
	if err != nil {
		return err
	}
	fmt.Println("Draft languages", article.AvailableLanguages)
	return nil
}

func conversations(ctx context.Context, client *zellwo.Client, contact zellwo.ContactRef) error {
	sent, err := client.Messages.Send(ctx, zellwo.MessageIn{
		Contact: contact, Body: "Your order is ready.", Subject: zellwo.Ptr("Order ready"),
		IdempotencyKey: zellwo.Value("order-93-ready"),
	})
	if err != nil {
		return err
	}
	fmt.Println("Send accepted:", sent.Sent)
	record, err := client.Conversations.Record(ctx, zellwo.RecordConversationIn{
		Contact: contact, Subject: zellwo.Ptr("Order follow-up"), ExternalReference: zellwo.Ptr("order:93"),
		Message:        zellwo.Value(zellwo.RecordedMessageIn{Body: "I have a question about order 93."}),
		IdempotencyKey: zellwo.Value("order-93-record"),
	})
	if err != nil {
		return err
	}
	if _, err := client.Conversations.Reply(ctx, record.Conversation.ID, zellwo.ConversationReplyIn{
		Content: "Order status confirmed", Internal: zellwo.Bool(true),
	}); err != nil {
		return err
	}
	externalID, ok := contact.ExternalID.Get()
	if !ok {
		return errors.New("list requires a contact external ID")
	}
	page, err := client.Conversations.List(ctx, zellwo.ConversationsListQuery{
		ExternalID: zellwo.Ptr(externalID), Limit: zellwo.Ptr(int64(10)),
	})
	if err != nil {
		return err
	}
	fmt.Println("Conversations:", page.Count)
	return nil
}

func handleFailures(ctx context.Context, client *zellwo.Client) error {
	err := client.Products.Delete(ctx, zellwo.ProductsDeleteQuery{SKU: "feed-owned"})
	var failure *zellwo.APIError
	if !errors.As(err, &failure) || failure.Status != 409 {
		return fmt.Errorf("expected feed conflict, got %v", err)
	}
	fmt.Println("Catalogue conflict:", failure.Status)
	_, err = client.Messages.Send(ctx, zellwo.MessageIn{
		Contact: zellwo.ContactRef{Email: zellwo.Value("invalid")}, Body: "Order update", Subject: zellwo.Ptr("Order update"),
	})
	if !errors.As(err, &failure) || failure.Status != 422 {
		return fmt.Errorf("expected validation error, got %v", err)
	}
	fmt.Println("Invalid field:", failure.Field)
	return nil
}

func run() error {
	transport := replay{
		{"PUT", "/api/v1/contacts", `{"external_id":"shop-42"}`, 201},
		{"POST", "/api/v1/events/batch", "", 204},
		{"PUT", "/api/v1/companies", `{"name":"Example Shop"}`, 201},
		{"PUT", "/api/v1/products", `{"sku":"shirt-s","price":"49.90"}`, 201},
		{"POST", "/api/v1/messages", `{"sent":true,"created":true}`, 201},
		{"POST", "/api/v1/conversations", `{"conversation":{"id":"16af2b01-11ab-4000-ab12-000000000001"},"created":true}`, 200},
		{"POST", "/api/v1/conversations/16af2b01-11ab-4000-ab12-000000000001/messages", `{"sent":false}`, 200},
		{"GET", "/api/v1/conversations", `{"count":1,"items":[{"id":"16af2b01-11ab-4000-ab12-000000000001"}]}`, 200},
		{"POST", "/api/v1/conversations", `{"conversation":{"number":3363},"created":true,"note_id":"16af2b01-11ab-4000-ab12-000000000003"}`, 200},
		{"PUT", "/api/v1/articles", `{"external_id":"collection","published":false,"available_languages":["en"]}`, 201},
		{"DELETE", "/api/v1/products", `{"detail":"This SKU is managed by a feed"}`, 409},
		{"POST", "/api/v1/messages", `{"detail":"Invalid email","field":"contact.email"}`, 422},
	}
	client, err := zellwo.New("acme", "example-not-a-real-token", zellwo.WithHTTPClient(&http.Client{Transport: &transport}))
	if err != nil {
		return err
	}
	ctx := context.Background()
	id, err := syncContact(ctx, client)
	if err != nil {
		return err
	}
	if err := syncCatalogue(ctx, client); err != nil {
		return err
	}
	if err := conversations(ctx, client, zellwo.ContactRef{ExternalID: zellwo.Value(id)}); err != nil {
		return err
	}
	if err := recordForm(ctx, client); err != nil {
		return err
	}
	if err := saveArticle(ctx, client); err != nil {
		return err
	}
	return handleFailures(ctx, client)
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
