# CMS

[Монгол](README.md) · **English**

GovStack's Content Management building block. Many websites in many languages are written, reviewed and published in one place. Keys,
webhooks and the common settings are the same for every block: [Building blocks](../../docs/BLOCKS.en.md).

## Running it

```sh
createdb cms
export DATABASE_URL='postgres://postgres:postgrespassword@localhost:5432/cms?sslmode=disable'
export BLOCK_SECRET=$(openssl rand -hex 32)
export CMS_ADDRESS=https://cms.example.mn
go run . key add -name "Publishing" -can cms.manage,webhooks
go run .
node example/make.mjs https://cms.example.mn "$KEY"   # an example site, if you want one
```

| Variable | What |
| --- | --- |
| `CMS_ADDRESS` | The https address at which visitors reach the sites: `/s/{site}` |
| `CMS_TRIAL` | With `true` every site says that it is a trial, and search engines are kept out |

## Sites and people

- An administrator makes a site and gives its people a role, by the e-mail address they have at the platform: reader, editor, publisher
  or manager. A role other than manager can be for one section only. Signing in, and the second factor, are the platform's.
- An editor writes a draft and sends it for review. A publisher publishes it, at once or at a set time, or returns it with a reason.
  Every version stays, and an earlier one can be brought back.
- A page with a picture that is not described, a video without captions or a link that leads nowhere is not published.
- A page can be moved: links inside the site follow it, and its old address leads to the new one.
- Shared content is changed in one place and shown on every page that has it.
- A site has its own colour, logo, menus, languages and, instead of the block's words, its own (`phrases`).

A site with a domain of its own has it in `address`. The proxy in front gives `https://its.mn/x` to the block as `/s/{site}/x` and keeps
the `Host` header.

## For other systems

- Everything the editors do is in the API: [openapi.json](openapi.json). Webhooks: `page.published`, `page.unpublished`, `form.sent`.
- `GET /v1/sites/{site}/export` is a zip with `site.json` and the files; `POST /v1/sites/{site}/import` takes it back, also elsewhere.
- Any published page is JSON with `?format=json`, for another front end. There are `sitemap.xml`, `llms.txt` and `_/feed.xml` too.
- `PUT /v1/kinds/{key}` adds a kind of content with its own fields and template, without changing the block.

## Data

Files are kept in the database. A file has an address that cannot be guessed, but whoever has the address can open it, published or
not. What visitors send with a form is encrypted and deleted after the days that the site says, 90 unless changed.

## What is not here

Themes, folders with rights of their own, comments, machine translation, visitor statistics and import from other systems such as WordPress.
More: [requirement by requirement](../../docs/GOVSTACK.en.md#cms).
