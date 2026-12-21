# syntax=docker/dockerfile:1
# Imagem do backup (ADR 0016): cliente do PostgreSQL 17 + rclone + o script finai-backup.
# Publicada pelo Release como ghcr.io/lucasvieira-tx/finai-backup, com a mesma tag do app.
FROM postgres:17-alpine
RUN apk add --no-cache rclone tzdata
COPY finai-backup /usr/local/bin/finai-backup
RUN chmod 0755 /usr/local/bin/finai-backup && mkdir -p /backups
VOLUME /backups
# O container não roda um servidor: a rotina chama o banco do serviço "db".
ENTRYPOINT ["/usr/local/bin/finai-backup"]
CMD ["run"]
