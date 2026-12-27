# Two platforms, directly

[Монгол](LINK.md) · **English**

Two Nexus platforms of one organisation can ask each other questions and send each other messages over their APIs, with nothing in between.
A message is not lost when the other platform is off: it waits, and arrives when that platform is back.

Between organisations use X-Road ([BLOCKS.en.md](BLOCKS.en.md#other-organizations-through-x-road)), which also gives both sides evidence.

## Setting up

On each platform, a name and a key of its own:

```sh
LINK_NAME=work
LINK_KEY=$(openssl rand -base64 32)   # secret, never leaves this platform
LINK_PEERS='{}'
```

At start the platform writes its `public_key` to the log. Give that to the other side, then name each other:

```sh
LINK_PEERS='{"ring": {"url": "https://ring.example.mn", "keys": ["PUBLIC KEY OF RING"], "services": ["work.task"]}}'
```

`services` is what that peer may ask of **this** platform and send to it. Leave it out and it may do nothing here.
`INTEGRATION_ENCRYPTION_KEY` is needed: what waits is kept sealed.

To change a key, put the new public key beside the old one in the peers' `keys`, change `LINK_KEY`, then remove the old one.

## In a module

```go
// Send, in the transaction of the change it is about.
line, err := nexus.Links()
err = line.Send(ctx, tx, "ring", "ring.flow-approved", flow)

// Ask, and wait for the answer. Fails when the peer is off.
err = line.Ask(ctx, "ring", "ring.flow", id, &flow)

// Serve the peers.
func (m *Module) LinkServices() map[string]nexus.LinkService {
	return map[string]nexus.LinkService{
		"work.task": {Receive: func(ctx context.Context, tx pgx.Tx, msg nexus.LinkMessage) error { … }},
		"work.load": {Answer: func(ctx context.Context, msg nexus.LinkMessage) (any, error) { … }},
	}
}
```

What must arrive is sent. Asking is for reading.

## What it promises

- **Nothing is lost.** The message is written with the change it is about, or not at all. It is removed only when the peer has *signed* that
  it handled it: an error page, or a 200 from a proxy, does not count. There is no last attempt.
- **Nothing is handled twice.** The peer remembers a message in the transaction that handles it, for 90 days.
- **In order**, except that a message the peer failed on is offered again later (after 5 seconds, at most every 10 minutes) and does not
  hold up the rest.
- **Soon.** Within about a second when both are on, and within about a minute of the peer coming back. Up to 100 messages go in one request.
- A message is at most about 480 KB. Send a file's address and not the file.

## Security

- TLS 1.3, and the peer's certificate is checked as any site's.
- Every request is signed with Ed25519 for one peer, one path, one body and one moment (two minutes). The answer is signed for that request.
  No secret is shared, so a copy of one platform's settings does not let anybody be the other.
- A peer gets the services it was given, and no more. What it may see inside a service is the service's to check.
- A question that was recorded could be asked again for two minutes, by somebody who had already broken TLS. A message could not.

## Watching

`link_oldest_waiting_seconds{peer="…"}` on `/metrics` is the age of the oldest message that waits. Alert when it is over an hour. The log says once when a
peer cannot be reached, once when it is back, and names every message that a peer refused:

| Code | Do |
| --- | --- |
| `NOT_ALLOWED` | Add the service to this platform's `services` on the peer |
| `NO_SERVICE` | The peer has no module with that service, or an older version |
| `SWITCHED_OFF` | An administrator switched the module off there |
| `FAILED` | The peer's log has the reason |

`401` without a signature means that the keys, the names or the clocks do not agree. A platform with more than four peers needs a larger `DB_JOB_MAX_CONNS`.
