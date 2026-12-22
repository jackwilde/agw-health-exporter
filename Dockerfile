FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

ARG TARGETOS
ARG TARGETARCH

RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" \
    -o /agw-health-exporter ./cmd/agw-health-exporter

FROM gcr.io/distroless/static:nonroot

ARG VERSION
ARG REVISION
ARG BUILD_DATE

LABEL org.opencontainers.image.title="Azure Application Gateway Health Exporter" \
      org.opencontainers.image.description="Prometheus exporter for Azure Application Gateway backend health metrics" \
      org.opencontainers.image.source="https://github.com/jackwilde/agw-health-exporter" \
      org.opencontainers.image.documentation="https://github.com/jackwilde/agw-health-exporter#readme" \
      org.opencontainers.image.licenses="MIT" \
      org.opencontainers.image.authors="Jack Wilde <dev@jackwilde.io>" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${REVISION}" \
      org.opencontainers.image.created="${BUILD_DATE}"

ENV EXPORTER_RUNTIME=container

WORKDIR /

COPY --from=builder /agw-health-exporter /agw-health-exporter

USER nonroot:nonroot

EXPOSE 9090

ENTRYPOINT ["/agw-health-exporter"]