#!/usr/bin/env bash
set -Eeuo pipefail

APP_NAME="med-notify"
APP_ROOT="/opt/med-notify"
PORT="8765"
GO_VERSION="1.27.4"
SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd -- "$SCRIPT_DIR/../.." && pwd)"
SOURCE_DIR="$REPO_ROOT/server"
CA_CERT_SOURCE="$REPO_ROOT/certs/ca.crt"
CA_KEY_SOURCE="$SCRIPT_DIR/ca.key"
SERVICE_SOURCE="$SCRIPT_DIR/med-notify.service"

log() { printf '[MED-NOTIFY] %s\n' "$*"; }
die() { printf '[ОШИБКА] %s\n' "$*" >&2; exit 1; }

[[ $EUID -eq 0 ]] || die "Запусти установщик от root: sudo bash packaging/server/install.sh"
[[ -f "$SOURCE_DIR/go.mod" ]] || die "Не найдена серверная часть: $SOURCE_DIR"
[[ -f "$CA_CERT_SOURCE" ]] || die "Не найден корневой сертификат: $CA_CERT_SOURCE"
[[ -f "$SERVICE_SOURCE" ]] || die "Не найден файл systemd: $SERVICE_SOURCE"
[[ -f "$CA_KEY_SOURCE" ]] || die "В установочном комплекте отсутствует закрытый ключ CA."

. /etc/os-release
[[ "${ID:-}" == "ubuntu" && ( "${VERSION_ID:-}" == "22.04" || "${VERSION_ID:-}" == "24.04" ) ]] || \
  die "Поддерживаются Ubuntu 22.04 и Ubuntu 24.04. Обнаружено: ${PRETTY_NAME:-неизвестная ОС}"
[[ "$(uname -m)" == "x86_64" ]] || die "Поддерживается архитектура x86_64"

# Install prerequisites automatically on a clean Ubuntu system.
command -v apt-get >/dev/null 2>&1 || die "Не найден apt-get. Автоматическая установка зависимостей поддерживается только в Ubuntu."
export DEBIAN_FRONTEND=noninteractive
log "Проверка и установка системных зависимостей"
apt-get update
apt-get install -y --no-install-recommends \
  ca-certificates curl openssl iproute2 python3 tar util-linux gawk sed coreutils passwd systemd

for cmd in curl openssl ip python3 tar systemctl awk sed install useradd getent head stat groupadd id date sha256sum sort df chmod chown cp rm mktemp flock; do
  command -v "$cmd" >/dev/null 2>&1 || die "После установки зависимостей не найдена команда '$cmd'."
done

FREE_KB="$(df -Pk /opt 2>/dev/null | awk 'NR==2 {print $4}')"
[[ "$FREE_KB" =~ ^[0-9]+$ ]] || die "Не удалось определить свободное место на диске /opt"
(( FREE_KB >= 2097152 )) || die "Для установки требуется не менее 2 ГБ свободного места на разделе /opt"

# Determine the client-facing IPv4 address automatically; never ask for IP or port.
SERVER_IP="$(ip -4 route get 1.1.1.1 2>/dev/null | awk '{for(i=1;i<=NF;i++) if($i=="src") {print $(i+1); exit}}' || true)"
if [[ -z "$SERVER_IP" ]]; then
  SERVER_IP="$(ip -o -4 addr show scope global | awk '$2 !~ /^(docker|br-|veth|virbr)/ {split($4,a,"/"); print a[1]; exit}')"
fi
[[ -n "$SERVER_IP" ]] || die "Не удалось автоматически определить IPv4-адрес сервера. Проверь сетевой интерфейс и повтори запуск."

