FROM golang:1.26-alpine AS build
WORKDIR /src
RUN apk add --no-cache ca-certificates
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/topology-migrator ./services/topology-migrator/cmd/topology-migrator

FROM alpine:3.22
RUN apk add --no-cache ca-certificates
COPY --from=build /out/topology-migrator /topology-migrator
ENTRYPOINT ["/topology-migrator"]
