# 生产玩法服务镜像。构建上下文为 server 目录。
FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/prod ./cmd/prod
COPY internal ./internal
COPY migrations ./migrations
RUN GOMAXPROCS=2 GOMEMLIMIT=1100MiB CGO_ENABLED=0 GOOS=linux go build -p 2 -buildvcs=false -trimpath -ldflags="-s -w" -o /out/livegame ./cmd/prod

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/livegame /livegame
USER nonroot:nonroot
EXPOSE 8000
ENTRYPOINT ["/livegame"]
