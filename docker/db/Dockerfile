FROM postgres:16-alpine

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
