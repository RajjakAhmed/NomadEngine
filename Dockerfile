FROM golang:1.25-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -mod=mod -trimpath -o /nomad ./cmd/server
FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates && rm -rf /var/lib/apt/lists/* && useradd --system --uid 10001 nomad
COPY --from=build /nomad /usr/local/bin/nomad
USER nomad
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/nomad"]
