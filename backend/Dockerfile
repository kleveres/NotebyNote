FROM golang:1.26-alpine AS build
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -o /bin/notebynote ./cmd
RUN go build -o /bin/notebynote-mcp ./cmd/mcp
RUN go build -o /bin/notebynote-seed ./cmd/seed

# ---------- runtime: backend ----------
FROM alpine:3.20 AS backend
WORKDIR /app
COPY --from=build /bin/notebynote /bin/notebynote
COPY --from=build /bin/notebynote-seed /bin/notebynote-seed
EXPOSE 8080
ENTRYPOINT ["/bin/notebynote"]

# ---------- runtime: mcp ----------
FROM alpine:3.20 AS mcp
WORKDIR /app
COPY --from=build /bin/notebynote-mcp /bin/notebynote-mcp
EXPOSE 8082
ENTRYPOINT ["/bin/notebynote-mcp"]
