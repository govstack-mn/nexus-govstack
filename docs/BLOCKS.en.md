# Building blocks

[Монгол](BLOCKS.md) · **English**

A GovStack building block is a service of its own here: its own address, container and
database, called by other systems over HTTP. It is not part of the platform's process,
so it can be used without the platform and replaced by another product with the same API.

What every block needs is in one library, `backend/pkg/blocksdk`. A block itself is only
its tables and what its routes do.

| What | How |
| --- | --- |
| Who is calling | Each system has a key, shown once and kept as a hash. A key has permissions and a limit of requests a minute |
| Administrators | They sign in at the platform and open the block as a tab. Only administrators of the workspace that runs the block get in |
| Look | Every page links `/look/look.css` first: the platform's colours, typefaces, buttons, tables, state labels and dark mode. A block's own CSS holds only what no other block has |
| Search | It finds whatever way somebody writes: Cyrillic or Latin, words in any order. In Go and SQL `backend/pkg/find` (`Words`, `Match`, `Where`), on a page `finds()` of `/look/find.js`; no `ILIKE` or `includes` of its own |
| Head | Every page that opens outside the platform has the same head: the logo, the name and the places in words on the left (behind a menu button on a phone); search, the language and the person on the right, with signing out in the person's menu. Link `/look/head.css` and draw it with `head()` of `/look/head.js`, or write the same elements in the HTML. The language is chosen only on the front page |
| Size | A request has at most 1 MB; a block can allow more on some routes with `MaxBody` |
| Audit | Who did what, written in the same transaction as the change. The database refuses to change or delete it |
| Events | Webhooks between blocks: signed, retried, handled once |
| OpenAPI | `/openapi.json`. A test fails when the document and the routes differ |
| Operation | Migrations at start, `/healthz`, `/ready`, `/metrics`, JSON logs, TLS 1.3 out and, with a certificate, in |

## Make a block

```sh
apps/new-block.sh messaging
cd apps/messaging
TEST_DATABASE_URL='postgres://postgres:postgrespassword@localhost:5432/nexus_platform_test?sslmode=disable' go test ./...
```

This copies `apps/sample`, a block with one example resource. Change its tables
(`migrations/`), routes (`main.go`) and `openapi.json`, and set the block's own addresses in
`manifest.json`.

A block that people work in, or that calls other systems, takes two more things from
`backend/pkg/blocksdk/blockapi`: people and their groups by SCIM 2.0, and connections with their
encrypted keys, tables included. Workflow and Registration are made with it. `TEST_POOL_MAX_CONNS=1`
runs a block's tests on one database connection, which shows a request that waits for a second one while
it holds the first.

People sign in to a page of the block's own through OpenID Connect with `backend/pkg/blocksdk/signin`. Scheduler and
Wallet use it.

## Run it

```sh
createdb messaging
export DATABASE_URL='postgres://postgres:postgrespassword@localhost:5432/messaging?sslmode=disable'
export BLOCK_SECRET=$(openssl rand -hex 32)
go run . key add -name "Tax system" -can records.read,records.write   # prints the key, once
go run .                                                              # http://localhost:8080
```

As a container, from the root of the repository:

```sh
docker build -f apps/Dockerfile --build-arg BLOCK=messaging -t nexus-messaging .
```

| Variable | What |
| --- | --- |
| `DATABASE_URL` | The block's own database, or a schema of its own through `search_path` |
| `BLOCK_SECRET` | At least 32 characters. The secrets of webhooks are derived from it: change it and every receiver needs its new one, and what the block had encrypted can no longer be read |
| `BLOCK_RATE_PER_MINUTE` | Requests a minute for one key; 600 by default |
| `BLOCK_ISSUER_KEY`, `BLOCK_ISSUED_PERMISSIONS` | Only in a sandbox: below |
| `PORT` | 8080 by default |
| `TLS_CERT_FILE`, `TLS_KEY_FILE` | The block serves TLS 1.3 itself. Without them, put a TLS proxy in front |
| `MEDIATOR_PEER_FILE`, `MEDIATOR_CERT_FILE`, `MEDIATOR_KEY_FILE`, `MEDIATOR_PORT`, `MEDIATOR_URL` | Exchange with other organizations: below |
| `NEXUS_ISSUER` | The platform's address. Without it there is no administrators' tab, and keys are managed by the command above |
| `BLOCK_CLIENT_ID` | The block's `client_id` at the platform; the manifest's `sso_client_id` |
| `BLOCK_WORKSPACE_ID` | The workspace whose administrators run the block |
| `BLOCK_ADDRESS` | The `https://` address at which the block opens in a window of its own: below |
| `METRICS_TOKEN` | What `/metrics` asks for as a bearer token |
| `INTEGRATION_ALLOW_PRIVATE_TARGETS` | `1` lets webhooks go to a private network, and over plain HTTP. Needed when blocks call each other inside one network |

