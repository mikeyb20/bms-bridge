# One Dockerfile, two images. Pick one with --target:
#   docker build --target bridge    -t bms-bridge/bridge .
#   docker build --target cmms-mock -t bms-bridge/cmms-mock .
# Static Go binaries (no cgo, NF-06) on distroless: no shell, no package
# manager, runs as nonroot. Healthchecks use the binary's own subcommand.
FROM golang:1.24-alpine AS build
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ENV CGO_ENABLED=0
RUN go build -trimpath \
      -ldflags "-s -w -X github.com/mikeyb20/bms-bridge/internal/buildinfo.Version=${VERSION}" \
      -o /out/ ./cmd/...
# Empty /data owned by the distroless nonroot user, so a fresh named volume
# inherits a directory cmms-mock can write its SQLite file into.
RUN mkdir -p /out/data && chown 65532:65532 /out/data

FROM gcr.io/distroless/static-debian12:nonroot AS bridge
COPY --from=build /out/bridge /bridge
EXPOSE 8080
HEALTHCHECK --interval=5s --timeout=3s --retries=6 CMD ["/bridge", "healthcheck"]
ENTRYPOINT ["/bridge"]
CMD ["run"]

FROM gcr.io/distroless/static-debian12:nonroot AS cmms-mock
COPY --from=build /out/cmms-mock /cmms-mock
COPY --from=build --chown=65532:65532 /out/data /data
EXPOSE 8080
VOLUME ["/data"]
HEALTHCHECK --interval=5s --timeout=3s --retries=6 CMD ["/cmms-mock", "healthcheck"]
ENTRYPOINT ["/cmms-mock"]
CMD ["run"]