printf '\nАвтоматически определён IPv4-адрес сервера: %s\n' "$SERVER_IP"
read -r -p "Использовать этот IP-адрес? [Д/н]: " CONFIRM_IP
case "${CONFIRM_IP,,}" in
  н|нет|n|no)
    read -r -p "Введи IPv4-адрес, по которому клиенты будут обращаться к серверу: " SERVER_IP
    python3 -c 'import ipaddress,sys; ipaddress.IPv4Address(sys.argv[1])' "$SERVER_IP" 2>/dev/null || die "Указан некорректный IPv4-адрес."
    ;;
  ""|д|да|y|yes) ;;
  *) die "Ответь «да» или «нет»." ;;
esac

# Read existing values without displaying secrets.
EXISTING_N8N_URL=""
EXISTING_TEST_TOKEN=""
EXISTING_COUNTER_TOKEN=""
EXISTING_N8N_TIMEOUT="10s"
if [[ -f "$APP_ROOT/config/server.env" ]]; then
  EXISTING_N8N_URL="$(sed -n 's/^MED_NOTIFY_N8N_URL=//p' "$APP_ROOT/config/server.env" | head -n1)"
  EXISTING_TEST_TOKEN="$(sed -n 's/^MED_NOTIFY_TEST_TOKEN=//p' "$APP_ROOT/config/server.env" | head -n1)"
  EXISTING_COUNTER_TOKEN="$(sed -n 's/^MED_NOTIFY_COUNTER_TOKEN=//p' "$APP_ROOT/config/server.env" | head -n1)"
  EXISTING_N8N_TIMEOUT="$(sed -n 's/^MED_NOTIFY_N8N_TIMEOUT=//p' "$APP_ROOT/config/server.env" | head -n1)"
  [[ -n "$EXISTING_N8N_TIMEOUT" ]] || EXISTING_N8N_TIMEOUT="10s"
fi

printf '\nУстановка MED-NOTIFY на Ubuntu\n'
printf 'Автоматически определённый IP: %s\n' "$SERVER_IP"
printf 'Порт сервера: %s (фиксированный)\n\n' "$PORT"

N8N_URL="${MED_NOTIFY_N8N_WEBHOOK_URL:-}"
if [[ -n "$N8N_URL" ]]; then
  log "Используется webhook интеграции MED-NOTIFY, настроенный общим установщиком"
else
  read -r -p "HTTPS URL webhook n8n [${EXISTING_N8N_URL:-обязательно указать}]: " N8N_URL
  N8N_URL="${N8N_URL:-$EXISTING_N8N_URL}"
