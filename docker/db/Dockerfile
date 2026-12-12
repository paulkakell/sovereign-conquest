FROM postgres:16-alpine

# Keep the official initialization helpers and data layout. The wrapper drops
# privileges with gosu before it opens the database.
COPY --chmod=0644 entrypoint.sh check.sh reconcile.sh /opt/sc-db/

HEALTHCHECK --interval=5s --timeout=3s --start-period=60s --retries=20 \
    CMD ["bash", "/opt/sc-db/check.sh"]
ENTRYPOINT ["bash", "/opt/sc-db/entrypoint.sh"]
CMD ["postgres"]
