# Building block-ууд

**Монгол** · [English](BLOCKS.en.md)

Энд GovStack-ийн building block бүр бие даасан үйлчилгээ байна: өөрийн хаяг, контейнер,
өгөгдлийн сантай, бусад систем түүнийг HTTP-ээр дуудна. Платформын процессын хэсэг биш тул
платформгүйгээр ашиглаж болно, мөн ижил API-тай өөр бүтээгдэхүүнээр сольж болно.

Блок бүрд хэрэгтэй зүйл `backend/pkg/blocksdk` гэсэн нэг санд бий. Блокт өөрт нь зөвхөн
хүснэгтүүд болон route-уудын хийх ажил үлдэнэ.

| Юу | Хэрхэн |
| --- | --- |
| Хэн дуудаж байна | Систем бүр өөрийн түлхүүртэй. Түлхүүрийг нэг удаа харуулж, hash-ийг нь хадгална. Түлхүүр эрх болон минутад хийх хүсэлтийн хязгаартай |
| Админ | Платформоор нэвтэрч, блокийг tab болгон нээнэ. Зөвхөн блокийг ажиллуулдаг workspace-ийн админ орно |
| Төрх | Хуудас бүр `/look/look.css`-ийг эхэнд нь холбоно: платформын өнгө, үсэг, товч, хүснэгт, төлөвийн шошго, бараан горим. Блокийн өөрийн CSS-д зөвхөн түүнд өөр байдаг зүйл үлдэнэ |
| Хайлт | Юу ч гэж бичсэн олно: кирилл, латин, үгийн дараалал хамаагүй. Go, SQL-д `backend/pkg/find` (`Words`, `Match`, `Where`), хуудсанд `/look/find.js`-ийн `finds()`. Өөрөө `ILIKE`, `includes` бичихгүй |
| Толгой | Платформын гадна нээгддэг хуудас бүр ижил толгойтой: зүүн талд лого, нэр, хэсгүүд нь текстээр (утсан дээр ☰ товчны ард); баруун талд хайлт, хэл, хүн, гарах нь хүний цэсэнд. `/look/head.css`-ийг холбож, `/look/head.js`-ийн `head()`-ээр зурна, эсвэл мөн элементүүдийг HTML-д нь бичнэ. Хэлийг зөвхөн нүүр хуудсанд сонгоно |
| Хэмжээ | Нэг хүсэлт 1 MB хүртэл. Блок зарим route-дээ `MaxBody`-оор илүүг зөвшөөрч болно |
| Аудит | Хэн юу хийснийг өөрчлөлттэй нь нэг transaction-д бичнэ. Өгөгдлийн сан түүнийг засах, устгахыг хориглоно |
| Үйл явдал | Блок хоорондын webhook: гарын үсэгтэй, дахин илгээгддэг, нэг л удаа боловсруулагддаг |
| OpenAPI | `/openapi.json`. Баримт route-уудаасаа зөрвөл тест унана |
| Ашиглалт | Эхлэхдээ migration хийнэ; `/healthz`, `/ready`, `/metrics`, JSON лог; гадагш TLS 1.3, гэрчилгээ өгвөл дотогш мөн TLS 1.3 |

## Блок үүсгэх

```sh
apps/new-block.sh messaging
cd apps/messaging
TEST_DATABASE_URL='postgres://postgres:postgrespassword@localhost:5432/nexus_platform_test?sslmode=disable' go test ./...
```

Энэ нь нэг жишээ нөөцтэй `apps/sample` блокийг хуулна. Дараа нь хүснэгтүүд (`migrations/`),
route-ууд (`main.go`), `openapi.json`-ийг өөрчилж, `manifest.json`-д блокийн жинхэнэ хаягийг
бичнэ.

Дотор нь хүн ажилладаг, эсвэл өөр систем дууддаг блок `backend/pkg/blocksdk/blockapi`-аас хоёр
зүйл нэмж авна: SCIM 2.0-оор ирдэг хүн, бүлэг, мөн түлхүүрийг нь шифрлэсэн холболт. Хүснэгт нь
хамт ирнэ. Workflow, Registration хоёр үүн дээр хийгдсэн. `TEST_POOL_MAX_CONNS=1` блокийн тестийг
өгөгдлийн сангийн нэг холболтоор ажиллуулна. Нэг холболтоо барьсан хэрнээ дахиад нэгийг хүлээдэг
хүсэлт ингэж илэрнэ.

Иргэд өөрсдөө нээдэг хуудас `backend/pkg/blocksdk/signin`-ээр OpenID Connect-оор нэвтэрнэ. Scheduler, Wallet
хоёр үүнийг хэрэглэнэ.

## Ажиллуулах

```sh
createdb messaging
export DATABASE_URL='postgres://postgres:postgrespassword@localhost:5432/messaging?sslmode=disable'
export BLOCK_SECRET=$(openssl rand -hex 32)
go run . key add -name "Татварын систем" -can records.read,records.write   # түлхүүрийг нэг удаа харуулна
go run .                                                                   # http://localhost:8080
```

