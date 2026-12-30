# Scheduler

[Монгол](README.md) · **English**

GovStack's Scheduler building block. It schedules events, gives out the time of people, rooms and windows without giving it twice, reminds
them and keeps who came. People book a time at a service window themselves, on the page `/book`. Keys, webhooks and the
common settings are the same for every block: [Building blocks](../../docs/BLOCKS.en.md).

## Running it

```sh
createdb scheduler
export DATABASE_URL='postgres://postgres:postgrespassword@localhost:5432/scheduler?sslmode=disable'
export BLOCK_SECRET=$(openssl rand -hex 32)
export SCHEDULER_ADDRESS=https://tsag.example.mn
go run . key add -name "Service platform" -can scheduler.manage,webhooks
go run .
```

| Variable | What |
| --- | --- |
| `SCHEDULER_ADDRESS` | The block's https address, for the booking page and the links in alerts |
| `SCHEDULER_TIME_ZONE` | The zone of working hours. `Asia/Ulaanbaatar` unless said |
| `SCHEDULER_NAME`, `SCHEDULER_LOGO` | The page's name and logo |
| `SCHEDULER_TRIAL` | With `true` the page and every alert say that this is a trial |
| `SCHEDULER_SMS` | With `true` those without an e-mail are sent a text through Messaging |
| `SCHEDULER_SIGNIN_ISSUER`, `SCHEDULER_SIGNIN_CLIENT_ID`, `SCHEDULER_SIGNIN_CLIENT_SECRET` | The OpenID Connect provider where people sign in, with `/book/callback` to return to. Without it times are shown but not booked |

Alerts go through the connection named `messaging` (`PUT /v1/connections/messaging`). Without it times are booked, but nobody is written to.

## Service windows

An office is one document with its windows, hours, services and closed days. The block's own page edits it too.

```sh
curl -X PUT https://tsag.example.mn/v1/offices/tuv -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' -d '{
  "name": "Service centre", "address": "Ulaanbaatar", "open": true,
  "organizer": {"name": "Head of the centre", "email": "office@example.mn"},
  "windows": [{"key": "w1", "name": "Window 1", "hours": [{"day": 1, "from": "09:00", "to": "13:00"}]}],
  "services": [{"key": "passport", "name": "Order a passport", "minutes": 20, "noticeHours": 2, "daysAhead": 30}],
  "closures": [{"day": "2027-01-01", "reason": "New year"}]
}'
```

- `day`: 1 is Monday, 7 is Sunday.
- A change that touches somebody's booking answers 409 `AFFECTED` and saves nothing. With `"cancelAffected": true` those bookings are
  cancelled and the people told.
- `GET /v1/offices/{key}/bookings?from=…&to=…`: who comes when. `POST /v1/bookings/{id}/attendance` (`attended`, `no-show`),
  `POST /v1/bookings/{id}/cancel` (`reason`).
- People sign in to book. The block takes their name and e-mail, and neither asks for nor keeps a national number.

## GovStack's API

`/event`, `/entity`, `/resource`, `/subscriber`, `/affiliation`, `/appointment`, `/alert_schedule`, `/message` and `/log` each have
`/new`, `/modifications` and `/list_details`. Free time is at `/resource/availability`. [openapi.json](openapi.json) describes all of it.

- A key with `scheduler.manage` sees only the entities it opened. `scheduler.all` sees everything and changes the settings.
- Webhooks: `appointment.booked`, `appointment.cancelled`, `appointment.attendance`, `alert.sent`, `alert.failed`, `scheduler.alarm`.
- `GET /v1/report`: bookings, attendance and alerts in numbers. `PUT /v1/settings`: whom to tell when something is wrong, and from what limit.

## Data

Contacts and the content of alerts are encrypted in the database. The name and contacts of a person are deleted 90 days after the last
appointment. What was logged does not change.

## What is not here

An SMS provider, Pub/Sub, repeating events, a waiting list and a queue display. More: [requirement by requirement](../../docs/GOVSTACK.en.md#scheduler).
