# syntax=docker/dockerfile:1
FROM golang:1.24-bookworm AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -buildvcs=false -trimpath -ldflags="-s -w" -o /out/cs2-demo-reviewer ./cmd/server \
    && mkdir -p /out/data \
    && chown 65532:65532 /out/data

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /out/cs2-demo-reviewer /app/cs2-demo-reviewer
COPY --from=build --chown=65532:65532 /out/data /app/data
ENV ADDR=0.0.0.0:8080
ENV DATA_DIR=/app/data
EXPOSE 8080
VOLUME ["/app/data"]
ENTRYPOINT ["/app/cs2-demo-reviewer"]
