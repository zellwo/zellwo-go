# Zellwo Basic API for Go

This SDK requires Go 1.23 or later and uses the standard library. From your Go module run

```sh
go get github.com/zellwo/zellwo-go@v0.1.0
```

The example below assumes a context named `ctx` and a function that returns an error.

```go
client, err := zellwo.New("acme", os.Getenv("ZELLWO_TOKEN"))
if err != nil {
    return err
}
contact, err := client.Contacts.Upsert(ctx, zellwo.ContactInput{
    ExternalID:    zellwo.Value("shop-42"),
    Email:         zellwo.Value("alex@example.com"),
    EmailVerified: zellwo.Bool(false),
})
if err != nil {
    return err
}
```

Import `github.com/zellwo/zellwo-go`. Use a workspace slug or an HTTPS origin and keep the bearer token on the server. Create one client per workspace. Replace a rotated token by constructing a new client. Use an active workspace widget key as required by the API to ingest events.

Use `Ptr` for optional non-nullable values and `Value` or `Null` for optional nullable fields. Leave the field at its zero value to omit it. Pass false for verification flags when an identifier is unproven. Use `DecimalString` for prices and `int64` Unix milliseconds for event timestamps. Event `Extra` fields are sent at the top level and take precedence over matching `Properties` keys on the server.

GETs retry transient transport errors and HTTP 429, 500, 502, 503 and 504 up to twice. Use `WithGETRetries(0)` to disable those retries. Requests use a 10-second per-attempt timeout by default. Supply a context deadline to bound the complete call, including any Retry-After wait. Redirects are disabled. HTTP failures return `*zellwo.APIError` with `Status`, `Detail` and `Field`. Use `errors.Is` for context cancellation and deadlines.

For paged conversations, use the offset and limit query fields. Advance the offset by the number of items received and stop on an empty page. Batch events accept 1 to 100 items. Sending, ingesting events and recording conversations can trigger automation. Deleting a contact or manually managed product can permanently remove it. Writes use one SDK attempt. Use the same caller-supplied idempotency key and body for a deliberate replay of a send or record, and use distinct keys for distinct actions. A queued send can fail later.

Run `go run ./examples/workflows` for mocked contact, event, catalogue, message, conversation, pagination and error-handling examples. Run `go test ./...` from this directory in the project checkout to replay the shared contract fixtures.

See the [Basic API reference](https://www.zellwo.com/docs/api/) for authentication and field definitions. This SDK is available under the [MIT license](LICENSE).