The shell does not frame a block that is on the platform's own domain ([Apps](APPS.en.md)). The manifest of such a block has `embed: "new_tab"`,
and `<BLOCK_ADDRESS>/callback` in `redirect_uris`. It opens in a new window and people sign in at the platform. Who may do what is the same: only
the administrators of `BLOCK_WORKSPACE_ID` run it. The block has to reach the platform's `/oauth2/token` and `/.well-known/jwks.json`.

`key list` shows the keys and `key revoke ID` ends one, together with its webhooks.

## Sandbox

A second copy of a block, with a database of its own and nobody's real data. Developers take keys themselves on the `/keys` page of the platform for developers: up to 3 for each block, good for 90 days.

- On the block: `BLOCK_ISSUER_KEY` (at least 32 characters) and `BLOCK_ISSUED_PERMISSIONS` (what the keys may do, separated by commas).
- On the platform: `SANDBOX_URL`, `SANDBOX_BLOCKS` (`messaging=http://host:8080,…`) and `SANDBOX_ISSUER_KEY` (the same key).

Never set these on a block with real data, and keep `/issued-keys` closed at the reverse proxy.

## Other organizations, through X-Road

Inside one organization a system calls a block with a key. Between organizations nobody hands out keys: each has an
[X-Road](https://x-road.global) security server, and the two servers prove to each other who asks.

- `MEDIATOR_PEER_FILE` is the security server's own TLS certificate; `MEDIATOR_CERT_FILE` and `MEDIATOR_KEY_FILE` are the block's. Set all three.
- `MEDIATOR_PORT` is a second port, where the block answers the security server and nobody else. Only there is `X-Road-Client` believed; keys are ignored.
- `MEDIATOR_URL` (`https://ss.example.mn:8443`) is where the block calls the security server, with its certificate.

Both directions are TLS 1.3. X-Road 7.8 speaks only 1.2 to information systems by default, so add 1.3 in its
`/etc/xroad/conf.d/local.ini` and restart `xroad-proxy`. Keep 1.2: the server's own administration still needs it.

```ini
[proxy]
client-tls-protocols = TLSv1.3,TLSv1.2
client-tls-ciphers = TLS_AES_256_GCM_SHA384,TLS_AES_128_GCM_SHA256,TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384,TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256
```

**To answer.** Add the other system by its name in X-Road, which gives it an id and no key, then grant that id what it may read:

```sh
registries key add -name "City hospital" -can registries.data -member MN/GOV/1234567/clinic
curl -X PUT https://registries.example.mn/v1/databases/people/grants/client:ID -H "Authorization: Bearer $KEY" \
  -H 'Content-Type: application/json' -d '{"services": ["data-read"], "fields": ["Number", "Name"]}'
```

**To ask.** A connection of Workflow or Registration points at the security server:

```json
{"description": "The people registry", "url": "https://ss.example.mn:8443/r1/MN/GOV/7654321/registries/people",
 "headers": {"X-Road-Client": "MN/GOV/1234567/clinic"}}
```

When X-Road itself fails, and not the other organization, the error's code is `MEDIATOR`. On the ordinary port
`Information-Mediator-Client` is only what the holder of a key says about itself.

## Webhooks

A system subscribes with a key that has the `webhooks` permission:

```sh
curl https://messaging.example.mn/webhooks -H "Authorization: Bearer $KEY" \
  -H 'Content-Type: application/json' \
  -d '{"url": "https://tax.example.mn/hooks/messaging", "events": ["record.created"]}'
```

The answer has the `secret`, shown here only. A client gets only the events that
concern it, or that its permissions let it know of.

- The form is [Standard Webhooks](https://www.standardwebhooks.com): `webhook-id`,
  `webhook-timestamp` and `webhook-signature`, an HMAC-SHA256. Its libraries in other
  languages check it.
- An event is written in the transaction of the change it announces, so neither exists
  without the other.
- Any 2xx is success. Otherwise it is sent again after 10 seconds, 1, 5 and 30 minutes, and
  2, 6 and 12 hours, and then once a day, for more than three weeks in all. Redirects are not followed.
- A key has at most 20 webhooks. A slow receiver holds up no other: one webhook has at most four
  under way at a time. Nothing is sent for a key that ran out, or to a webhook that is disabled.
- `GET /webhooks/{id}/deliveries` shows what became of the last 100, and
  `POST /webhooks/{id}/retry` sends the failed ones again.
- An event can arrive twice, always with the same `webhook-id`. A block that receives with
  `Block.Receive` checks the signature and age and handles each event once.

## GovStack's API tests

GovStack publishes API tests for eight of its blocks. `conformance/run.mjs` runs them, as
published and at a fixed commit, against what answers on `http://localhost:3333`:

```sh
node conformance/run.mjs messaging
```

`conformance/blocks.json` lists the scenarios that pass. CI fails when one stops passing,
and also when one starts to and is not listed, so the list is always true. After making a
scenario pass, run it with `--update` and commit the list.

Consent's tests speak only HTTPS and send no key. The command puts a small proxy before the
block for them, which adds the key in `CONFORMANCE_KEY`. Identity's send a key that ran out in 2023:
there the block listens on port 3334, and the command answers on 3333 and puts the key in.
