<p align="center">
  <a href="https://www.zellwo.com/">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset=".github/zellwo-dark.svg">
      <img src=".github/zellwo.svg" width="133" alt="Zellwo">
    </picture>
  </a>
</p>

<h1 align="center">Go SDK</h1>

<p align="center">Manage contacts, conversations, articles and newsletters with the Zellwo Basic API.</p>
<p align="center">
  <a href="https://github.com/zellwo/zellwo-go/releases/tag/v0.3.0">v0.3.0</a> · Go 1.23+ · <a href="LICENSE">MIT</a>
</p>
<p align="center">
  <a href="https://www.zellwo.com/docs/sdk/">SDK guide</a> ·
  <a href="https://www.zellwo.com/docs/api/">API reference</a> ·
  <a href="examples/">Examples</a> ·
  <a href="https://github.com/zellwo/zellwo-go/releases">Changelog</a>
</p>

## What is Zellwo?

**TL;DR:** Zellwo runs support, sales and marketing for online shops in one place, on one customer profile.

- **Support:** an AI agent answers on chat, email and SMS from your catalogue, orders and help articles, and hands over to your team when it should.
- **Marketing:** segments, campaigns and newsletters to the right contacts, with ad audiences kept in sync.
- **CRM and analytics:** every conversation, order and visit lands on one contact, with traffic, conversions and revenue on top.
- **Connected:** shop apps, this SDK for your own backend, and MCP for assistants such as Claude and ChatGPT.

