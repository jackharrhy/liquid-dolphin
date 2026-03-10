FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY lqr/ lqr/
COPY cmd/lqdol-web/ cmd/lqdol-web/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /lqdol-web ./cmd/lqdol-web

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /lqdol-web /lqdol-web
EXPOSE 8080
ENTRYPOINT ["/lqdol-web"]
