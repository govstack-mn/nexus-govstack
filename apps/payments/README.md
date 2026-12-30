# Payments

**Монгол** · [English](README.en.md)

GovStack-ийн Payments building block-ийн хүнээс төрд төлөх хэсэг (P2G). Өөр систем нэхэмжлэх өгнө. Хүн блокийн
хуудсаар, эсвэл банкаараа нэхэмжлэхийн дугаараар төлнө. Блок систем рүү мэдэгдэж, өдрийн тооцоог гаргана. Түлхүүр,
webhook, нийтлэг тохиргоо нь бүх блокт ижил: [Building block-ууд](../../docs/BLOCKS.md).

Блок мөнгө хадгалахгүй, шилжүүлэхгүй. Мөнгийг төлбөрийн систем, банк хүлээн авагчийн дансанд хийнэ.

## Ажиллуулах

```sh
createdb payments
export DATABASE_URL='postgres://postgres:postgrespassword@localhost:5432/payments?sslmode=disable'
export BLOCK_SECRET=$(openssl rand -hex 32)
export PAYMENTS_ADDRESS=https://pay.example.mn PAYMENTS_PROVIDER=simulated
go run . key add -name "Хурдан Платформ" -can bills.manage,webhooks
go run .
```

| Хувьсагч | Юу |
| --- | --- |
| `PAYMENTS_ADDRESS` | Блокийн https хаяг. Төлөх хуудас, төлбөрийн системийн мэдэгдэлд хэрэгтэй |
| `PAYMENTS_PROVIDER` | Хуудсаар юугаар төлөх: `qpay`, `simulated`, `none`. Анхдагч утгагүй, заавал бичнэ |
| `PAYMENTS_ACCOUNT` | Төрийн сангийн IBAN (банкны код 0090). Байвал хуудас дансаар болон QR кодоор төлөх аргыг харуулна. `simulated` үед зөвхөн 0000 кодтой данс авна |
| `PAYMENTS_CARD` | Картаар төлөх: одоогоор зөвхөн `simulated`, `PAYMENTS_PROVIDER=simulated`-тай хамт |
| `PAYMENTS_TIME_ZONE` | Өдрийн тооцоо аль цагаар |
| `QPAY_URL`, `QPAY_USER`, `QPAY_PASSWORD`, `QPAY_INVOICE_CODE` | QPay-ийн гэрээгээр өгдөг дөрвөн утга |

**`simulated` жинхэнэ биш.** Хуудасны хаягийг мэддэг хэн ч «төлсөн» болгож чадна, мөнгө шилжихгүй. Хуудас, лог хоёул үүнийг
хэлнэ. `none` үед зөвхөн банк доорх API-аар төлбөр мэдэгдэнэ.

`qpay`-г QPay-ийн дуураймал серверт л туршсан. Бодит мөнгөнөөс өмнө QPay-ийн туршилтын эрхээр нэхэмжлэх үүсгэх, төлөх,
цуцлахыг заавал шалгана.

## Нэхэмжлэх

```sh
curl https://pay.example.mn/v1/bills -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' -d '{
  "reference": "APP-2026-000123", "amount": 44000, "currency": "MNT", "description": "Улсын тэмдэгтийн хураамж",
  "returnUrl": "https://service.example.mn/done", "notifyUrl": "https://service.example.mn/paid", "validMinutes": 60
}'
```

- Хүнийг хариуны `payUrl` руу явуулна. `number` нь банкаар төлөхөд бичих дугаар.
- `reference` нь дуудагчийн өөрийн дугаар. Ижил хүсэлтийг давтахад ижил нэхэмжлэх ирнэ, өөр дүнтэй бол 409.
- Дүн бүхэл төгрөг. Өөр валют, бутархай дүн авахгүй.
- `description`-ийг банк ч, хуудас нээсэн хүн ч уншина: хүний мэдээлэл бичихгүй.
- `notifyUrl` нь юм өөрчлөгдсөнийг л хэлнэ. Төлөгдсөн эсэхийг `GET /v1/bills/{id}`-ээс асууна. Webhook: `bill.paid`,
  `bill.cancelled`, `bill.expired`, `payment.surplus`.
- Блок өөрөө ч хэний үгэнд итгэхгүй: хуудас, төлбөрийн системийн мэдэгдэл хоёул зөвхөн асуух шалтаг.

| Төлөв | Утга |
| --- | --- |
| `open` | Төлөхийг хүлээж байна |
| `paid` | Төлөгдсөн |
| `expired` | Хугацаа дууссан. Хоцорсон мөнгө орж ирвэл `paid` болно |
| `cancelled` | Систем цуцалсан |

Төлөгдсөн, цуцлагдсан нэхэмжлэхэд дахин орсон мөнгийг `surplus` гэж тусад нь бүртгэнэ. **Буцаан олголтыг блок хийхгүй**, хүн
хийнэ.

## Мерчант

Мерчант нь төлбөр хүлээн авагч байгууллага. Нэхэмжлэх илгээдэг систем нэг буюу хэд хэдэн мерчанттай.

```sh
curl https://pay.example.mn/v1/merchants -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' -d '{
  "register": "1234567", "name": "Байгууллагын нэр", "category": "9399", "city": "ULAANBAATAR", "contact": "Санхүүгийн алба"
}'
```

