FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY docs/*.tmpl ./docs/
RUN go run ./cmd/swagger
RUN CGO_ENABLED=0 go build -o /api ./cmd/api

FROM scratch
WORKDIR /app
COPY --from=build /api /app/api
COPY --from=build /src/docs /app/docs
COPY migrations ./migrations
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
USER 65532:65532
ENV OPEN_BROWSER=false
EXPOSE 8080
ENTRYPOINT ["/app/api"]
