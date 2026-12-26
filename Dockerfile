FROM golang:1.24-alpine AS builder
WORKDIR /src
COPY go.mod ./
COPY . .
RUN CGO_ENABLED=0 go build -ldflags "-s -w" -o /out/atompatch ./cmd/atompatch

FROM scratch
COPY --from=builder /out/atompatch /atompatch
ENTRYPOINT ["/atompatch"]
