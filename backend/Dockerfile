# One image with all three binaries; docker-compose.yml picks which one runs.
FROM golang:1.26-alpine AS build
WORKDIR /src
# modules first, so editing code doesn't re-download them
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ ./cmd/...

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /out/ /app/
EXPOSE 1324
CMD ["/app/api"]
