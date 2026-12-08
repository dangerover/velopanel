# Stage 1: Build React UI
FROM node:20-alpine AS ui-builder
WORKDIR /src/web
COPY web/package.json ./
RUN npm install
COPY web/ ./
RUN npm run build

# Stage 2: Build Go single binary
FROM golang:1.23-alpine AS go-builder
WORKDIR /src
COPY go.mod ./
COPY main.go ./
COPY internal/ ./internal/
COPY --from=ui-builder /src/web/dist ./web/dist
RUN go mod tidy && CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /velopanel .

# Stage 3: Minimal Demo/Mock runtime
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=go-builder /velopanel /usr/local/bin/velopanel
ENV VELOPANEL_MODE=mock
ENV VELOPANEL_ADDR=:8080
ENV VELOPANEL_DATA_DIR=/data
ENV VELOPANEL_ADMIN_USER=admin
ENV VELOPANEL_ADMIN_PASS=admin1234
VOLUME ["/data"]
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/velopanel"]
