# Non-root minimal runtime for the currently implemented gateway slice.
FROM golang:1.26.12-bookworm@sha256:d82c8c8dab5c865232fec0667bc1d1e7796800739ec1cac0c9ba88dd744adeb0 AS build
WORKDIR /src
ENV CGO_ENABLED=0
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY queries ./queries
COPY migrations ./migrations
RUN go build -buildvcs=false -trimpath -ldflags="-s -w" -o /out/gateway ./cmd/gateway \
 && go build -buildvcs=false -trimpath -ldflags="-s -w" -o /out/healthcheck ./cmd/healthcheck \
 && go build -buildvcs=false -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate \
 && go build -buildvcs=false -trimpath -ldflags="-s -w" -o /out/identity-bootstrap ./cmd/identity-bootstrap

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/gateway /gateway
COPY --from=build /out/healthcheck /healthcheck
COPY --from=build /out/migrate /migrate
COPY --from=build /out/identity-bootstrap /identity-bootstrap
USER 10001:10001
EXPOSE 8080 8081
HEALTHCHECK --interval=10s --timeout=3s --start-period=5s --retries=3 CMD ["/healthcheck"]
ENTRYPOINT ["/gateway"]
