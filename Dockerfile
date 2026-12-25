FROM node:24-alpine AS frontend-builder
WORKDIR /app
ARG VITE_GIT_COMMIT
ARG VITE_GIT_COMMIT_SHORT
ARG VITE_GIT_TAG
ARG VITE_GIT_IS_RELEASE

COPY package*.json ./
RUN npm ci
COPY . .
ENV VITE_GIT_COMMIT=$VITE_GIT_COMMIT
ENV VITE_GIT_COMMIT_SHORT=$VITE_GIT_COMMIT_SHORT
ENV VITE_GIT_TAG=$VITE_GIT_TAG
ENV VITE_GIT_IS_RELEASE=$VITE_GIT_IS_RELEASE
RUN npm run build

FROM golang:1.27-alpine AS backend-builder
WORKDIR /app
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ .
RUN CGO_ENABLED=0 GOOS=linux go build -o server .

FROM alpine:3.25
RUN apk upgrade --no-cache && apk add --no-cache ca-certificates tzdata
WORKDIR /app

COPY --from=backend-builder /app/server .
COPY --from=frontend-builder /app/dist ./dist

RUN adduser -D -u 1000 appuser && chown -R appuser:appuser /app
USER appuser

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=10s --start-period=5s --retries=3 \
  CMD wget --no-verbose --tries=1 --spider http://localhost:8080/api/cache/health || exit 1

STOPSIGNAL SIGTERM

CMD ["./server", "-s"]
