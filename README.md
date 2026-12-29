## dev env setup instructions

to run this, you need to have:

- templ
- sqlc
- go>=1.27.1

dev env:

```
make dev
```

everything is stored in `data/colombe.db`. \
you can configure the path by adding a `DB_PATH` to your .env

## adding a domain

```
sqlite3 data/colombe.db "INSERT INTO domains (name, imap_host, smtp_host) VALUES ('example.com', 'imap.example.com', 'smtp.example.com')"
```

see `db/migrations/001_init.sql`

## reverse proxy

login attempts are limited per ip, so behind a reverse proxy the app needs to know which header has the visitor's real ip. set it in `.env`:

```
CLIENT_IP_HEADER=X-Forwarded-For
```

- no proxy: leave it empty, or anyone could fake their ip
- caddy, nginx, traefik: `X-Forwarded-For` (nginx has to be configured to send it)
- cloudflare: `CF-Connecting-IP`
