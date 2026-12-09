# Builds every testbed binary into one small image. Containers pick their role
# through the command line; deploy/netem.sh adds the emulated network delay.
FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY internal ./internal
COPY router ./router
COPY workload ./workload
COPY cmd ./cmd
RUN CGO_ENABLED=0 go build -trimpath -o /out/ ./cmd/...

FROM alpine:3.20
RUN apk add --no-cache iproute2
COPY --from=build /out/ /usr/local/bin/
COPY deploy/netem.sh /usr/local/bin/netem.sh
RUN chmod +x /usr/local/bin/netem.sh
WORKDIR /work
ENTRYPOINT ["/usr/local/bin/netem.sh"]
