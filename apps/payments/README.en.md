# Payments

[Монгол](README.md) · **English**

The person-to-government part (P2G) of GovStack's Payments building block. Another system sends a bill. A person pays it
at the block's page, or at their bank with the bill's number. The block tells the system, and adds up each day. Keys,
webhooks and the common settings are the same for every block: [Building blocks](../../docs/BLOCKS.en.md).

The block neither holds nor moves money. The payment provider or the bank puts it into the payee's account.

## Running it

```sh
createdb payments
export DATABASE_URL='postgres://postgres:postgrespassword@localhost:5432/payments?sslmode=disable'
export BLOCK_SECRET=$(openssl rand -hex 32)
export PAYMENTS_ADDRESS=https://pay.example.mn PAYMENTS_PROVIDER=simulated
go run . key add -name "Service portal" -can bills.manage,webhooks
go run .
```

| Variable | What |
| --- | --- |
| `PAYMENTS_ADDRESS` | The block's https address. The page and the provider's notices need it |
| `PAYMENTS_PROVIDER` | How the page is paid: `qpay`, `simulated` or `none`. There is no default |
| `PAYMENTS_ACCOUNT` | The treasury's IBAN (bank 0090). With it the page offers a transfer and a QR code. With `simulated` only an account of the bank 0000 is taken |
| `PAYMENTS_CARD` | Paying by card: only `simulated` so far, together with `PAYMENTS_PROVIDER=simulated` |
| `PAYMENTS_TIME_ZONE` | By whose clock a day is added up |
| `QPAY_URL`, `QPAY_USER`, `QPAY_PASSWORD`, `QPAY_INVOICE_CODE` | The four values that come with a QPay contract |

**`simulated` is not real.** Whoever has a page's address can mark its bill as paid, and no money moves. The page and the
log both say so. With `none`, only banks report payments, through the API below.

`qpay` has only been tried against an imitation of QPay. Before real money, make, pay and withdraw an invoice with QPay's
test account.

## Bills

```sh
curl https://pay.example.mn/v1/bills -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' -d '{
  "reference": "APP-2026-000123", "amount": 44000, "currency": "MNT", "description": "Stamp duty",
  "returnUrl": "https://service.example.mn/done", "notifyUrl": "https://service.example.mn/paid", "validMinutes": 60
}'
```

- Send the person to `payUrl` of the answer. `number` is what they type at their bank.
- `reference` is the caller's own. The same order again gets the same bill; with another amount it is a 409.
- Amounts are whole tugriks. Other currencies and fractions are refused.
- Banks, and whoever opens the page, read `description`: nothing about a person belongs there.
- `notifyUrl` only says that something changed. Ask `GET /v1/bills/{id}` whether it was paid. Webhooks: `bill.paid`,
  `bill.cancelled`, `bill.expired`, `payment.surplus`.
- The block takes nobody's word either: the page and the provider's notices are only reasons to ask the provider.

| State | Meaning |
| --- | --- |
| `open` | Waiting to be paid |
| `paid` | Paid |
| `expired` | The time is over. Money that comes late still makes it `paid` |
| `cancelled` | Taken back by the system |

Money that comes for a bill already paid or cancelled is kept apart as `surplus`. **The block does not refund**: people do.

## Merchants

A merchant is an organisation that people pay. A system that sends bills has one or more of them.

```sh
curl https://pay.example.mn/v1/merchants -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' -d '{
  "register": "1234567", "name": "The name", "latinName": "THE NAME", "category": "9399", "city": "ULAANBAATAR", "contact": "The finance office"
}'
```

1. The system (`bills.manage`) applies. `GET /merchants/lists.json` says what `category` and `city` may be.
2. The treasury (a key with `payments.settle`, or the block's window) lets it in, refuses or suspends it by
   `POST /v1/treasury/merchants/{number}/decision`. Whoever applied does not decide, except in a trial. Webhook: `merchant.decided`.
3. Once it is active, bills name its number in `merchant`. `GET /v1/merchants/{number}/qr` and `pageUrl` have the QR code to print.

Money that comes by a printed code is known by the merchant's number, and becomes a paid bill whose `reference` begins with `qr-`.

The QR code follows the Bank of Mongolia's [instruction](https://www.mongolbank.mn/mn/r/3245) (order A-1 of 2022, changed by A-147), its
[category codes](https://www.mongolbank.mn/mn/p/1307) and the [participants' BICs](https://www.mongolbank.mn/mn/p/1306), all in Mongolian.
`POST /merchants/read` holds any code against it. A trial's code names a bank that is not there (`TESTMNUB`). No code has been tried with
banks' apps or a real account. The instruction's table gives 42 as the length of field 26, which is the sum of the three values inside. The
block writes 54, with the numbers and lengths inside as EMVCo has it. The Bank of Mongolia has to confirm this.

## Banks

With a key that may `bills.collect`, GovStack's API: `GET /bills/{billId}` shows a bill, `POST /billTransferRequests`
says that it was paid. After a 202 the bill is paid; after a 400 the bank gives the money back. The same
`paymentReferenceID` again is safe. Give this permission only to who has received the money: the block believes them.

## Adding up

- `GET /v1/payments?day=2026-12-28`: every payment of a day for the caller's own bills.
- `GET /v1/report?day=2026-12-28`: sum and count by payee and channel. Needs `payments.report`.

## With the Registration block

A connection `payments` (`https://pay.example.mn`, `Authorization: Bearer …`), and `payment` in the settings:

```json
{
  "connection": "payments", "path": "/v1/bills",
  "send": [
    { "name": "reference", "value": "payment.id" }, { "name": "amount", "value": "payment.amount" },
    { "name": "currency", "value": "payment.currency" }, { "name": "description", "value": "payment.description" },
    { "name": "returnUrl", "value": "payment.returnUrl" }, { "name": "notifyUrl", "value": "payment.notifyUrl" },
    { "name": "validMinutes", "value": "60" }
  ],
  "url": "answer.payUrl", "reference": "answer.id",
  "checkPath": "/v1/bills/{payment.reference}", "paid": "answer.state = \"paid\"", "failed": "answer.state = \"cancelled\""
}
```

Do not call `expired` failed: late money is a payment too.

## The treasury

A key with `payments.settle` hands in the treasury's ISO 20022 statement:

```sh
curl https://pay.example.mn/v1/treasury/entries -H "Authorization: Bearer $KEY" -H 'Content-Type: application/xml' --data-binary @camt054.xml
```

- Both `camt.054` (a notice of money that came) and `camt.053` (the day's statement) are read. The same entry again changes nothing.
- Each entry is matched by its `EndToEndId`, which is the `paymentReferenceID` a bank gives, or by the bill's number in the remittance
  information. A transfer that nobody told of pays its bill, so people can pay from any bank without that bank connecting.
- The block does not guess at entries without a number, or with another amount or account. They stay in `unmatched` of
  `GET /v1/settlement?day=2026-12-31` for a person to decide. What was said to be paid and is not at the treasury is in `unsettled`.
- `PUT /v1/billers/{code}/account` says which account a biller's money goes to. Billers cannot change it, and each change is audited.

None of this has been tried with a real statement of the treasury.

## Not there

Payments from government to people (G2P), vouchers, the account mapper, refunds, asking a bank to request a payment
(`rtpRequest`), currencies other than the tugrik. More: [requirement by requirement](../../docs/GOVSTACK.en.md#payments).
