FROM golang:bookworm AS build
RUN apt-get update && apt-get install -y gcc libsqlcipher-dev
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=1 go build -o server .

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y ca-certificates libsqlcipher0 && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=build /app/server .
CMD ["./server"]
