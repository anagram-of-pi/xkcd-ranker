#!/usr/bin/env bash
set -euo pipefail

if [[ ${EUID} -ne 0 ]]; then
  echo "Run this script as root." >&2
  exit 1
fi

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SOURCE_DIR="${1:-$(dirname "${SCRIPT_DIR}")}"
APP_USER="xkcd"
APP_DIR="/opt/xkcd-ranker"
DATA_DIR="/var/lib/xkcd-ranker"
CONFIG_DIR="/etc/xkcd-ranker"
LOG_DIR="/var/log/xkcd-ranker"
CONFIG_FILE="${CONFIG_DIR}/config.json"

if [[ -x "${SOURCE_DIR}/xkcd-ranker" ]]; then
  BINARY="${SOURCE_DIR}/xkcd-ranker"
elif [[ -x "${SOURCE_DIR}/dist/xkcd-ranker" ]]; then
  BINARY="${SOURCE_DIR}/dist/xkcd-ranker"
else
  echo "Missing binary: ${SOURCE_DIR}/xkcd-ranker or ${SOURCE_DIR}/dist/xkcd-ranker" >&2
  exit 1
fi
if [[ ! -d "${SOURCE_DIR}/web" ]]; then
  echo "Missing web directory: ${SOURCE_DIR}/web" >&2
  exit 1
fi

if ! id -u "${APP_USER}" >/dev/null 2>&1; then
  useradd --system --home "${DATA_DIR}" --shell /usr/sbin/nologin "${APP_USER}"
fi

install -d -o root -g root -m 0755 "${APP_DIR}"
install -d -o "${APP_USER}" -g "${APP_USER}" -m 0750 "${DATA_DIR}"
install -d -o "${APP_USER}" -g "${APP_USER}" -m 0750 "${LOG_DIR}"
install -d -o root -g "${APP_USER}" -m 0750 "${CONFIG_DIR}"
chown -R "${APP_USER}:${APP_USER}" "${DATA_DIR}" "${LOG_DIR}"

install -m 0755 -o root -g root "${BINARY}" "${APP_DIR}/xkcd-ranker"
rm -rf "${APP_DIR}/web"
cp -a "${SOURCE_DIR}/web" "${APP_DIR}/web"
chown -R root:root "${APP_DIR}/web"
chmod -R a+rX "${APP_DIR}/web"

if [[ ! -f "${CONFIG_FILE}" ]]; then
  install -m 0640 -o root -g "${APP_USER}" \
    "${SOURCE_DIR}/deploy/config.production.json" "${CONFIG_FILE}"
  secret="$(openssl rand -hex 32)"
  sed -i "s/REPLACE_WITH_RANDOM_SECRET/${secret}/" "${CONFIG_FILE}"
  echo "Created ${CONFIG_FILE} with a generated IP hash secret."
else
  chown root:"${APP_USER}" "${CONFIG_FILE}"
  chmod 0640 "${CONFIG_FILE}"
  echo "Keeping existing ${CONFIG_FILE}."
fi

install -m 0644 "${SOURCE_DIR}/deploy/xkcd-ranker.service" /etc/systemd/system/xkcd-ranker.service
install -m 0644 "${SOURCE_DIR}/deploy/xkcd-fetch.service" /etc/systemd/system/xkcd-fetch.service
install -m 0644 "${SOURCE_DIR}/deploy/xkcd-fetch.timer" /etc/systemd/system/xkcd-fetch.timer
install -m 0644 "${SOURCE_DIR}/deploy/xkcd-backup.service" /etc/systemd/system/xkcd-backup.service
install -m 0644 "${SOURCE_DIR}/deploy/xkcd-backup.timer" /etc/systemd/system/xkcd-backup.timer
install -m 0644 "${SOURCE_DIR}/deploy/logrotate-xkcd-ranker" /etc/logrotate.d/xkcd-ranker

systemctl daemon-reload
runuser -u "${APP_USER}" -- "${APP_DIR}/xkcd-ranker" migrate -config "${CONFIG_FILE}"

systemctl enable xkcd-ranker.service
systemctl restart xkcd-ranker.service
systemctl enable --now xkcd-fetch.timer
systemctl enable --now xkcd-backup.timer

echo
echo "Installed."
echo "Web service: $(systemctl is-active xkcd-ranker.service || true)"
echo "Fetch timer: $(systemctl is-active xkcd-fetch.timer || true)"
echo "Backup timer: $(systemctl is-active xkcd-backup.timer || true)"
echo
echo "Next steps:"
echo "  1. Add deploy/Caddyfile.example to your Caddyfile. It uses port 8082."
echo "  2. Run: caddy validate --config /etc/caddy/Caddyfile"
echo "  3. Run: systemctl reload caddy"
echo "  4. Run the first archive fetch: systemctl start xkcd-fetch.service"
echo "  5. Watch it: journalctl -u xkcd-fetch -f"
echo
echo "Logs: journalctl -u xkcd-ranker -f"
echo "Critical log: ${LOG_DIR}/critical.log"
