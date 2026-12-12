# syntax=docker/dockerfile:1.7
FROM golang:1.27.5-alpine3.24 AS build
WORKDIR /src
ENV CGO_ENABLED=0 GOPROXY=off GOTOOLCHAIN=local
COPY VERSION go.mod version.go ./
COPY public-site/*.go ./public-site/
COPY public-site/static/ ./public-site/static/
WORKDIR /src/public-site
# The runtime has no document root or mounted game files. Fail the build
# instead of silently losing a linked asset during embedding.
RUN --network=none test -z "$(find static -type l -print)" \
    && go test -count=1 ./... \
    && go build -trimpath -buildvcs=false -ldflags="-s -w" -o /out/sovereign-site .

FROM scratch
COPY --from=build --chmod=0555 /out/sovereign-site /app/sovereign-site
USER 10001:10001
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
    CMD ["/app/sovereign-site", "healthcheck"]
ENTRYPOINT ["/app/sovereign-site"]
