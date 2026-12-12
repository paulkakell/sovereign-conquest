FROM nginx:1.31.0-alpine

# Apply Alpine fixes between base image releases. Run workers and master as
# nginx, with the PID and cache in locations the runtime user can write.
RUN apk upgrade --no-cache \
    && sed -i -e '/^[[:space:]]*user[[:space:]]/d' -e 's|^[[:space:]]*pid[[:space:]].*|pid /tmp/nginx.pid;|' /etc/nginx/nginx.conf \
    && grep -Fxq 'pid /tmp/nginx.pid;' /etc/nginx/nginx.conf \
    && chown -R nginx:nginx /var/cache/nginx

COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY static/ /usr/share/nginx/html/
USER nginx
HEALTHCHECK --interval=30s --timeout=4s --start-period=5s --retries=3 CMD wget -q -O /dev/null http://127.0.0.1/index.html || exit 1
