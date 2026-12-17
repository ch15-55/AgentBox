FROM node:24-alpine AS console
WORKDIR /web
COPY web/package*.json ./
RUN npm ci --no-fund --no-audit
COPY web/ ./
RUN npm run build
FROM golang:1.25-alpine AS backend
WORKDIR /src
COPY go.* ./
RUN go mod download
COPY *.go ./
RUN CGO_ENABLED=0 go build -trimpath -o /api .
FROM alpine:3.22
WORKDIR /app
COPY --from=backend /api /app/api
COPY --from=console /web/dist web/dist
COPY docs/openapi.yaml docs/openapi.yaml
ENTRYPOINT ["/app/api"]
