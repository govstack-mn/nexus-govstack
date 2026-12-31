# Gate

**Монгол** · [English](README.en.md)

Админ системийг интернэтэд нээж, буцааж хаадаг блок. Вэб серверийн тохиргоонд гар хүрэхгүй: сервер дотоод сүлжээнээс ирээгүй хүсэлт бүрийг
энэ блокоос асууна. Түлхүүр, аудит, нийтлэг тохиргоо бүх блокт ижил: [Building block-ууд](../../docs/BLOCKS.md).

## Ажиллуулах

```sh
createdb gate
export DATABASE_URL='postgres://postgres:postgrespassword@localhost:5432/gate?sslmode=disable'
export BLOCK_SECRET=$(openssl rand -hex 32)
export GATE_DOORS='[{"host":"desk.example.mn","name":"Ажилтны дэлгэц","risk":"Нэвтрэх хуудас нь интернэтэд харагдана.","open":false}]'
go run .
```

`GATE_DOORS` нь ямар хаяг байгааг хэлнэ. `open` нь админ анх өөрчлөх хүртэлх байдал, `risk` нь нээх гэж буй хүнд харагдах анхааруулга.

## nginx

```nginx
server {
    server_name desk.example.mn;
    satisfy any;              # дотоод сүлжээ, эсвэл нээлттэй хаалга
    allow 192.168.0.0/16;
    deny all;
    auth_request /gate;
    location = /gate {
        internal;
        proxy_pass http://127.0.0.1:8080/open/$server_name;
        proxy_pass_request_body off;
        proxy_set_header Content-Length "";
    }
}
```

- Дотоод сүлжээнээс үргэлж нээгдэнэ, тиймээс админ өөрийгөө гадна үлдээхгүй.
- Блок зогсвол гаднаас бүгд хаагдана.
- Энэ нь зөвхөн хаягийг нээнэ. Хэн юу хийж болохыг систем өөрөө шийднэ.

Нээсэн, хаасан хүн бүр шалтгаанаа бичнэ. Аудитын бүртгэлд үлдэж, webhook `door.changed` явна. Хаягууд: [openapi.json](openapi.json).
