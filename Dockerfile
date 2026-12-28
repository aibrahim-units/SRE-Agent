# Stage 1: Build static Go binary
FROM golang:1.27-alpine AS builder
WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -buildvcs=false -trimpath -ldflags="-s -w" -o /sre-agent ./cmd/sre-agent

# Stage 2: Minimal distroless runtime (no shell, non-root user)
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=builder /sre-agent /sre-agent
USER 65532:65532

ENV PORT=8090
ENV EXECUTE_MODE=dry-run
EXPOSE 8090

ENTRYPOINT ["/sre-agent"]
