# Build stage: static binary without cgo
FROM golang:1.27.5-trixie@sha256:9e90ede802d84ae4c908cea5ebd9751386bd5c925d94e51c45b38844341e4e50 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY web ./web
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/goaltracker ./cmd/goaltracker \
 && mkdir -p /out/data

# Runtime stage: distroless, no shell, fixed non-root user
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
COPY --from=build /out/goaltracker /goaltracker
COPY --from=build --chown=65532:65532 /out/data /data
USER 65532:65532
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 CMD ["/goaltracker", "health"]
ENTRYPOINT ["/goaltracker"]
ARG VERSION=dev
LABEL org.opencontainers.image.source="https://github.com/timjen/goaltracker" \
      org.opencontainers.image.version="$VERSION" \
      org.opencontainers.image.title="goaltracker"
ENV GOALTRACKER_VERSION=$VERSION
