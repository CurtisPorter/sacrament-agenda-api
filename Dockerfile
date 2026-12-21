# Build stage
FROM golang:1.22-alpine AS build

WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/sacrament-program .

# Runtime stage
FROM alpine:3.21

ARG UID=1000
ARG GID=1000
ENV UID=$UID
ENV GID=$GID

RUN apk add --no-cache ca-certificates su-exec \
    && addgroup -g "$GID" app \
    && adduser -D -u "$UID" -G app app

WORKDIR /app
COPY --from=build /out/sacrament-program ./sacrament-program
COPY sacrament_meeting_agenda_template.md ./sacrament_meeting_agenda_template.md
COPY docker-entrypoint.sh /usr/local/bin/docker-entrypoint.sh
RUN chmod +x /usr/local/bin/docker-entrypoint.sh && mkdir -p data

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD wget -qO- http://localhost:8080/api/healthz || exit 1

ENTRYPOINT ["/usr/local/bin/docker-entrypoint.sh"]
