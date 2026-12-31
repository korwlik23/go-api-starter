# go-api-starter

Go + Gin API starter และ OpenAPI source of truth สำหรับ `go-lang-starter` suite

> สถานะปัจจุบัน: มี API process/config/HTTP/database foundation และ personal
> Back Office baseline พร้อมต่อยอดเป็น project ใหม่ได้ โดย SaaS tenancy/billing
> ยังแยกไว้สำหรับ `go-lang-starter-saas`

## Stack

- Go module: `github.com/korwlik23/go-api-starter`
- HTTP transport: Gin
- Persistence: GORM
- Migrations: Goose
- Contract validation: kin-openapi และ oapi-codegen runtime
- Primary database: PostgreSQL
- First-class local profile: MariaDB/XAMPP
- Compatibility profile: Oracle MySQL 8.4.11 (ผ่าน disposable integration tests แล้ว)

## Responsibilities

Repository นี้เป็นเจ้าของ:

- API runtime, workers, migrations และ bootstrap commands
- bounded-context business logic และ persistence adapters
- OpenAPI source/bundles สำหรับ Admin, Public และ Site server
- database-profile compatibility tests
- authentication, opaque server-side sessions, CSRF/CORS และ rate limiting
- permission-based authorization แบบ default deny โดยไม่ hardcode role name
- locale registry และ translation catalog ที่ system permission จัดการได้
- system settings, in-app notifications และ durable operations jobs
- profile/password self-service พร้อม session invalidation และ permission guards
- catalog import/export, backup manifest verification, local/SMTP mail providers และ local/S3 private media storage

ฟีเจอร์ที่ตั้งใจให้เป็น provider/module ต่อเติมภายหลัง ได้แก่ legal/demo content seed; ไม่ฝัง SaaS
tenancy, billing, subscription หรือ Stripe ไว้ใน starter ส่วนตัว

Admin และ Site ต้องใช้ generated clients จาก immutable OpenAPI artifacts ห้าม import
runtime source จาก repository นี้โดยตรง

## Development prerequisites

- Go `1.26.12`
- PostgreSQL หรือ dedicated MariaDB/XAMPP test database
- Docker สำหรับ disposable integration profiles

ติดตั้งและตรวจ module dependencies:

```powershell
go mod download
go mod verify
```

คำสั่งมาตรฐาน:

```powershell
go test ./...
go build ./cmd/api
go run ./cmd/api
```

`cmd/api` เป็น process-lifecycle entry point ของ runtime composition ส่วน `cmd/migrate`,
`cmd/bootstrap` และ `cmd/backup` ใช้สำหรับ schema, local foundation และ backup manifest
ตามลำดับ

## Mail delivery

ค่าเริ่มต้น `MAIL_DRIVER=local` เขียนข้อความลง `MAIL_LOCAL_ROOT` เพื่อให้ development
ตรวจเนื้อหาได้โดยไม่ต้องมี SMTP server หากเลือก `MAIL_DRIVER=smtp` ต้องกำหนด
`MAIL_SMTP_HOST`, `MAIL_SMTP_PORT`, `MAIL_FROM` และ `MAIL_TLS_MODE` โดยโหมด TLS ที่
รองรับคือ `starttls` และ `implicit`; `none` ใช้ได้เฉพาะ SMTP ที่ `localhost` หรือ IP
loopback เท่านั้น กำหนด `MAIL_SMTP_USERNAME` และ `MAIL_SMTP_PASSWORD` เป็นคู่ และส่ง
password ผ่าน environment/secret manager เท่านั้น

ตัวแปรทั้งหมดมีตัวอย่างใน `.env.example` และ database-specific `.env.*.example`:

| Variable | Default | Description |
| --- | --- | --- |
| `MAIL_DRIVER` | `local` | `local` หรือ `smtp` |
| `MAIL_LOCAL_ROOT` | `./var/mail` | Directory สำหรับข้อความใน local mail sink |
| `MAIL_SMTP_HOST` | — | SMTP hostname หรือ IP |
| `MAIL_SMTP_PORT` | `587` | SMTP port |
| `MAIL_SMTP_USERNAME` | — | Optional SMTP username; ต้องกำหนดพร้อม password |
| `MAIL_SMTP_PASSWORD` | — | Optional secret; ไม่ถูกบันทึกใน log |
| `MAIL_FROM` | — | Sender address สำหรับ SMTP |
| `MAIL_TLS_MODE` | `starttls` | `starttls`, `implicit` หรือ loopback-only `none` |

