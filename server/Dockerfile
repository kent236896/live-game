# 生产玩法服务镜像。构建上下文为 server 目录。
FROM golang:1.24-alpine AS build
ENV GOPROXY=https://goproxy.cn,direct
ENV GOSUMDB=sum.golang.google.cn
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY internal ./internal
COPY migrations ./migrations
ENV GOMAXPROCS=2 GOMEMLIMIT=1100MiB CGO_ENABLED=0 GOOS=linux

FROM build AS admin-build
COPY cmd/admin ./cmd/admin
RUN go build -p 2 -buildvcs=false -trimpath -ldflags="-s -w" -o /out/admin ./cmd/admin

FROM gcr.io/distroless/static-debian12:nonroot AS admin
COPY --from=admin-build /out/admin /admin
USER nonroot:nonroot
EXPOSE 8788
ENTRYPOINT ["/admin"]

FROM build AS game-build
COPY cmd/prod ./cmd/prod
RUN go build -p 2 -buildvcs=false -trimpath -ldflags="-s -w" -o /out/livegame ./cmd/prod

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=game-build /out/livegame /livegame
USER nonroot:nonroot
EXPOSE 8000
ENTRYPOINT ["/livegame"]
