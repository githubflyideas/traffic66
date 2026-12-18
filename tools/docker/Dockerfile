# traffic66 in a container, made from an official release archive that is
# checked against the release's SHA256SUMS before it is used. Build it for
# the release you want (amd64 or arm64, whichever the builder runs on):
#
#   docker build --build-arg VERSION=2.29.0 -t traffic66:2.29.0 tools/docker
#
# and run it with the data in a volume (see "Docker" in the manual):
#
#   docker run -d --name traffic66 --restart unless-stopped --network host \
#     -v traffic66-data:/data traffic66:2.29.0

FROM alpine:3 AS fetch
ARG VERSION
# where the releases are downloaded from: a mirror of the release
# downloads serves the same files under v<version>/
ARG RELEASES=https://github.com/githubflyideas/traffic66/releases/download
ARG TARGETARCH
WORKDIR /fetch
RUN set -eu; \
    test -n "${VERSION:-}" || { echo "give the release: --build-arg VERSION=x.y.z" >&2; exit 1; }; \
    base="${RELEASES%/}/v${VERSION#v}"; \
    wget -q "$base/traffic66-linux-${TARGETARCH}.tar.gz" "$base/SHA256SUMS"
RUN set -eu; \
    archive="traffic66-linux-${TARGETARCH}.tar.gz"; \
    grep "  $archive\$" SHA256SUMS > want; \
    test -s want; \
    sha256sum -c want; \
    tar xzf "$archive"; \
    install -m 0755 "traffic66-linux-${TARGETARCH}/traffic66" /traffic66; \
    mkdir -m 0700 /data

# The program is one static file: no libraries, no shell. It runs as an
# unprivileged user that owns /data.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=fetch /traffic66 /usr/local/bin/traffic66
COPY --from=fetch --chown=nonroot:nonroot /data /data
VOLUME /data
# web UI (HTTPS on a fresh installation), then NetFlow, sFlow and IPFIX
EXPOSE 8066/tcp 2055/udp 6343/udp 4739/udp
ENTRYPOINT ["/usr/local/bin/traffic66", "serve", "-data", "/data"]
