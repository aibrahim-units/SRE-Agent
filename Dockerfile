# Stage 1: Build React + Tailwind + shadcn/ui frontend
FROM node:20-alpine AS web-builder
WORKDIR /web

COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

# Stage 2: Build static Go binary
FROM golang:1.27-alpine AS go-builder
WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -buildvcs=false -trimpath -ldflags="-s -w" -o /sre-agent ./cmd/sre-agent

# Stage 3: Minimal distroless runtime (no shell, non-root user)
FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /
COPY --from=go-builder /sre-agent /sre-agent
COPY --from=web-builder /web/dist /web/dist
USER 65532:65532

ENV PORT=8090
ENV EXECUTE_MODE=dry-run
EXPOSE 8090

ENTRYPOINT ["/sre-agent"]
