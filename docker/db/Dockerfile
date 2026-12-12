# Rebuild gosu 1.20 with the same patched Go toolchain as the API.
# The pseudo-version pins upstream commit 29b939aa5bd4dc588af765b8248f6e39150d2565.
FROM golang:1.27.5-alpine3.24 AS build
ENV GOTOOLCHAIN=local CGO_ENABLED=0
RUN set -eu; \
    module=github.com/tianon/gosu@v0.0.0-20261025094355-29b939aa5bd4; \
    GOBIN=/out go install -trimpath "$module"; \
    cp "$(go env GOMODCACHE)/$module/LICENSE" /out/LICENSE; \
    /out/gosu --version

FROM postgres:16-alpine
COPY --from=build /out/gosu /usr/local/bin/gosu
COPY --from=build /out/LICENSE /usr/local/share/licenses/gosu/LICENSE

# Keep the official initialization helpers and data layout. The wrapper drops
# privileges with gosu before it opens the database.
COPY entrypoint.sh check.sh reconcile.sh /opt/sc-db/
# The wrapper reopens itself as postgres. Keep directory traversal separate
# from read-only script permissions and test both as the runtime user.
RUN chmod 0755 /opt/sc-db && chmod 0644 /opt/sc-db/*.sh && \
    for script in /opt/sc-db/*.sh; do gosu postgres bash -n "$script" || exit 1; done

HEALTHCHECK --interval=5s --timeout=3s --start-period=60s --retries=20 \
    CMD ["bash", "/opt/sc-db/check.sh"]
ENTRYPOINT ["bash", "/opt/sc-db/entrypoint.sh"]
CMD ["postgres"]
