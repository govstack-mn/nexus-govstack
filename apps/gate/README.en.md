# Gate

[Монгол](README.md) · **English**

A block with which an administrator opens a system to the internet and closes it again. Nobody touches the web server's configuration: for
every request that is not from the inside, the server asks this block. Keys, audit and common settings are as in every block:
[Building blocks](../../docs/BLOCKS.en.md).

## Running it

```sh
createdb gate
export DATABASE_URL='postgres://postgres:postgrespassword@localhost:5432/gate?sslmode=disable'
export BLOCK_SECRET=$(openssl rand -hex 32)
export GATE_DOORS='[{"host":"desk.example.mn","name":"The staff page","risk":"Its sign-in page is seen from the internet.","open":false}]'
go run .
```

`GATE_DOORS` says which addresses there are. `open` is how one is until an administrator first changes it, and `risk` is the warning to
whoever is about to open it.

## nginx

```nginx
server {
    server_name desk.example.mn;
    satisfy any;              # from the inside, or through an open door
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

- The inside always gets in, so an administrator cannot lock themselves out.
- When the block is down, everything is closed from the outside.
- This opens an address only. Who may do what there is for the system itself.

Whoever opens or closes says why. It stays in the audit log, and the webhook `door.changed` tells of it. Addresses: [openapi.json](openapi.json).
