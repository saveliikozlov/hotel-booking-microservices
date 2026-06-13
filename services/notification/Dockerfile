FROM golang:1.26-alpine AS build
WORKDIR /src
RUN apk add --no-cache ca-certificates
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/service ./services/notification/cmd/notification-service

FROM alpine:3.22
RUN apk add --no-cache ca-certificates
COPY --from=build /out/service /service
EXPOSE 5004
ENTRYPOINT ["/service"]
