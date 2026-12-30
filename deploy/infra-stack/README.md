# deploy/infra-stack — ติดตั้ง API นี้ด้วย InfraStack

```bash
infra new shop cms-go      # ทั้งชุด: shop-api (ตัวนี้) + shop-admin + shop-site
infra deploy shop          # ครั้งแรกตอบ y ตอนถาม seed → สร้างผู้ดูแลคนแรก
infra env shop-api         # ดู BOOTSTRAP_EMAIL / BOOTSTRAP_PASSWORD → login แล้วเปลี่ยนรหัสทันที
```

หรือเฉพาะ API: `infra new blog-api cms-api-go` (URL ของ admin/site เป็น `CHANGE_ME` — ตั้งด้วย `infra env`)
คู่มือเต็ม: InfraStack `docs/32-starters.md`

## ไฟล์ในโฟลเดอร์นี้

| ไฟล์ | ใช้ทำอะไร |
|---|---|
| `docker-compose.yml` | กลายเป็น `projects/<ชื่อ>/docker-compose.yml` (`__PROJECT__` = ชื่อ project) |
| `.env.example` | กลายเป็น `projects/<ชื่อ>/.env` — InfraStack แทน `__TOKEN__` ด้วยค่าจริง/รหัสสุ่ม |
| `bootstrap.version` | เปลี่ยนเลขเมื่อต้องการให้ deploy ครั้งถัดไปรัน `/app/bootstrap` อีกรอบ |

## สิ่งที่ InfraStack ทำ และทำไม

| | |
|---|---|
| **2 service, user database 2 ตัว** | `api` (รับ traffic) ต่อด้วย `DB_RUNTIME_USER` — อ่าน/เขียนข้อมูลได้ แต่สร้าง/ลบ/แก้ตารางไม่ได้ · `api-migrate` (`profiles: [tools]` ไม่ขึ้นกับ `up`) ใช้ `DB_USERNAME` เจ้าของ database รันตอน deploy เท่านั้น |
| **ไม่ใช้ `env_file`** | ทุกค่าส่งผ่าน `environment:` — `api` ไม่ได้รหัสเจ้าของ database และไม่ได้ `BOOTSTRAP_PASSWORD` |
| **migrate ทุก deploy** | `DEPLOY_MIGRATE_SERVICE=api-migrate` → `/app/migrate` ก่อนสลับ traffic |
| **seed = bootstrap** | สร้างบัญชีผู้ดูแลคนแรก (มีอยู่แล้ว = ตรวจเฉย ๆ) · รันเมื่อ `bootstrap.version` เปลี่ยน ไม่ใช่ทุก build · `cmd/seed` (ข้อมูลตัวอย่าง) **ไม่**ใช้บน server |
| **rolling deploy** | healthcheck `wget /readyz` + `/tmp/drain` → image ต้องมี `sh` + `wget` (runtime เป็น alpine ไม่ใช่ scratch) |
| **read-only rootfs** | เขียนได้เฉพาะ `/tmp` (tmpfs) และ `/app/var` (volume `data`: media + mail แบบ local) |
| **Postgres ไม่มี TLS** | `DB_TLS_MODE=disable` — Postgres อยู่ใน network `backend` ภายในเครื่อง ไม่ออกนอกเครื่อง |
| **IP ผู้ใช้จริง** | `TRUSTED_PROXY_CIDRS` = subnet ของ network `proxy` (Traefik + เว็บ SSR) + IP ของ Cloudflare (token `__CLOUDFLARE_CIDRS__` — infra-stack อ่านจาก Traefik ชุดเดียวกัน · ต้องใช้ infra-stack ที่มี token นี้) → rate limit นับต่อผู้ใช้จริง ไม่ใช่ต่อ edge ของ Cloudflare หรือต่อ container ของเว็บ |
| **เรียกจาก network ภายใน** | alias `__PROJECT__` ใน network `proxy` → เว็บในเครื่องเดียวกันเรียก `http://<project>:8080` ได้โดยไม่ผ่าน Cloudflare (URL สาธารณะยังเปิดเหมือนเดิม) |

## ค่าที่ควรตั้งเองหลังติดตั้ง (`infra env <ชื่อ>`)

- `MAIL_DRIVER=smtp` + `MAIL_SMTP_*` — ค่าเริ่มต้น `local` เก็บอีเมลเป็นไฟล์ ไม่ส่งจริง (ลืมรหัสผ่าน / MFA recovery จะไม่ถึงผู้ใช้)
- `MEDIA_STORAGE_DRIVER=s3` + `MEDIA_S3_*` — ถ้าจะเก็บไฟล์ที่ R2/MinIO แทน volume ในเครื่อง
  (volume `data` **ไม่อยู่ใน backup database** ของ InfraStack — ใช้ s3 ถ้าไฟล์สำคัญ)

- `REDIS_ENABLED=true` + `REDIS_PASSWORD` + `RATE_LIMIT_STORE=redis` — เมื่อรัน api มากกว่า 1 ตัว
  ไม่อย่างนั้นแต่ละตัวนับ rate limit แยกกัน

## ห้ามเปลี่ยนหลังมีผู้ใช้

`*_KEYS_B64` และ `*_PEPPER` — เปลี่ยนแล้ว session หลุดทั้งหมด และข้อมูล MFA ที่เข้ารหัสไว้อ่านไม่ได้
(หมุน key: เพิ่ม `2:<key ใหม่>` ต่อท้ายด้วย `,` แล้วเปลี่ยน `*_ACTIVE_VERSION` ใน `docker-compose.yml`)
