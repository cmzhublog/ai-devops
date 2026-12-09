FROM golang:1.27.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /out/api ./cmd/api && \
    CGO_ENABLED=0 go build -trimpath -o /out/worker ./cmd/worker && \
    CGO_ENABLED=0 go build -trimpath -o /out/agent-control ./cmd/agent-control && \
    CGO_ENABLED=0 go build -trimpath -o /out/agent ./cmd/agent

FROM alpine:3.23
RUN apk add --no-cache ca-certificates && addgroup -g 10001 app && adduser -D -u 10001 -G app app
COPY --from=build /out/api /out/worker /out/agent-control /out/agent /usr/local/bin/
USER 10001:10001
ENV API_ADDRESS=0.0.0.0:8443
EXPOSE 8443
ENTRYPOINT ["api"]
