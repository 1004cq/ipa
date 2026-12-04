FROM golang:1.22-alpine AS builder
RUN apk add --no-cache git build-base openssl-dev linux-headers
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o ipa-server .

# zsign is built in the image so the runtime does not depend on a host installation.
RUN git clone --depth 1 https://github.com/zhlynn/zsign.git /tmp/zsign \
    && cd /tmp/zsign/build/linux \
    && make \
    && cp zsign /app/zsign

FROM alpine:3.20
RUN apk --no-cache add ca-certificates libstdc++ openssl
WORKDIR /opt/ipa
COPY --from=builder /app/ipa-server /opt/ipa/ipa-server
COPY static /opt/ipa/static
COPY --from=builder /app/zsign /usr/local/bin/zsign
RUN mkdir -p /opt/ipa/certs /opt/ipa/uploads /opt/ipa/signed /opt/ipa/plists /opt/ipa/udids /opt/ipa/logs
EXPOSE 8080
ENTRYPOINT ["/opt/ipa/ipa-server"]