Контейнерээр, репогийн үндсэн хавтаснаас:

```sh
docker build -f apps/Dockerfile --build-arg BLOCK=messaging -t nexus-messaging .
```

| Хувьсагч | Юу |
| --- | --- |
| `DATABASE_URL` | Блокийн өөрийн өгөгдлийн сан, эсвэл `search_path`-аар заасан өөрийн schema |
| `BLOCK_SECRET` | Хамгийн багадаа 32 тэмдэгт. Webhook-ийн нууцууд үүнээс гардаг тул солибол хүлээн авагч бүр шинэ нууц авах ба блокийн шифрлэсэн мэдээллийг дахин уншиж чадахгүй |
| `BLOCK_RATE_PER_MINUTE` | Нэг түлхүүр минутад хийх хүсэлт, анхдагч нь 600 |
| `BLOCK_ISSUER_KEY`, `BLOCK_ISSUED_PERMISSIONS` | Зөвхөн sandbox-д: доор |
| `PORT` | Анхдагч нь 8080 |
| `TLS_CERT_FILE`, `TLS_KEY_FILE` | Блок өөрөө TLS 1.3-аар үйлчилнэ. Байхгүй бол өмнө нь TLS proxy тавина |
| `MEDIATOR_PEER_FILE`, `MEDIATOR_CERT_FILE`, `MEDIATOR_KEY_FILE`, `MEDIATOR_PORT`, `MEDIATOR_URL` | Өөр байгууллагатай солилцох: доор |
| `NEXUS_ISSUER` | Платформын хаяг. Байхгүй бол админы tab байхгүй, түлхүүрийг дээрх командаар удирдана |
| `BLOCK_CLIENT_ID` | Платформ дахь блокийн `client_id`, manifest-ийн `sso_client_id` |
| `BLOCK_WORKSPACE_ID` | Админууд нь блокийг удирдах workspace |
| `BLOCK_ADDRESS` | Блок өөрийн цонхонд нээгдэх `https://` хаяг: доор |
| `METRICS_TOKEN` | `/metrics`-ийн шаардах bearer token |
| `INTEGRATION_ALLOW_PRIVATE_TARGETS` | `1` бол webhook дотоод сүлжээ рүү, мөн энгийн HTTP-ээр явж болно. Блокууд нэг сүлжээн дотор бие биеэ дуудах үед хэрэгтэй |

Платформтой нэг домэйн дээрх блокийг shell дотор frame-д нээхгүй ([Апп](APPS.md)). Тийм блокийн manifest-д `embed: "new_tab"`,
`redirect_uris`-д `<BLOCK_ADDRESS>/callback` тавина. Блок шинэ цонхонд нээгдэж, хүн платформоор нэвтэрнэ. Эрх нь ижил: `BLOCK_WORKSPACE_ID`-ийн
админууд л удирдана. Блок платформын `/oauth2/token`, `/.well-known/jwks.json`-д хүрдэг байх ёстой.

`key list` түлхүүрүүдийг харуулна. `key revoke ID` түлхүүрийг webhook-уудтай нь хамт хүчингүй
болгоно.

## Sandbox

Жинхэнэ өгөгдөлгүй, тусдаа database-тай хуулбар блок. Хөгжүүлэгч платформын `/keys` хуудаснаас түлхүүрээ өөрөө авна: блок бүрд 3 хүртэл, 90 хоног хүчинтэй.

- Блокт: `BLOCK_ISSUER_KEY` (32-оос дээш тэмдэгт), `BLOCK_ISSUED_PERMISSIONS` (олгох эрхүүд, таслалаар).
- Платформд: `SANDBOX_URL`, `SANDBOX_BLOCKS` (`messaging=http://host:8080,…`), `SANDBOX_ISSUER_KEY` (дээрхтэй ижил).

Жинхэнэ өгөгдөлтэй блокт эдгээрийг тавихгүй. Reverse proxy `/issued-keys`-ийг гадагш нээхгүй.

## Өөр байгууллагатай, X-Road-оор