[See Zellwo](https://www.zellwo.com/)

## Installation

SDK 0.3.0 supports Zellwo Basic API 1.3.0 with 40 methods across 10 resources. Use a single request to save a signup, record a support form with a private note, publish an article or schedule a newsletter.

The typed methods call the Basic API. Each method sends one workspace request. Zellwo applies the same permissions, consent and delivery rules as the workspace UI. For a call without a typed method see [Any other API path](#any-other-api-path).

This SDK requires Go 1.23 or later and uses the standard library. From your Go module run

```sh
go get github.com/zellwo/zellwo-go
```

## Quickstart

The example below assumes a context named `ctx` and a function that returns an error.

```go
client, err := zellwo.New("acme", os.Getenv("ZELLWO_TOKEN"))
if err != nil {
    return err
}
_, err = client.Contacts.Upsert(ctx, zellwo.ContactInput{
    ExternalID:    zellwo.Value("shop-42"),
    Email:         zellwo.Value("alex@example.com"),
    EmailVerified: zellwo.Bool(false),
})
if err != nil {
    return err
}
```

Import `github.com/zellwo/zellwo-go`. Use a workspace slug or an HTTPS origin and keep the bearer token on the server. Create one client per workspace. Replace a rotated token by constructing a new client. Use an active workspace widget key as required by the API to ingest events.

## Features

| Resource | Methods |
| --- | --- |
| `Contacts` | `Get`, `Search`, `Upsert`, `Delete`, `AddToList`, `RemoveFromList` |
| `Companies` | `Get`, `Search`, `Upsert`, `Delete` |
| `Conversations` | `List`, `Get`, `Record`, `Update`, `Reply`, `SetStatus` |
| `Messages` | `Send` |
| `Products` | `Get`, `Search`, `Upsert`, `Delete` |
| `Events` | `List`, `Log`, `LogBatch` |
| `Tasks` | `Get`, `List`, `Upsert`, `Delete` |
| `Articles` | `Get`, `Search`, `Upsert`, `Delete` |
| `Campaigns` | `Get`, `List`, `Upsert`, `Send` |
| `Audiences` | `Get`, `List`, `Upsert`, `Delete` |

Default integration tokens lack Tasks, Marketing and Knowledge access. Use a token with the required area grants. Named list changes also need Marketing edit.

## Record a form in one request

Pass the staff note and customer text to `Conversations.Record`. The note stays private. The customer message can trigger the workspace’s automatic reply.

```go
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
```

Use a new key for each submission. Reuse it only to replay that same form. Keep the order reference stable to group related submissions.

## Reply or add a note

Pass conversation number `3363` as a string when recording a private note. Conversation UUID strings work as well.

```go
if _, err := client.Messages.Send(ctx, zellwo.MessageIn{
    ConversationID: zellwo.Value("3363"),
    Body:           "Address checked with the warehouse.",
    Internal:       zellwo.Ptr(true),
}); err != nil {
    return err
}
```

## Articles, campaigns and tasks

- `Articles.Upsert` saves the supplied text. For a translation, use the same external ID and supply the translated title, content and language. Publishing applies to all languages.
- `Campaigns.Upsert` saves a draft or pauses a newsletter with `Paused: zellwo.Bool(true)`. Use `Campaigns.Send` with its name to launch it. Include a future `SendAt` timestamp to schedule delivery. You can also send a new newsletter directly by supplying audience, subject and body in that same call. Check campaign status by name after a timeout. Never retry a launch automatically.
- `Tasks.Upsert` creates an open task when you omit `ID`. To complete it, supply its ID and `Status: zellwo.Ptr("done")`.

## Values and retries

Use `Ptr` for optional non-nullable values and `Value` or `Null` for optional nullable fields. Leave the field at its zero value to omit it. Pass false for verification flags when an identifier is unproven. Use `DecimalString` for prices and `int64` Unix milliseconds for event timestamps. Event `Extra` fields are sent at the top level and take precedence over matching `Properties` keys on the server.

GETs retry transient transport errors and HTTP 429, 500, 502, 503 and 504 up to twice. Use `WithGETRetries(0)` to disable those retries. Requests use a 10-second per-attempt timeout by default. Supply a context deadline to bound the complete call, including any Retry-After wait. Redirects are disabled. HTTP failures return `*zellwo.APIError` with `Status`, `Detail` and `Field`. Use `errors.Is` for context cancellation and deadlines.

For paged reads, use the offset and limit query fields. Advance the offset by the number of items received and stop on an empty page. Batch events accept 1 to 100 items. Sending, ingesting events and recording conversations can trigger automation. Deleting a contact or manually managed product can permanently remove it. Writes use one SDK attempt. Replay only keyed contact sends and conversation records with the original key and body. Check the thread before repeating an uncertain reply or note. A queued send can fail later.

Run `go run ./examples/workflows` for mocked contact, event, catalogue, form, article, message, conversation, pagination and error-handling examples. Run `go test ./...` from this directory in the project checkout to replay the shared contract fixtures.

## Any other API path

`client.Request` calls any API path the token may use, over the same connection, token and error types as the typed methods.

```go
var page map[string]any
err := client.Request(ctx, http.MethodGet, "/api/v1/contacts", url.Values{"q": {"alex"}}, nil, &page)
```

Paths and answers called this way are not covered by SDK versioning. See the [API reference](https://www.zellwo.com/docs/api/). The path starts with `/api/` and carries no host, query, fragment or `..` segment. Percent-encode its values. `result` takes any JSON, stays unchanged when the answer is empty, and can be nil. A deadline on `ctx` replaces the client timeout for this call, so it can be shorter or longer. Only GET is ever retried.

See the [Basic API reference](https://www.zellwo.com/docs/api/) for authentication and field definitions. This SDK is available under the [MIT license](LICENSE).

---

<p align="center"><strong>Zellwo SDKs on GitHub</strong></p>
<p align="center">
  <a href="https://github.com/zellwo/zellwo-python"><img alt="" src=".github/sdk/python.svg" width="20" height="20" align="absmiddle">&nbsp;Python</a>
  <a href="https://github.com/zellwo/zellwo-node"><img alt="" src=".github/sdk/typescript.svg" width="20" height="20" align="absmiddle">&nbsp;TypeScript</a>
  <a href="https://github.com/zellwo/zellwo-php"><img alt="" src=".github/sdk/php.svg" width="20" height="20" align="absmiddle">&nbsp;PHP</a>
  <a href="https://github.com/zellwo/zellwo-go"><img alt="" src=".github/sdk/go.svg" width="20" height="20" align="absmiddle">&nbsp;Go</a>
  <a href="https://github.com/zellwo/zellwo-dotnet"><img alt="" src=".github/sdk/csharp.svg" width="20" height="20" align="absmiddle">&nbsp;C#</a>
</p>
