<p align="center">
  <a href="https://www.zellwo.com/">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset=".github/zellwo-dark.svg">
      <img src=".github/zellwo.svg" width="133" alt="Zellwo">
    </picture>
  </a>
</p>

<h1 align="center">Go SDK</h1>

<p align="center">Sync contacts, log events and manage conversations with the Zellwo Basic API.</p>
<p align="center">
  <a href="https://github.com/zellwo/zellwo-go/releases/tag/v0.1.0">v0.1.0</a> · Go 1.23+ · <a href="LICENSE">MIT</a>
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

This SDK requires Go 1.23 or later and uses the standard library. From your Go module run

```sh
go get github.com/zellwo/zellwo-go
```

## Quickstart

Set `ZELLWO_TOKEN` on your server and replace `acme` with your workspace. This example creates or updates a contact.

```go
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/zellwo/zellwo-go"
)

func main() {
	ctx := context.Background()
	client, err := zellwo.New("acme", os.Getenv("ZELLWO_TOKEN"))
	if err != nil {
		panic(err)
	}

	contact, err := client.Contacts.Upsert(ctx, zellwo.ContactInput{
		ExternalID:    zellwo.Value("shop-42"),
		Email:         zellwo.Value("alex@example.com"),
		EmailVerified: zellwo.Bool(false),
	})
	if err != nil {
		panic(err)
	}
	fmt.Println(contact.ID)
}
```

## Features

All 18 Basic API operations are available in v0.1.0. Use the [JavaScript widget](https://www.zellwo.com/docs/js/) for browser chat and tracking.

| Basic API methods |
| --- |
| **Find, create, update or delete a contact.**<br>`Contacts.Get` `Contacts.Upsert` `Contacts.Delete` |
| **Add a contact to a list or remove them.**<br>`Contacts.AddToList` `Contacts.RemoveFromList` |
| **Look up a company or sync its details.**<br>`Companies.Get` `Companies.Upsert` |
| **Read, sync or remove catalogue items.**<br>`Products.Get` `Products.Upsert` `Products.Delete` |
| **List conversations, read a thread or record a new conversation.**<br>`Conversations.List` `Conversations.Get` `Conversations.Record` |
| **Reply to a thread or change its status.**<br>`Conversations.Reply` `Conversations.SetStatus` |
| **Send an email or SMS.**<br>`Messages.Send` |
| **Log one event or a batch of up to 100.**<br>`Events.Log` `Events.LogBatch` |

## Working with the client

Import `github.com/zellwo/zellwo-go`. Use a workspace slug or an HTTPS origin and keep the bearer token on the server. Create one client per workspace. Replace a rotated token by constructing a new client. Use an active workspace widget key as required by the API to ingest events.

Use `Ptr` for optional non-nullable values and `Value` or `Null` for optional nullable fields. Leave the field at its zero value to omit it. Pass false for verification flags when an identifier is unproven. Use `DecimalString` for prices and `int64` Unix milliseconds for event timestamps. Event `Extra` fields are sent at the top level and take precedence over matching `Properties` keys on the server.

GETs retry transient transport errors and HTTP 429, 500, 502, 503 and 504 up to twice. Use `WithGETRetries(0)` to disable those retries. Requests use a 10-second per-attempt timeout by default. Supply a context deadline to bound the complete call, including any Retry-After wait. Redirects are disabled. HTTP failures return `*zellwo.APIError` with `Status`, `Detail` and `Field`. Use `errors.Is` for context cancellation and deadlines.

For paged conversations, use the offset and limit query fields. Advance the offset by the number of items received and stop on an empty page. Batch events accept 1 to 100 items. Sending, ingesting events and recording conversations can trigger automation. Deleting a contact or manually managed product can permanently remove it. Writes use one SDK attempt. Use the same caller-supplied idempotency key and body for a deliberate replay of a send or record, and use distinct keys for distinct actions. A queued send can fail later.

Run `go run ./examples/workflows` for mocked contact, event, catalogue, message, conversation, pagination and error-handling examples. Run `go test ./...` from this directory in the project checkout to replay the shared contract fixtures.

## License

[MIT](LICENSE) © Zellwo.

---

<p align="center"><strong>Zellwo SDKs on GitHub</strong></p>
<p align="center">
  <a href="https://github.com/zellwo/zellwo-python"><img alt="" src=".github/sdk/python.svg" width="20" height="20" align="absmiddle">&nbsp;Python</a>
  <a href="https://github.com/zellwo/zellwo-node"><img alt="" src=".github/sdk/typescript.svg" width="20" height="20" align="absmiddle">&nbsp;TypeScript</a>
  <a href="https://github.com/zellwo/zellwo-php"><img alt="" src=".github/sdk/php.svg" width="20" height="20" align="absmiddle">&nbsp;PHP</a>
  <a href="https://github.com/zellwo/zellwo-go"><img alt="" src=".github/sdk/go.svg" width="20" height="20" align="absmiddle">&nbsp;Go</a>
  <a href="https://github.com/zellwo/zellwo-dotnet"><img alt="" src=".github/sdk/csharp.svg" width="20" height="20" align="absmiddle">&nbsp;C#</a>
</p>
