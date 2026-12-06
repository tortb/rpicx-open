FROM golang:1.26-alpine AS build
WORKDIR /src
RUN apk add --no-cache git
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/api ./cmd/api \
 && CGO_ENABLED=0 go build -o /out/worker ./cmd/worker \
 && CGO_ENABLED=0 go build -o /out/migrate ./cmd/migrate

FROM alpine:3.21
# 固定 UID/GID：卷被 root 拥有时只需一次性 chown 10001:10001 即可迁移
# worker 启动时强制探测 vips/ffprobe/ffmpeg（缺失即退出），镜像内直接带齐，
# 避免默认 compose 的 worker 进入重启循环；如需自定义可覆盖 *_BIN 环境变量。
RUN apk add --no-cache ca-certificates openssl tzdata vips ffmpeg \
 && addgroup -S -g 10001 rpicx \
 && adduser -S -u 10001 -G rpicx rpicx
WORKDIR /app
COPY --from=build --chown=rpicx:rpicx /out/api /out/worker /out/migrate /app/
COPY --chown=rpicx:rpicx docker-entrypoint.sh /app/docker-entrypoint.sh
RUN chmod +x /app/docker-entrypoint.sh \
 && mkdir -p /run/rpicx /data \
 && chown -R rpicx:rpicx /run/rpicx /data /app
VOLUME ["/run/rpicx", "/data"]
USER rpicx
ENTRYPOINT ["/app/docker-entrypoint.sh"]
CMD ["api"]