## Registration and email verification

Self-service registration is on by default; set `IDENTITY_REGISTRATION_ENABLED=false` to turn it off.
New accounts get no membership or role, so they see nothing until an administrator grants access.
The sign-up, activation and password-reset screens live in the admin app, and the emailed links
point at `ADMIN_ORIGIN` (`/identity/activate`, `/identity/reset-password`).
Registration and verification-resend requests require an anonymous session and CSRF token,
share the recovery rate limit, and return the same accepted response for known and unknown
email addresses. Activation links verify the email and set the initial password in one
single-use operation. Activation hashes are stored in `one_time_tokens`; encrypted delivery
payloads are stored with the existing token-delivery records before the mail adapter sends.

| Variable | Default | Description |
| --- | --- | --- |
| `IDENTITY_REGISTRATION_ENABLED` | `true` | Enables self-service registration and verification resend |

## API keys (optional module)

Off by default. Set `MODULES_ENABLED=api_keys` and run migrations to turn it on. Users who hold
`api_keys.keys.manage.own` create keys in the admin app (`/api-keys`). The full token is shown once;
only an HMAC of the secret is stored (`SESSION_TOKEN_PEPPER`, domain `api_keys.secret.v1`).

```
curl -H "Authorization: Bearer ak_<prefix>_<secret>" https://api.example.com/api/v1/settings
```

- A key works only on routes guarded by a permission. Session-only routes such as `/auth/session` treat it as anonymous.
- What a key may do is its scopes intersected with the owner's permissions at request time.
  Revoking a role from the owner, disabling the owner or moving them to another account takes effect at once.
- Keys can never carry `identity`, `authorization`, `accounts` or `api_keys` permissions, and cannot manage keys.
- Bearer requests without a session cookie skip CSRF. A request with both a cookie and a bearer is refused (400).
- Creating and revoking keys writes `apikeys.key.created` / `apikeys.key.revoked` audit events.

**Existing installs:** bootstrap grants the two `api_keys.*` permissions only to new installs. A grantor
must already hold a permission to grant it, so on an install bootstrapped before this module existed
nobody can grant them through the API yet. Fresh installs are unaffected.

## Feature flags (optional module)

Off by default. Set `MODULES_ENABLED=feature_flags` and run migrations to turn it on.

| Route | Permission | Use |
|---|---|---|
| `/api/v1/feature-flags` | `feature_flags.flags.read.system`, `.manage.system` | manage flags |
| `GET /api/v1/me/feature-flags` | `feature_flags.flags.evaluate.own` | every flag, already decided for the signed-in user |
| `GET /api/v1/public/flags` | none | flags marked public, cacheable for 60 seconds |

- A flag has an on/off switch and a rollout percentage. The same user always gets the same answer,
  and raising the percentage only adds users.
- Public flags are the same response for everyone, so the client decides a partial rollout itself:
  first four bytes of SHA-256(`<key>:<subject>`), big-endian, modulo 100, on when below the percentage.
  Test vectors: `internal/modules/feature_flags/domain/flag_test.go`.
- Anyone can read the key, state and percentage of a public flag. Keep unreleased names non-public.
- Updates must send `expected_version`; a stale one gets 409. Every change writes a `featureflags.flag.*` audit event.
- The same existing-install limit as API keys applies: bootstrap grants the permissions only to new installs.

## Webhooks (optional module)

Off by default. Set `MODULES_ENABLED=webhooks` and `WEBHOOK_ENCRYPTION_KEYS_B64` (`1:` followed by the output of
`openssl rand -base64 32`), then run migrations. Outside development and test the bundled example key is refused.

| Route | Permission |
|---|---|
| `GET /api/v1/webhooks`, `GET /api/v1/webhooks/{id}/deliveries` | `webhooks.endpoints.read.system` |
| create, `PUT`, `DELETE`, `POST .../secret`, `POST .../test` | `webhooks.endpoints.manage.system` |

- Events: `content.published`, `content.unpublished`, `content.deleted`, `media.finalized`, `account.created`, for every
  account. The body holds ids only: `{"id","type","timestamp","account_id","subject_id","data"}`.
