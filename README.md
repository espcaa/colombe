<img src="assets/screenshot.png" alt="colombe with a conversation open and a reply being written" width="800">

# colombe

A simple, modern and fast experimental webmail client written in go!

What works now:

- pretty good email rendering
- downloading attachments
- remote images blocked by default
- basic email sending/replying
- mobile responsive ui
- realtime updates, you can view new emails without reloading
- conversations view, like a desktop email client

Not yet (but soon hopefully):

- Read/unread
- Search
- Deleting
- Bcc, cc, ...
- Sending attachments

## Setup

You need docker, `sqlite3`, and a mail server with imap and smtp.

1. Get the compose file

```
mkdir colombe && cd colombe
curl -O https://raw.githubusercontent.com/espcaa/colombe/main/docker-compose.yml
```

2. Make a key to encrypt user passwords.

```
echo "IMAP_ENCRYPTION_KEY=$(openssl rand -hex 32)" > .env
```

3. Start it

```
docker compose up -d
```

4. Add your domain, only emails from the domains you add can log in

```
sudo sqlite3 data/colombe.db "INSERT INTO domains (name, imap_host, smtp_host) VALUES ('example.com', 'imap.example.com', 'smtp.example.com')"
```

The default settings is tls with ports 993 (imap) and 465 (smtp). if your mail server is different, you can change it:

```
sudo sqlite3 data/colombe.db "UPDATE domains SET smtp_port = 587, smtp_encryption = 'starttls' WHERE name = 'example.com'"
```

(Same thing with `imap_port` and `imap_encryption` which can be `tls`, `starttls` or `none`.)

5. Put it behind a reverse proxy with https, then log in and email!

## Reverse proxy

You need https to log in.\
One simple way is to use [caddy](https://caddyserver.com/):

```
webmail.example.com {
	reverse_proxy localhost:8080
}
```

We rate limit login attempts per ip, so we need to know which header has the visitor's real ip. You need to set it in `.env` and run `docker compose up -d` again.

```
# for caddy
CLIENT_IP_HEADER=X-Forwarded-For
```

- no proxy: leave it empty, or anyone could fake their ip
- caddy, nginx, traefik: `X-Forwarded-For` (nginx has to be configured to send it)
- cloudflare: `CF-Connecting-IP`

## Development

You need go>=1.27.1, templ, sqlc and air.
Create a `.env` with an `IMAP_ENCRYPTION_KEY` ([same as in the setup](#setup)), then run:

```
make dev
```

It runs on http://localhost:8080 and should reloads when you change a file! \
Everything is stored in `data/colombe.db`, set `DB_PATH` in `.env` to change it.

## Contributing

If an llm could fix it with one prompt, open an issue instead of a pr. For anything else, I'll happily review prs :)

## License

[AGPL-3.0](LICENSE)
