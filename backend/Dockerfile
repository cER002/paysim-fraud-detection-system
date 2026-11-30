FROM golang:1.27-trixie AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=1 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/api

FROM debian:trixie-slim

RUN groupadd -r backend && useradd --no-log-init -r -g backend backend
WORKDIR /app
COPY runtime/linux-x64/libonnxruntime.so /usr/local/lib/libonnxruntime.so
COPY --from=builder /out/server /app/server
ENV ONNXRUNTIME_LIB=/usr/local/lib/libonnxruntime.so
USER backend
EXPOSE 8080
CMD [ "/app/server" ]
