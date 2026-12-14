# Miniflux Sidekick

A small service that runs next to [Miniflux](https://miniflux.app). It marks unread entries as read when they match a killfile rule, and publishes a weekly feed that lists what it filtered and which rule matched. Nothing is deleted. Filtered entries stay in Miniflux as read.

Miniflux has its own block rules, but they drop entries before they are stored and give no way to see what was dropped. Use the sidekick for patterns you want to review.

## Killfile

```
ignore-article "<feed url fragment or *>" "<attribute> <operator> <value>"
```

Attributes: `title`, `content`, `url`, `author`, `tag`.

Operators: `=~` regex (Go RE2), `!~` no regex match, `#` contains any word of a comma list, `!#` contains none.

The first matching rule wins. A rule only applies to feeds whose URL contains the feed fragment. Invalid rules stop the service at start. A broken reload keeps the old rules and logs the error.

```
ignore-article * "title =~ \[Sponsor\]"
ignore-article "https://simonwillison.net" "url =~ /datasette-"
```

## Weekly digest feed

`GET /feed.json` is an JSON Feed with one entry per completed ISO week. Each entry lists the filtered posts grouped by rule. Subscribe to it in Miniflux with the `MF_PUBLIC_URL` address. The sidekick never filters its own feed.

Miniflux refuses private network addresses for feeds. If the sidekick runs on the same host, set `FETCHER_ALLOW_PRIVATE_NETWORKS=1` on Miniflux.

`GET /` shows the active rules.

## Webhook

Set `MF_WEBHOOK_SECRET` to enable `POST /webhook`. In Miniflux, go to Settings, Integrations, Webhook. Enable it, set the URL to `<MF_PUBLIC_URL>/webhook` and copy the secret Miniflux shows. Every correctly signed request starts a sweep right away. The payload is ignored and the sweep reads entries from the API, so a missed webhook (Miniflux does not retry) is caught by the next timed sweep. Requests that arrive during a sweep are merged into one follow-up sweep.

If the sidekick runs on a private network, set `INTEGRATION_ALLOW_PRIVATE_NETWORKS=1` on Miniflux.

## Configuration

Every setting is a flag or an `MF_` environment variable.

| Env | Meaning |
| --- | --- |
| `MF_API_ENDPOINT` | Miniflux base URL |
| `MF_API_KEY` | Miniflux API key (Settings, API Keys) |
| `MF_KILLFILE` | killfile path or http(s) URL |
| `MF_STATE` | file that records filtered entries |
| `MF_PUBLIC_URL` | URL Miniflux uses to reach the sidekick, no trailing slash |
| `MF_WEBHOOK_SECRET` | optional, enables `POST /webhook` |
| `MF_INTERVAL` | time between sweeps and rule reloads, default `5m` |
| `MF_ADDR` | listen address, default `:8080` |
| `MF_DRY_RUN` | any value: log matches, change nothing, record nothing |

Start with `MF_DRY_RUN` set and read the log before turning it off.

## Run

```
docker compose up
go test ./...
```
