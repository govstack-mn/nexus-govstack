# Wallet

[Монгол](README.md) · **English**

GovStack's Wallet building block. Organizations issue digital credentials, people keep them on their own device and show only what
they choose, and organizations check what was shown. Keys, webhooks and the common settings are the same for every block:
[Building blocks](../../docs/BLOCKS.en.md).

## Running it

```sh
createdb wallet
export DATABASE_URL='postgres://postgres:postgrespassword@localhost:5432/wallet?sslmode=disable'
export BLOCK_SECRET=$(openssl rand -hex 32)
export WALLET_ADDRESS=https://wallet.example.mn
go run . key add -name "Service platform" -can wallet.issue,wallet.verify,webhooks
go run .
```

| Variable | What |
| --- | --- |
| `WALLET_ADDRESS` | The block's https address. It is in every credential, so it does not change later |
| `WALLET_NAME`, `WALLET_LOGO` | The page's name and logo |
| `WALLET_TRIAL` | With `true` the page says that nothing here has legal force |
| `WALLET_SIGNIN_ISSUER`, `WALLET_SIGNIN_CLIENT_ID`, `WALLET_SIGNIN_CLIENT_SECRET` | The OpenID Connect provider where people sign in to get a credential themselves, with `/app/callback` to return to |

The keys that credentials are signed with come from `BLOCK_SECRET`. With another secret, what was issued before is no longer valid.

## How it works

1. An administrator registers a type of credential (`PUT /v1/types/{key}`) and who may ask for what (`PUT /v1/verifiers/{key}`).
2. A person gets a credential on the page `/app` by signing in, or opens an offer that an organization made (`POST /v1/offers`)
   and types its six digits.
3. An organization asks (`POST /v1/requests`), and gives the person the link or its QR code. The person sees who asks, why and for what,
   and shows it or refuses.
4. The organization reads the answer (`GET /v1/requests/{id}`, webhook `presentation.answered`).

- Issuing is OpenID for Verifiable Credential Issuance 1.0 and showing is OpenID for Verifiable Presentations 1.0, so another wallet or
  verifier that speaks them can take part. Credentials are SD-JWT VC, signed with ES256.
- `POST /v1/offers/{id}/revoke` takes a credential back. A verifier sees it in a Token Status List.
- What the block is asked to do is in [openapi.json](openapi.json).

## Data

Credentials are kept encrypted in the person's browser, with keys that a script cannot read out. The server does not have them. It deletes
the claims of an offer when the credential is fetched, and what was shown after an hour.

## What is not here

- A phone application, and keys that are certain to be in the phone's secure hardware.
- A proof to the verifier of which wallet it is speaking to.
- mdoc and W3C VC formats, showing without a network, and recovery: on a new device a credential is issued again.
- GovStack's own draft API. More: [requirement by requirement](../../docs/GOVSTACK.en.md#wallet).