fi
[[ "$N8N_URL" =~ ^https://[^[:space:]]+$ ]] || die "Укажи корректный HTTPS URL webhook n8n"

# Copy the bundled CA key to a root-only temporary directory. Never install it with the service.
TMP_CA="$(mktemp -d -t med-notify-ca.XXXXXX)"
chmod 700 "$TMP_CA"
CA_KEY="$TMP_CA/ca.key"
install -o root -g root -m 600 "$CA_KEY_SOURCE" "$CA_KEY"
TMP_CERT=""
cleanup() {
  if [[ -n "$TMP_CA" ]]; then rm -rf "$TMP_CA"; fi
  if [[ -n "$TMP_CERT" ]]; then rm -rf "$TMP_CERT"; fi
}
trap cleanup EXIT

CA_PUB="$(openssl x509 -in "$CA_CERT_SOURCE" -pubkey -noout | openssl pkey -pubin -outform DER 2>/dev/null | sha256sum | awk '{print $1}')"
KEY_PUB="$(openssl pkey -in "$CA_KEY" -pubout -outform DER 2>/dev/null | sha256sum | awk '{print $1}')"
[[ -n "$CA_PUB" && "$CA_PUB" == "$KEY_PUB" ]] || die "Закрытый ключ из комплекта не соответствует certs/ca.crt. Установка остановлена."

# Preserve current configuration values and generate tokens only on first installation.
TEST_TOKEN="$EXISTING_TEST_TOKEN"
COUNTER_TOKEN="$EXISTING_COUNTER_TOKEN"
[[ -n "$TEST_TOKEN" ]] || TEST_TOKEN="$(openssl rand -hex 32)"
[[ -n "$COUNTER_TOKEN" ]] || COUNTER_TOKEN="$(openssl rand -hex 32)"
N8N_TIMEOUT="$EXISTING_N8N_TIMEOUT"

# Install Go only if the required toolchain is not already available.
GO_OK=0
if command -v go >/dev/null 2>&1; then
  CURRENT_GO="$(go version | awk '{print $3}' | sed 's/^go//')"
  if [[ "$(printf '%s\n%s\n' "$GO_VERSION" "$CURRENT_GO" | sort -V | tail -n1)" == "$CURRENT_GO" ]]; then GO_OK=1; fi
fi
if (( GO_OK == 0 )); then
  log "Устанавливается Go $GO_VERSION из официального источника"
  GO_META="$(curl -fsSL 'https://go.dev/dl/?mode=json&include=all')" || die "Не удалось получить метаданные Go с go.dev"
  read -r GO_FILE GO_SHA < <(printf '%s' "$GO_META" | python3 -c 'import json,sys; data=json.load(sys.stdin); v="go1.27.4"; item=next(x for x in data if x.get("version")==v); f=next(x for x in item["files"] if x.get("filename")==v+".linux-amd64.tar.gz"); print(f["filename"],f["sha256"])')
  TMP_GO="$(mktemp -d)"
  curl -fL "https://go.dev/dl/$GO_FILE" -o "$TMP_GO/$GO_FILE"
  echo "$GO_SHA  $TMP_GO/$GO_FILE" | sha256sum -c - || die "Контрольная сумма архива Go не совпала"
  rm -rf /usr/local/go
  tar -C /usr/local -xzf "$TMP_GO/$GO_FILE"
  rm -rf "$TMP_GO"
  export PATH="/usr/local/go/bin:$PATH"
fi

# Back up mutable state before updating files. The archive is root-only.
if [[ -d "$APP_ROOT" ]]; then
  BACKUP_ITEMS=()
  for item in config data certs; do
    [[ -e "$APP_ROOT/$item" ]] && BACKUP_ITEMS+=("$item")
  done
  if (( ${#BACKUP_ITEMS[@]} > 0 )); then
    BACKUP_DIR="$APP_ROOT/backups"
    install -d -m 700 "$BACKUP_DIR"
    BACKUP_FILE="$BACKUP_DIR/before-install-$(date +%Y%m%d-%H%M%S).tar.gz"
    tar -czf "$BACKUP_FILE" -C "$APP_ROOT" "${BACKUP_ITEMS[@]}" || die "Не удалось создать резервную копию перед обновлением"
    chmod 600 "$BACKUP_FILE"
    log "Резервная копия существующих настроек, БД и сертификатов: $BACKUP_FILE"
  fi
fi

getent group "$APP_NAME" >/dev/null || groupadd --system "$APP_NAME"
if ! id "$APP_NAME" >/dev/null 2>&1; then
  useradd --system --gid "$APP_NAME" --home-dir "$APP_ROOT" --shell /usr/sbin/nologin "$APP_NAME"
fi

install -d -o "$APP_NAME" -g "$APP_NAME" -m 750 "$APP_ROOT" "$APP_ROOT/bin" "$APP_ROOT/data" "$APP_ROOT/logs"
install -d -o root -g "$APP_NAME" -m 750 "$APP_ROOT/config"
install -d -o "$APP_NAME" -g "$APP_NAME" -m 750 "$APP_ROOT/certs"

# Issue a fresh server certificate signed by the existing CA. Only the server key is stored here.
install -m 644 "$CA_CERT_SOURCE" "$APP_ROOT/certs/ca.crt"
TMP_CERT="$(mktemp -d)"
CA_STATE_DIR="/var/lib/med-notify-ca"
install -d -o root -g root -m 700 "$CA_STATE_DIR"
CA_SERIAL_FILE="$CA_STATE_DIR/ca.srl"
cat > "$TMP_CERT/server.ext" <<EXT
basicConstraints=critical,CA:FALSE
keyUsage=critical,digitalSignature,keyEncipherment
extendedKeyUsage=serverAuth
subjectAltName=IP:$SERVER_IP
subjectKeyIdentifier=hash
authorityKeyIdentifier=keyid,issuer
EXT
openssl req -new -newkey rsa:3072 -nodes \
  -keyout "$TMP_CERT/server.key" \
  -out "$TMP_CERT/server.csr" \
  -subj "/C=RU/O=MED-NOTIFY/CN=$SERVER_IP" >/dev/null 2>&1
flock -x "$CA_SERIAL_FILE.lock" openssl x509 -req -in "$TMP_CERT/server.csr" \
  -CA "$CA_CERT_SOURCE" -CAkey "$CA_KEY" -CAserial "$CA_SERIAL_FILE" -CAcreateserial \
  -out "$TMP_CERT/server.crt" -days 730 -sha256 \
  -extfile "$TMP_CERT/server.ext" >/dev/null 2>&1 || die "Не удалось выпустить серверный сертификат"

# Remove the temporary CA private key as soon as the server certificate is issued.
rm -rf "$TMP_CA"
TMP_CA=""
install -o "$APP_NAME" -g "$APP_NAME" -m 600 "$TMP_CERT/server.key" "$APP_ROOT/certs/server.key"
install -o "$APP_NAME" -g "$APP_NAME" -m 644 "$TMP_CERT/server.crt" "$APP_ROOT/certs/server.crt"
chown "$APP_NAME:$APP_NAME" "$APP_ROOT/certs/ca.crt"
chmod 644 "$APP_ROOT/certs/ca.crt"

# Write environment without printing secrets. Existing tokens are retained on reinstall.
ENV_TMP="$(mktemp)"
cat > "$ENV_TMP" <<ENV
MED_NOTIFY_N8N_URL=$N8N_URL
MED_NOTIFY_N8N_TIMEOUT=$N8N_TIMEOUT
MED_NOTIFY_TEST_TOKEN=$TEST_TOKEN
MED_NOTIFY_COUNTER_TOKEN=$COUNTER_TOKEN
ENV
install -o root -g "$APP_NAME" -m 640 "$ENV_TMP" "$APP_ROOT/config/server.env"
rm -f "$ENV_TMP"

# Build from the self-contained server module; no client files are touched.
log "Сборка серверного приложения"
(
  cd "$SOURCE_DIR"
  export PATH="/usr/local/go/bin:$PATH"
  go mod download
  CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o "$APP_ROOT/bin/med-notify.new" ./cmd/med-notify
)
chown "$APP_NAME:$APP_NAME" "$APP_ROOT/bin/med-notify.new"
chmod 750 "$APP_ROOT/bin/med-notify.new"
mv -f "$APP_ROOT/bin/med-notify.new" "$APP_ROOT/bin/med-notify"

install -o root -g root -m 644 "$SERVICE_SOURCE" /etc/systemd/system/med-notify.service
systemctl daemon-reload
systemctl enable med-notify.service >/dev/null
systemctl restart med-notify.service
sleep 2
systemctl is-active --quiet med-notify.service || {
  journalctl -u med-notify.service -n 40 --no-pager >&2 || true
  die "Служба MED-NOTIFY не запустилась. Настройки и резервная копия сохранены."
}

log "Установка завершена"
printf '\nАдрес сервера для клиентов: https://%s:%s\n' "$SERVER_IP" "$PORT"
printf 'Корневой сертификат клиентов: %s/certs/ca.crt\n' "$APP_ROOT"
printf 'Конфигурация: %s/config/server.env\n' "$APP_ROOT"
printf 'База SQLite: %s/data/notifications.db\n' "$APP_ROOT"
printf 'Журнал службы: journalctl -u med-notify -f\n'
printf '\\nНастройка n8n и workflow выполняется общим установщиком. Клиентские файлы не изменяются.\\n'