- Requests follow [Standard Webhooks](https://www.standardwebhooks.com): headers `webhook-id`, `webhook-timestamp` and
  `webhook-signature` (`v1,` + base64 HMAC-SHA256 of `id.timestamp.body`). Receivers should refuse old timestamps.
- Delivery is at least once and unordered. Receivers ignore a `webhook-id` they have already handled.
- Any 2xx within 10 seconds is a success. Otherwise it is retried after 1, 2, 4 … 256 minutes, 10 attempts in all.
  Five deliveries in a row given up turn the webhook off (audit `webhooks.endpoint.disabled`).
- Events that happen while a webhook is off are not sent later. Deliveries already waiting go out when it is turned on again.
- The secret is shown once, on create and on replace, and stored encrypted. Replacing it takes effect at once.
- URLs must be public https addresses (http is accepted in development and test). Internal addresses are refused when
  saving and again at every connection; redirects are not followed.
- The delivery log keeps the last result of each delivery for 30 days, with the first 1,024 characters of the response.
- At most 20 webhooks. Test sends are limited to 10 per minute per client.
- The same existing-install limit as API keys applies: bootstrap grants the permissions only to new installs.

## Search (optional module)

Off by default. Set `MODULES_ENABLED=search`, then run migrations. No key or extra service is needed: the index lives in
the application database. Existing content is indexed in the background after the first start.

| Route | Permission |
|---|---|
| `GET /api/v1/public/search/{locale}?q=` | public, published content of `PUBLIC_ACCOUNT_ID` only |
| `GET /api/v1/search/content?locale=&q=` | `publishing.pages.read.own`, any status, own account only |
| `GET /api/v1/search/index` | `search.index.read.system` |
| `POST /api/v1/search/index/rebuild` | `search.index.manage.system` |

- Content matches when it contains every term, anywhere inside a word. Thai needs no spaces between words, and all
  databases give the same results. The price is that short terms also match inside longer words.
- Matches in the title come first, then the newest. `limit` is at most 50, `offset` at most 500.
- A search needs one term of two characters or more, at most 100 characters and 8 terms.
- Indexed text: title, excerpt, the question and answer fields, and the text of blocks, up to 20,000 characters per
  translation. URLs, asset ids and unknown block fields are not searchable.
- Published status is read from the content at every search, so content that is taken down disappears at once even when
  the index is behind. Responses may be cached for 60 seconds.
- New text becomes searchable within seconds of publishing, and within about 20 seconds for drafts.
- Public searches are limited to 60 per minute per client and 3 seconds each. Behind the Site or a proxy, set
  `TRUSTED_PROXY_CIDRS`, or all visitors share one limit.
- Another engine can replace the index by implementing `ports.SearchIndex`.
- The same existing-install limit as API keys applies to the two `search.index` permissions.

## Analytics (optional module)

Off by default. Set `MODULES_ENABLED=analytics`, then run migrations. The site then asks visitors for consent and reports
the pages of those who agree.

| Route | Permission |
|---|---|
| `GET /api/v1/public/analytics` | public, answers only while the module is on |
| `POST /api/v1/public/analytics/views` | public, needs `"consent": "granted"` |
| `GET /api/v1/analytics/report?days=` | `analytics.reports.read.system`, 1 to 366 days |

- One row holds the total of one page in one language on one day (UTC). No address, browser name, cookie, visitor or
  session is stored, and the query of an address is dropped because it may hold personal data. Visitors are therefore not
  counted, only views.
- Browsers that name themselves as crawlers or tools are ignored. Others are counted, and anyone can send views, so the
  numbers are an indication.
- Limits: 60 views per minute per client (set `TRUSTED_PROXY_CIDRS` behind a proxy) and 2,000 different pages a day; more
  are counted together as `*`.
- Totals older than `ANALYTICS_RETENTION_DAYS` (400) are deleted every hour.
- The same existing-install limit as API keys applies to the permission.

## Signing in through a provider (optional module)

Off by default. Set `MODULES_ENABLED=oidc`, run migrations, and describe the OpenID Connect providers:

```dotenv
OIDC_PROVIDERS=google
OIDC_ISSUERS=google=https://accounts.google.com
OIDC_CLIENT_IDS=google=<client id>
OIDC_CLIENT_SECRETS=google=<client secret>
OIDC_DISPLAY_NAMES=google=Google
```

Several providers go in the same variables, separated by commas. Register `<ADMIN_ORIGIN>/login/oidc/<provider>` as the
redirect address at the provider. An empty `OIDC_PROVIDERS` shows no button.

| Route | Access |
| --- | --- |
| `GET /api/v1/auth/oidc/providers` | public |
| `POST /api/v1/auth/oidc/{provider}/start`, `.../callback` | anonymous session and CSRF token |
| `GET /api/v1/users/{user_id}/oidc-identities` | `oidc.identities.read.system` |
| `POST`, `DELETE /api/v1/users/{user_id}/oidc-identities` | `oidc.identities.manage.system` |

- No account is ever created here. A first sign-in is linked to the active account with the same address, only when the
  provider says it verified that address. `OIDC_LINK_BY_EMAIL=false` turns this off; an administrator then links people
  by their permanent id (`sub`). List only providers you trust to verify addresses.
- An account with MFA still has to pass it. Disabling a user stops provider sign-ins too.
- Authorization code with PKCE. State and nonce are bound to the browser session, last 10 minutes and work once. Only
  hashes are stored. Tokens of the provider are checked and thrown away.
- Whoever may manage links can let anybody sign in as any user. Grant that permission as carefully as user management.
  Links are recorded in the audit log. Removing one does not end open sessions.
- Providers must be reachable on a public address over HTTPS: like all outgoing calls, these refuse internal addresses.

## Access tokens (optional module)

Off by default. For clients that cannot keep a cookie, such as a mobile app or a script. The Admin keeps using its session.
Set `MODULES_ENABLED=jwt` and `JWT_SIGNING_KEYS_B64` (`openssl rand -base64 32`, written as `1:<key>`).

`POST /api/v1/auth/tokens` trades a session, or an API key with the scope `jwt.tokens.issue.own`, for a token that lasts 15
minutes. Send it as `Authorization: Bearer <token>`. An optional `{"scopes": [...]}` narrows it.

- A token lists its permissions and works only on routes that check one of them. It cannot create API keys or another
  token, and there are no refresh tokens.
- Every request checks the user again: a new password or a disabled user ends all tokens at once. A revoked API key does
  not: tokens it already got run out within 15 minutes.
- Tokens are signed with Ed25519. `GET /api/v1/auth/jwks` publishes the public keys. A service that checks tokens on its
  own must check the issuer and audience (both `API_ORIGIN`) and the type `at+jwt`, and does not notice a disabled user.
- To change the key, add a version, make it active with `JWT_SIGNING_ACTIVE_VERSION`, and remove the old one after 15 minutes.

## Import and export (optional module)

Off by default. Set `MODULES_ENABLED=import_export`, then run migrations. It moves content and settings between
installations as one JSON file.

| Route | Permission |
|---|---|
| `GET`, `POST /api/v1/import-export/exports`, `GET …/exports/{id}/bundle` | `import_export.bundles.export.system` |
| `GET`, `POST /api/v1/import-export/imports`, `GET …/imports/{id}`, `POST …/imports/{id}/confirm` | `import_export.bundles.import.system` |

- A file holds categories and tags, content in every enabled language, menus, redirects, SEO defaults, global settings
  and a list of media files. It never holds accounts, sessions, API keys, webhooks, secrets, history or the media files
  themselves: upload images again, and choose them again in the blocks that a report marks `images_missing`.
- The caller also needs the read or write permission of every section in the file.
- An import first reports what it would do and changes nothing. After confirmation it runs in the background, one
  transaction per entry, so a bad entry does not stop the others. It never deletes anything.
- Entries that exist are kept unless the person chose to overwrite. Content always arrives as a draft; overwriting
  published content takes it off the site until it is published again. Menus, redirects and settings apply at once.
- The checksum finds damage. It does not prove who made a file, so import only files you trust.
- At most 8 MiB and 5000 entries per file, 20 transfers per account. Files and reports are deleted after 24 hours.
- The same existing-install limit as API keys applies to the two permissions.

## Private media storage

`MEDIA_STORAGE_DRIVER=local` ใช้ `MEDIA_STORAGE_ROOT` ตามค่าเริ่มต้น หากตั้งเป็น `s3`
ระบบใช้ AWS S3 API ที่รองรับ MinIO ด้วย และตรวจ bucket ผ่าน readiness probe ค่า S3
ไม่กำหนด public ACL ให้ object และรับ access key/secret จาก environment เท่านั้น
สำหรับ MinIO ให้ตั้ง `MEDIA_S3_ENDPOINT` เป็น HTTP loopback หรือ HTTPS endpoint พร้อม
`MEDIA_S3_PATH_STYLE=true`; AWS S3 ใช้ endpoint ว่างและ `MEDIA_S3_PATH_STYLE=false`
ได้

| Variable | Default | Description |
| --- | --- | --- |
| `MEDIA_STORAGE_DRIVER` | `local` | `local` หรือ `s3` |
| `MEDIA_STORAGE_ROOT` | — | Local object directory; เว้นว่างเพื่อปิด media บน local driver |
| `MEDIA_S3_ENDPOINT` | — | Optional S3-compatible endpoint; HTTPS หรือ HTTP loopback |
| `MEDIA_S3_REGION` | — | Required S3 region |
| `MEDIA_S3_BUCKET` | — | Required private bucket |
| `MEDIA_S3_ACCESS_KEY` | — | Required access key from environment |
| `MEDIA_S3_SECRET_KEY` | — | Required secret from environment |
| `MEDIA_S3_PATH_STYLE` | `true` | Enables bucket-in-path addressing for MinIO |

### Testing against a real S3 server

`S3_TEST_ENDPOINT`, `S3_TEST_ACCESS_KEY` and `S3_TEST_SECRET_KEY` point one test at a real server with a bucket named
`starter-test`; without them it is skipped. CI starts `rclone serve s3` for it, and the same command works locally:

```bash
mkdir -p tmp/s3/starter-test
RCLONE_AUTH_KEY='"key,secret"' rclone serve s3 --addr 127.0.0.1:39000 tmp/s3
go test ./internal/platform/storage -run RealServer -v
```

## Redis (optional)

Off by default; the API needs no Redis. `REDIS_ENABLED=true` opens one shared connection pool, and
`CACHE_STORE=redis` keeps the public read-model cache there, so an invalidation on one instance reaches
all of them. `RATE_LIMIT_STORE=redis` counts requests across all instances. `SESSION_STORE=redis` keeps
sessions there; the default is the database.

- The API starts even when Redis is down and reconnects on its own. A failed check at startup is
  logged as `redis check failed at startup`, with `redis: unavailable` or `redis: authentication rejected`.
- With `SESSION_STORE=redis` an outage stops sign-in, fails requests that carry a session cookie, and
  turns `/readyz` to 503. Losing the Redis data, or switching stores, only signs everyone out.
- Disabling a user or changing a password still takes effect through `users.authorization_version` in
  the database, whatever the session store.
- Use one Redis server, not a cluster, with an eviction policy that spares keys without an expiry
  (`noeviction` or `volatile-*`). Evicted sessions sign their user out.
- Without Redis sessions, an outage never fails a request or `/readyz`: the cache answers with misses and logs
  `redis cache failed`. Entries that could not be invalidated expire within 90 seconds.
- During an outage each instance limits requests on its own, retries Redis every 5 seconds and logs
  `redis rate limit unavailable` once, then `redis rate limit restored`.
- Client addresses reach Redis only as HMACs. Changing `AUTH_ATTEMPT_FINGERPRINT_KEY` restarts the counters.
- Every key starts with `APP_NAME`. Projects that share a Redis need different names.
- The API invalidates this cache after each change, but no endpoint reads or fills it yet.
- Settings are checked only when Redis is on. Outside `development` and `test` a real password is required.
- The connection is not encrypted, so keep Redis on a private network.

| Variable | Default | Description |
| --- | --- | --- |
| `REDIS_ENABLED` | `false` | Opens the Redis connection |
| `REDIS_ADDRESS` | `127.0.0.1:6379` | `host:port` |
| `REDIS_PASSWORD` | — | Password from environment; required outside development/test |
| `REDIS_DATABASE` | `0` | Logical database number |
| `SESSION_STORE` | `database` | `database` or `redis` (needs `REDIS_ENABLED=true`) |
| `CACHE_STORE` | `memory` | `memory` (one instance) or `redis` (shared, needs `REDIS_ENABLED=true`) |
| `RATE_LIMIT_STORE` | `memory` | `memory` (one instance) or `redis` (shared, needs `REDIS_ENABLED=true`) |

## Metrics (optional)

`METRICS_LISTEN=127.0.0.1:9090` serves Prometheus metrics at `/metrics` on a separate listener. Empty
turns it off, and the public port never serves them. The listener has no login: bind it to loopback or a
private network. It must use a different port from `HTTP_ADDRESS`; a port already in use stops startup.

| Metric | Labels | Meaning |
| --- | --- | --- |
| `http_requests_total` | `method`, `route`, `status` | Finished requests; errors are `status=~"5.."` |
| `http_request_duration_seconds` | `method`, `route` | Latency histogram |
| `auth_failures_total` | `method` | Wrong password, TOTP or recovery code |
| `rate_limit_denied_total` | `policy` | Requests refused by a rate limit |
| `jobs` | `state` | Queued, running and failed jobs, counted on each scrape |
| `cache_events_total` | `event` | Public content cache; no hits until an endpoint reads the cache |
| `go_sql_*` | `db_name` | Database connection pool |
| `go_*`, `process_*` | | Runtime |

`deploy/infra-stack/alerts.yml` holds ready-made alert rules on these metrics.

`route` is the template, such as `/api/v1/users/:user_id`; anything else is `unmatched`. Labels never hold
ids, paths, emails or addresses. `/livez` and `/readyz` are not counted.

## Background work and domain events

Every API process also runs background work, every 5 seconds: it delivers domain events and publishes
scheduled content. No separate worker is needed, and several instances can run at the same time.

A schedule with `unpublish_at` first publishes its content and then waits, in phase `unpublish`, to archive
it. The takedown applies to whatever version is public at that time, and it is retried until it succeeds.
Canceling the schedule in that phase keeps the content online. A newer schedule for the same content
replaces a waiting takedown. Content whose end time passed before it could be published stays offline and
its schedule fails.

Modules announce changes through `internal/platform/events`. An event is stored in `outbox_events` in the
transaction of the change, so it exists exactly when the change was committed.

| Event | Subject | Sent when |
|---|---|---|
| `content.published` | content | Content becomes public, or public content is written again |
| `content.unpublished` | content | Public content is archived or goes back to draft |
| `content.deleted` | content | Content is deleted |
| `media.finalized` | asset | An upload becomes an asset |
| `account.created` | account | Bootstrap creates the account |

Events carry ids only. To react to them, implement `events.Subscriber` and pass it to
`eventOutbox.dispatcher` in `internal/app/runtime_public.go`:

- Delivery is at least once and in no guaranteed order. Use `Event.ID` to ignore repeats, and read the
  current state instead of trusting the event.
- A handler has 30 seconds. After an error, all subscribers of that event are called again: first after
  1 minute, then with growing delays up to about an hour.
- After 10 attempts the event stays in the table as `failed`, and the API logs `background job failed`.
  Delivered events are deleted after 7 days.

## Database profiles

เลือก config เริ่มต้นจาก `.env.postgres.example`, `.env.mariadb-xampp.example` หรือ
`.env.mysql.example` โดยรองรับ profile ต่อไปนี้:

- `DB_DRIVER=postgres`, `DB_FLAVOR=` สำหรับ PostgreSQL
- `DB_DRIVER=mysql`, `DB_FLAVOR=mariadb` สำหรับ MariaDB และ dedicated XAMPP database
- `DB_DRIVER=mysql`, `DB_FLAVOR=mysql` เป็น Oracle MySQL compatibility profile

`DB_HOST` รับ hostname, IPv4 หรือ IPv6 แบบไม่ใส่ `[]` และไม่รวม port ส่วน
`DB_CONNECT_TIMEOUT` ต้องมากกว่าศูนย์ ระบบจะใช้ deadline ที่สั้นกว่าระหว่างค่านี้กับ
deadline ของ request/caller

`DB_MIGRATION_LOCK_TIMEOUT` คือเวลาสูงสุดที่ migration runner รอ advisory lock
ก่อนหยุดแบบ fail closed ค่านี้ต้องมากกว่าศูนย์ และ starter กำหนดค่าเริ่มต้นไว้ที่ `2m`
เพื่อป้องกันหลาย deployment รัน schema migration พร้อมกัน

Advisory lock นี้เป็น session-level coordination สำหรับ database primary/server เดียว
จึงต้องใช้ session pooling และให้ migration runners ชี้ primary เดียวกัน หากใช้
transaction pooling, multi-primary หรือ topology ที่ lock ไม่ครอบทั้งระบบ ต้องเปลี่ยน
เป็น distributed migration coordinator ก่อน deploy

Migration ของแต่ละ module ต้องมี bundle ครบใน `postgres`, `mariadb` และ `mysql`
ชื่อไฟล์ใช้รูปแบบ `000001_descriptive_name.sql` และต้องมี version/basename ตรงกันทุก
dialect แม้ SQL ภายในต่างกันได้ migration composition ต้องเรียก
`ValidateMigrationDialectParity` ก่อนเชื่อมต่อฐานข้อมูล ส่วน
`MigrationCatalogChecksum` ใช้ SHA-256 ของ catalog และ exact file bytes ที่เรียงแบบ
deterministic เพื่อตรวจ artifact drift

### Transaction boundary

Application use case ให้พึ่ง `database.Transactor` และส่ง `context.Context` เดิมลงไปยัง
repository ส่วน repository ให้พึ่ง `database.ConnectionProvider` เพื่อรับ root connection
หรือ transaction connection ที่ผูกกับ context โดยไม่ต้องรู้ว่า caller เปิด transaction อยู่หรือไม่

`TransactionManager` ควบคุม `Begin`, `Commit` และ `Rollback` โดยตรง nested call ของ
manager instance เดียวกันจะ reuse transaction เดิมโดยไม่สร้าง savepoint หาก nested error
หรือ panic ถูก caller จับกลืน outer transaction จะกลายเป็น rollback-only เพื่อป้องกัน partial
commit ส่วน context จาก manager คนละ instance หรือ context ที่หลุดออกมาใช้หลัง transaction
สิ้นสุดแล้วจะถูกปฏิเสธแบบ fail closed callback จึงต้องทำงานให้เสร็จภายใน boundary เท่านั้น

manager จะคืน stable infrastructure errors โดยไม่เปิดเผย raw driver detail แต่ callback error
จะถูก preserve ไว้ ดังนั้น persistence adapter ต้อง map SQL/driver errors เป็น stable
repository หรือ domain errors ก่อนคืนออกจาก callback

TLS เป็นแบบ fail closed:

- PostgreSQL: `disable`, `require`, `verify-ca`, `verify-full`
- MariaDB/MySQL: `disable`, `require`, `verify-full`

`DB_TIME_ZONE` ต้องเป็น IANA timezone ที่ถูกต้อง สำหรับ PostgreSQL ค่านี้กำหนดทั้ง
session timezone และตำแหน่งเวลาที่ใช้ scan `timestamp` ส่วน MariaDB/MySQL บังคับค่า
เป็น `UTC` และตั้ง session `time_zone=+00:00` เพื่อให้ `TIMESTAMP` มีความหมายตรงกัน
ทุก environment การแสดง timezone ของผู้ใช้ให้ทำใน application/presentation layer

ทดสอบกับ disposable databases ผ่าน Docker:

```powershell
.\scripts\test-db.ps1 -Profile postgres
.\scripts\test-db.ps1 -Profile mariadb
```

runner จะสร้าง/ใช้เฉพาะฐานข้อมูลชื่อ `go_lang_starter_test_*`, ตรวจ destructive guard,
รัน integration tests และหยุดเฉพาะ service ที่ runner เป็นผู้เปิด โดยไม่ลบ volume

## Configuration and secrets

- local config ใช้ environment variables
- `.env` และ private key files ถูก ignore
- `.env*.example` ต้องมี dummy values เท่านั้น
- ห้าม log session ID, password, token, raw cookie, database password หรือ PII
- production ต้อง fail fast เมื่อ secret/config สำคัญหายหรือเป็น placeholder

## Planned structure

```text
cmd/                   executable entry points
internal/app/          lifecycle and dependency composition
internal/platform/     config, HTTP, telemetry, database, middleware
internal/modules/      bounded contexts such as identity and localization
internal/generated/    generated OpenAPI code; never edit manually
openapi/               source contracts and immutable bundles
migrations/            engine-specific Goose migrations
tests/                 integration, contract, migration, and security tests
```