1. Систем (`bills.manage`) хүсэлт гаргана. `category`, `city`-д юу бичихийг `GET /merchants/lists.json` хэлнэ.
2. Төрийн сан (`payments.settle` түлхүүр эсвэл блокийн цонх) `POST /v1/treasury/merchants/{number}/decision`-оор батлах, татгалзах,
   түдгэлзүүлэхийг шийднэ. Хүсэлт гаргасан хүн өөрөө батлахгүй, туршилтын горимоос бусад үед. Webhook: `merchant.decided`.
3. Идэвхтэй болмогц нэхэмжлэхийн `merchant`-д дугаарыг нь бичнэ. `GET /v1/merchants/{number}/qr` болон `pageUrl` нь хэвлэх тогтмол QR код.

Тогтмол кодоор орсон мөнгийг мерчантын дугаараар таньж, төлөгдсөн нэхэмжлэх үүсгэнэ (`reference` нь `qr-` гэж эхэлнэ).

QR код нь Монголбанкны [«QR кодын мессежийн бүтэц, заавар»](https://www.mongolbank.mn/mn/r/3245) (А-1, 2022, А-147-гоор өөрчилсөн),
[мерчантын ангиллын код](https://www.mongolbank.mn/mn/p/1307), [оролцогчдын BIC](https://www.mongolbank.mn/mn/p/1306)-ийг дагана.
`POST /merchants/read` аливаа кодыг энэ зааварт тулгана. Туршилтын код байхгүй банк (`TESTMNUB`) руу заана. Банкны аппуудаар, бодит
дансаар туршаагүй. Зааврын хүснэгтэд 26 дугаар талбарын уртыг 42 гэсэн нь дотоод гурван утгын нийлбэр. Блок EMVCo-ийн дүрмээр
дотоод дугаар, уртыг оролцуулан 54 гэж бичнэ. Үүнийг Монголбанкаар баталгаажуулах шаардлагатай.

## Банк

`bills.collect` эрхтэй түлхүүрээр GovStack-ийн API: `GET /bills/{billId}` нэхэмжлэхийг харна, `POST /billTransferRequests`
төлснийг мэдэгдэнэ. Хариу 202 бол нэхэмжлэх төлөгдсөн, 400 бол банк мөнгийг буцаана. Ижил `paymentReferenceID` давтахад
аюулгүй. Энэ эрхийг зөвхөн мөнгийг нь хүлээн авсан байгууллагад өгнө: үгэнд нь блок итгэнэ.

## Төрийн сан

`payments.settle` эрхтэй түлхүүрээр Төрийн сангийн ISO 20022 хуулгыг өгнө:

```sh
curl https://pay.example.mn/v1/treasury/entries -H "Authorization: Bearer $KEY" -H 'Content-Type: application/xml' --data-binary @camt054.xml
```

- `camt.054` (орлогын мэдэгдэл), `camt.053` (өдрийн хуулга) хоёуланг уншина. Ижил орлогыг дахин илгээхэд юу ч өөрчлөгдөхгүй.
- Орлого бүрийг `EndToEndId` буюу банкны хэлсэн `paymentReferenceID`-аар, эсвэл гүйлгээний утга дахь нэхэмжлэхийн дугаараар тулгана.
  Хэн ч мэдэгдээгүй шилжүүлэг нэхэмжлэхээ өөрөө төлнө. Тиймээс аль ч банкнаас холболтгүйгээр төлж болно.
- Дугааргүй, дүн эсвэл данс нь зөрсөн орлогыг блок таамаглахгүй. `GET /v1/settlement?day=2026-12-31`-ийн `unmatched`-д
  үлдэж, хүн шийднэ. Төлсөн гэсэн ч Төрийн санд ороогүй нь `unsettled`-д гарна.
- `PUT /v1/billers/{code}/account` хүлээн авагчийн орлого орох дансыг тогтооно. Хүлээн авагч өөрөө сольж чадахгүй, өөрчлөлт аудитад үлдэнэ.

Төрийн сангийн жинхэнэ хуулгаар туршаагүй.

## Тооцоо

- `GET /v1/payments?day=2026-12-28`: дуудагчийн өөрийн нэхэмжлэхэд тухайн өдөр орсон төлбөр бүр. `settledAt` нь Төрийн санд орсон цаг.
- `GET /v1/report?day=2026-12-28`: хүлээн авагч, суваг бүрээр нийт дүн, тоо. `payments.report` эрхтэй.

## Registration блоктой холбох

`payments` гэсэн холболт (`https://pay.example.mn`, `Authorization: Bearer …`), тохиргооны `payment`:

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

`expired`-ийг `failed` гэж бичихгүй: хоцорсон мөнгө мөн төлбөр.

## Байхгүй зүйл

Төрөөс хүнд олгох төлбөр (G2P), ваучер, данс холбох бүртгэл, буцаан олголт, банк руу төлөх хүсэлт илгээх
(`rtpRequest`), төгрөгөөс өөр валют. Дэлгэрэнгүй: [шаардлага тус бүрээр](../../docs/GOVSTACK.md#payments).