Нэг байгууллага дотор систем блокийг түлхүүрээр дуудна. Байгууллага хооронд түлхүүр солилцохгүй: тус бүр
[X-Road](https://x-road.global) security server-тэй, хоёр сервер хэн асууж байгааг бие биедээ нотолно.

- `MEDIATOR_PEER_FILE` нь security server-ийн өөрийн TLS гэрчилгээ, `MEDIATOR_CERT_FILE`, `MEDIATOR_KEY_FILE` нь блокийнх. Гурвууланг нь тавина.
- `MEDIATOR_PORT` нь хоёр дахь порт. Блок тэнд зөвхөн security server-т хариулна. Зөвхөн тэнд `X-Road-Client`-д итгэж, түлхүүрийг тоохгүй.
- `MEDIATOR_URL` (`https://ss.example.mn:8443`) нь блок гэрчилгээтэйгээ security server-ийг дуудах хаяг.

Хоёр чиглэл TLS 1.3. X-Road 7.8 мэдээллийн системтэй анхнаасаа зөвхөн 1.2-оор ярьдаг тул
`/etc/xroad/conf.d/local.ini`-д 1.3-ыг нэмж, `xroad-proxy`-г дахин асаана. 1.2-ыг үлдээнэ: серверийн өөрийн удирдлагад хэрэгтэй.

```ini
[proxy]
client-tls-protocols = TLSv1.3,TLSv1.2
client-tls-ciphers = TLS_AES_256_GCM_SHA384,TLS_AES_128_GCM_SHA256,TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384,TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256
```

**Хариулах тал.** Нөгөө системийг X-Road дахь нэрээр нь нэмнэ. Түлхүүр үүсэхгүй, id гарна. Тэр id-д юу уншиж болохыг олгоно:

```sh
registries key add -name "City hospital" -can registries.data -member MN/GOV/1234567/clinic
curl -X PUT https://registries.example.mn/v1/databases/people/grants/client:ID -H "Authorization: Bearer $KEY" \
  -H 'Content-Type: application/json' -d '{"services": ["data-read"], "fields": ["Number", "Name"]}'
```

**Асуух тал.** Workflow, Registration-ий холболт security server рүү заана:

```json
{"description": "The people registry", "url": "https://ss.example.mn:8443/r1/MN/GOV/7654321/registries/people",
 "headers": {"X-Road-Client": "MN/GOV/1234567/clinic"}}
```

Нөгөө байгууллага биш X-Road өөрөө алдаа гаргавал код нь `MEDIATOR`. Ердийн порт дээр
`Information-Mediator-Client` нь түлхүүр эзэмшигчийн өөрийнхөө тухай хэлсэн үг төдий.

## Webhook

`webhooks` эрхтэй түлхүүрээр бүртгүүлнэ:

```sh
curl https://messaging.example.mn/webhooks -H "Authorization: Bearer $KEY" \
  -H 'Content-Type: application/json' \
  -d '{"url": "https://tax.example.mn/hooks/messaging", "events": ["record.created"]}'
```

Хариунд зөвхөн энд харагдах `secret` ирнэ. Систем зөвхөн өөрт нь хамаатай,
эсвэл эрх нь хүрэх үйл явдлыг авна.

- Хэлбэр нь [Standard Webhooks](https://www.standardwebhooks.com): `webhook-id`,
  `webhook-timestamp`, `webhook-signature` (HMAC-SHA256). Бусад хэл дээрх бэлэн сангууд нь
  шууд шалгана.
- Үйл явдлыг өөрчлөлттэй нь нэг transaction-д бичдэг тул нэг нь нөгөөгүйгээр үлдэхгүй.
- 2xx хариу бүр амжилт. Үгүй бол 10 секунд, 1, 5, 30 минут, дараа нь 2, 6, 12 цагийн
  зайтай, цаашид өдөрт нэг удаа, нийт гурван долоо хоног гаруй дахин илгээнэ. Redirect-ийг дагахгүй.
- Нэг түлхүүр 20 хүртэл webhook-тэй. Удаан хүлээн авагч бусдыг хүлээлгэхгүй: нэг webhook-д зэрэг дөрвөөс
  илүүг илгээхгүй. Хугацаа нь дууссан түлхүүрт, унтраасан webhook-д илгээхгүй.
- `GET /webhooks/{id}/deliveries` сүүлийн 100 үйл явдал юу болсныг харуулна.
  `POST /webhooks/{id}/retry` амжилтгүй болсныг дахин илгээнэ.
- Нэг үйл явдал хоёр удаа ирж болно, `webhook-id` нь үргэлж ижил. `Block.Receive`-ээр хүлээн
  авдаг блок гарын үсэг, хугацааг шалгаж, үйл явдал бүрийг нэг удаа боловсруулна.

## GovStack-ийн API тестүүд

GovStack найман блокийнхоо API тестийг нийтэлсэн. `conformance/run.mjs` тэдгээрийг
нийтэлснээр нь, тогтсон commit дээр, `http://localhost:3333` хаягт ажиллаж байгаа зүйл рүү
ажиллуулна:

```sh
node conformance/run.mjs messaging
```

Давсан тестүүдийн жагсаалт `conformance/blocks.json`-д бий. Жагсаалтад байгаа тест унавал CI
унана. Жагсаалтад байхгүй тест давж эхэлсэн ч CI унана. Ингэснээр жагсаалт үргэлж үнэн байна.
Шинээр тест давуулсан бол `--update`-тэй ажиллуулж, жагсаалтыг commit хийнэ.

Consent-ийн тестүүд зөвхөн HTTPS-ээр, түлхүүргүй ханддаг. Тиймээс энэ команд блокийн өмнө жижиг
proxy тавьж, `CONFORMANCE_KEY` дэх түлхүүрийг нэмж өгнө. Identity-ийн тестүүд 2023 онд хугацаа нь
дууссан түлхүүр илгээдэг. Тэнд блок 3334 порт дээр ажиллаж, энэ команд 3333 дээр хүлээн авч
түлхүүрийг нь солино.
