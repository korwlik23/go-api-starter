FROM docker.io/library/golang:1.26.10-bookworm@sha256:23ce71337b726608afb1bc00986e630a05034a87a87ea1fc2cd1ae5cf33387eb AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api \
    && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -trimpath -ldflags="-s -w" -o /out/bootstrap ./cmd/bootstrap \
    && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate \
    && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -trimpath -ldflags="-s -w" -o /out/seed ./cmd/seed \
    && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -trimpath -ldflags="-s -w" -o /out/healthcheck ./cmd/healthcheck

# alpine 3.24.4 (ไม่ใช่ scratch) — InfraStack ใช้ sh + wget ของ busybox ทำ healthcheck / drain ตอน
# rolling deploy และรัน migrate ผ่าน `--entrypoint sh` (deploy/infra-stack/README.md)
FROM docker.io/library/alpine:3.24.4@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf

# apk upgrade: the digest pins the base, so pull Alpine security fixes released after it
RUN apk upgrade --no-cache \
    && apk add --no-cache ca-certificates tzdata \
    && addgroup -S -g 65532 app \
    && adduser -S -D -H -u 65532 -G app app \
    && install -d -o 65532 -g 65532 /app/var
WORKDIR /app
COPY --from=build --chown=65532:65532 /out/api /app/api
COPY --from=build --chown=65532:65532 /out/bootstrap /app/bootstrap
COPY --from=build --chown=65532:65532 /out/migrate /app/migrate
COPY --from=build --chown=65532:65532 /out/seed /app/seed
COPY --from=build --chown=65532:65532 /out/healthcheck /app/healthcheck
# InfraStack จับว่าต้องรัน bootstrap ใหม่จากไฟล์นี้ (DEPLOY_SEED_PATHS) — เพิ่มเลขเมื่อ bootstrap ต้องรันซ้ำ
COPY deploy/infra-stack/bootstrap.version /app/deploy/infra-stack/bootstrap.version

USER 65532:65532
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=3s --start-period=10s --retries=3 \
    CMD ["/app/healthcheck"]
ENTRYPOINT ["/app/api"]
