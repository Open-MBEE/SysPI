FROM golang:1.25.11-bookworm AS build
WORKDIR /src
COPY . .
RUN if [ -d docker-vendor ]; then mv docker-vendor vendor; fi && mkdir /data && chown 65532:65532 /data && \
    CGO_ENABLED=0 go build -trimpath -o /registry ./cmd/syspi-registry && \
    CGO_ENABLED=0 go build -trimpath -o /probe ./deploy/probe.go
FROM scratch
COPY --from=build /registry /registry
COPY --from=build /probe /probe
COPY --from=build --chown=65532:65532 /data /data
USER 65532:65532
EXPOSE 8443
ENTRYPOINT ["/registry"]
CMD ["-listen",":8443","-storage","/data","-catalog","/config/catalog.json","-tls-cert","/tls/tls.crt","-tls-key","/tls/tls.key"]
