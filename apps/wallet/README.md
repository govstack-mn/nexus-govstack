# Wallet

**Монгол** · [English](README.en.md)

GovStack-ийн Wallet блок. Байгууллага цахим баримт олгоно, иргэн өөрийн төхөөрөмж дээр хадгалж, зөвхөн сонгосноо үзүүлнэ, нөгөө
байгууллага үзүүлснийг шалгана. Түлхүүр, webhook, нийтлэг тохиргоо бүх блокт ижил: [Building block-ууд](../../docs/BLOCKS.md).

## Ажиллуулах

```sh
createdb wallet
export DATABASE_URL='postgres://postgres:postgrespassword@localhost:5432/wallet?sslmode=disable'
export BLOCK_SECRET=$(openssl rand -hex 32)
export WALLET_ADDRESS=https://wallet.example.mn
go run . key add -name "Үйлчилгээний платформ" -can wallet.issue,wallet.verify,webhooks
go run .
```

| Хувьсагч | Юу |
| --- | --- |
| `WALLET_ADDRESS` | Блокийн https хаяг. Баримт бүрт бичигддэг тул дараа нь солихгүй |
| `WALLET_NAME`, `WALLET_LOGO` | Хуудасны нэр, лого |
| `WALLET_TRIAL` | `true` бол эндхийн баримт хуулийн хүчингүйг хуудсанд хэлнэ |
| `WALLET_SIGNIN_ISSUER`, `WALLET_SIGNIN_CLIENT_ID`, `WALLET_SIGNIN_CLIENT_SECRET` | Иргэн нэвтэрч баримтаа өөрөө авах OpenID Connect үйлчилгээ. Буцах хаяг нь `/app/callback` |

Баримтад гарын үсэг зурах түлхүүр `BLOCK_SECRET`-ээс гардаг. Нууцыг сольбол өмнө олгосон баримт хүчингүй болно.

## Яаж ажилладаг вэ

1. Админ баримтын төрөл (`PUT /v1/types/{key}`), хэн юу асууж болохыг (`PUT /v1/verifiers/{key}`) бүртгэнэ.
2. Иргэн `/app` хуудсанд нэвтэрч баримтаа авна, эсвэл байгууллагын илгээсэн саналыг (`POST /v1/offers`) нээж зургаан оронтой кодыг нь бичнэ.
3. Байгууллага хүсэлт үүсгэж (`POST /v1/requests`), холбоос эсвэл QR кодыг нь иргэнд өгнө. Иргэн хэн, яагаад, юу асууж байгааг хараад
   үзүүлнэ эсвэл татгалзана.
4. Байгууллага хариуг авна (`GET /v1/requests/{id}`, webhook `presentation.answered`).

- Олгох нь OpenID for Verifiable Credential Issuance 1.0, үзүүлэх нь OpenID for Verifiable Presentations 1.0. Эдгээрийг мэддэг өөр
  хэтэвч, шалгагч холбогдож чадна. Баримт нь ES256-аар гарын үсэг зурсан SD-JWT VC.
- `POST /v1/offers/{id}/revoke` баримтыг хүчингүй болгоно. Шалгагч үүнийг Token Status List-ээс харна.
- Бүх хаяг [openapi.json](openapi.json)-д бий.

## Өгөгдөл

Баримт иргэний хөтөчид шифрлэгдэж хадгалагдана, түлхүүрийг нь скрипт уншиж гаргах боломжгүй. Сервер баримтыг хадгалдаггүй: саналд бичсэн
мэдээллийг баримт авмагц, үзүүлсэн мэдээллийг нэг цагийн дараа устгана.

## Энд байхгүй зүйл

- Утасны апп, мөн түлхүүр утасны хамгаалалттай тоног төхөөрөмжид байгаа гэсэн баталгаа.
- Шалгагч ямар хэтэвчтэй ярьж байгаагаа мэдэх баталгаа.
- mdoc, W3C VC формат, сүлжээгүй үзүүлэх, сэргээх боломж: шинэ төхөөрөмжид баримтыг дахин авна.
- GovStack-ийн өөрийн ноорог API. Дэлгэрэнгүй: [шаардлага тус бүрээр](../../docs/GOVSTACK.md#wallet).
