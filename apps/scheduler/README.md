# Scheduler

**Монгол** · [English](README.en.md)

GovStack-ийн Scheduler building block. Арга хэмжээ товлож, хүн, өрөө, цонхны цагийг давхцуулалгүй олгож, сануулж, ирцийг бүртгэнэ.
Иргэн үйлчилгээний цонхны цагаа `/book` хуудсаар өөрөө авна. Түлхүүр, webhook, нийтлэг тохиргоо нь бүх блокт ижил:
[Building block-ууд](../../docs/BLOCKS.md).

## Ажиллуулах

```sh
createdb scheduler
export DATABASE_URL='postgres://postgres:postgrespassword@localhost:5432/scheduler?sslmode=disable'
export BLOCK_SECRET=$(openssl rand -hex 32)
export SCHEDULER_ADDRESS=https://tsag.example.mn
go run . key add -name "Хурдан Платформ" -can scheduler.manage,webhooks
go run .
```

| Хувьсагч | Юу |
| --- | --- |
| `SCHEDULER_ADDRESS` | Блокийн https хаяг. Захиалгын хуудас, мэдэгдлийн холбоост хэрэгтэй |
| `SCHEDULER_TIME_ZONE` | Ажлын цаг аль бүсээр. Анхдагч нь `Asia/Ulaanbaatar` |
| `SCHEDULER_NAME`, `SCHEDULER_LOGO` | Хуудасны нэр, лого |
| `SCHEDULER_TRIAL` | `true` бол хуудас, мэдэгдэл бүр туршилт гэдгээ хэлнэ |
| `SCHEDULER_SMS` | `true` бол имэйлгүй хүнд Messaging-ээр SMS явуулна |
| `SCHEDULER_SIGNIN_ISSUER`, `SCHEDULER_SIGNIN_CLIENT_ID`, `SCHEDULER_SIGNIN_CLIENT_SECRET` | Иргэн нэвтрэх OpenID Connect үйлчилгээ. Буцах хаяг нь `/book/callback`. Байхгүй бол цаг захиалахгүй, зөвхөн харна |

Мэдэгдэл `messaging` нэртэй холболтоор явна (`PUT /v1/connections/messaging`). Холболтгүй бол цаг олгоно, харин мэдэгдэл очихгүй.

## Үйлчилгээний цонх

Төвийг цонх, ажлын цаг, үйлчилгээ, амрах өдөртэй нь нэг баримтаар өгнө. Блокийн цонхоор ч засна.

```sh
curl -X PUT https://tsag.example.mn/v1/offices/tuv -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' -d '{
  "name": "Үйлчилгээний төв", "address": "Улаанбаатар", "open": true,
  "organizer": {"name": "Төвийн ахлах", "email": "office@example.mn"},
  "windows": [{"key": "w1", "name": "1-р цонх", "hours": [{"day": 1, "from": "09:00", "to": "13:00"}]}],
  "services": [{"key": "passport", "name": "Гадаад паспорт захиалах", "minutes": 20, "noticeHours": 2, "daysAhead": 30}],
  "closures": [{"day": "2027-01-01", "reason": "Шинэ жил"}]
}'
```

- `day`: 1 нь даваа, 7 нь ням.
- Өөрчлөлт захиалсан хүний цагт хүрвэл 409 `AFFECTED` ирж, юу ч хадгалахгүй. `"cancelAffected": true` нэмбэл тэдгээрийг цуцалж, хүмүүст
  мэдэгдэнэ.
- `GET /v1/offices/{key}/bookings?from=…&to=…`: хэн хэзээ ирэх. `POST /v1/bookings/{id}/attendance` (`attended`, `no-show`),
  `POST /v1/bookings/{id}/cancel` (`reason`).
- Иргэн нэвтэрч байж захиална. Блок нэр, имэйлийг нь л авна. Регистрийн дугаар авахгүй, хадгалахгүй.

## GovStack-ийн API

`/event`, `/entity`, `/resource`, `/subscriber`, `/affiliation`, `/appointment`, `/alert_schedule`, `/message`, `/log` бүр
`/new`, `/modifications`, `/list_details`-тэй. Сул цаг: `/resource/availability`. Бүгдийг [openapi.json](openapi.json) тайлбарлана.

- `scheduler.manage` түлхүүр зөвхөн өөрийн нээсэн байгууллагыг харна. `scheduler.all` бүгдийг харж, тохиргоог өөрчилнө.
- Webhook: `appointment.booked`, `appointment.cancelled`, `appointment.attendance`, `alert.sent`, `alert.failed`, `scheduler.alarm`.
- `GET /v1/report`: захиалга, ирц, мэдэгдлийн тоо. `PUT /v1/settings`: хэвийн бус үед хэнд, ямар босгоор мэдэгдэх.

## Мэдээлэл

Холбоо барих мэдээлэл, мэдэгдлийн агуулга database-д шифрлэгдсэн. Сүүлийн цагаас нь 90 хоног өнгөрсөн иргэний нэр, холбоосыг устгана.
Бүртгэлийн мөр (`logs`) өөрчлөгдөхгүй.

## Байхгүй зүйл

SMS илгээгч, Pub/Sub, давтагддаг арга хэмжээ, хүлээлгийн жагсаалт, дарааллын дэлгэц. Дэлгэрэнгүй:
[шаардлага тус бүрээр](../../docs/GOVSTACK.md#scheduler).
