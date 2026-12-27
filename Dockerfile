# Frontend build stage
FROM public.ecr.aws/docker/library/node:24-alpine AS frontend

WORKDIR /src/web
COPY web/package*.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# Build stage
FROM public.ecr.aws/docker/library/golang:1.27-alpine AS build

WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
COPY --from=frontend /src/web/dist ./web/dist
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/sacrament-program .

# Runtime stage
FROM public.ecr.aws/docker/library/alpine:3.25

ARG UID=1000
ARG GID=1000
ENV UID=$UID
ENV GID=$GID

RUN apk upgrade --no-cache \
    && apk add --no-cache ca-certificates su-exec libreoffice-writer font-liberation \
    && addgroup -g "$GID" app \
    && adduser -D -u "$UID" -G app app

WORKDIR /app
COPY --from=build /out/sacrament-program ./sacrament-program
COPY Sacrament_Meeting_Agenda_hybrid.docx ./Sacrament_Meeting_Agenda_hybrid.docx
COPY docker-entrypoint.sh /usr/local/bin/docker-entrypoint.sh
RUN chmod +x /usr/local/bin/docker-entrypoint.sh && mkdir -p data

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD wget -qO- http://localhost:8080/api/healthz || exit 1

ENTRYPOINT ["/usr/local/bin/docker-entrypoint.sh"]
