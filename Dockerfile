FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /stocky .
FROM alpine:3.23
COPY --from=build /stocky /usr/local/bin/stocky
USER 65534:65534
EXPOSE 8080
ENTRYPOINT ["stocky"]
