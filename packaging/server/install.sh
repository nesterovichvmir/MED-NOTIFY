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
SERVICE_SOURCE="$SCRIPT_DIR/med-notify.service"

log() { printf '[MED-NOTIFY] %s\n' "$*"; }
die() { printf '[ОШИБКА] %s\n' "$*" >&2; exit 1; }

[[ $EUID -eq 0 ]] || die "Запусти установщик от root: sudo bash packaging/server/install.sh"
[[ -f "$SOURCE_DIR/go.mod" ]] || die "Не найдена серверная часть: $SOURCE_DIR"
[[ -f "$CA_CERT_SOURCE" ]] || die "Не найден корневой сертификат: $CA_CERT_SOURCE"
[[ -f "$SERVICE_SOURCE" ]] || die "Не найден файл systemd: $SERVICE_SOURCE"

. /etc/os-release
[[ "${ID:-}" == "ubuntu" && ( "${VERSION_ID:-}" == "22.04" || "${VERSION_ID:-}" == "24.04" ) ]] || \
  die "Поддерживаются Ubuntu 22.04 и Ubuntu 24.04. Обнаружено: ${PRETTY_NAME:-неизвестная ОС}"
[[ "$(uname -m)" == "x86_64" ]] || die "Поддерживается архитектура x86_64"

for cmd in curl openssl ip python3 tar systemctl awk sed install useradd getent; do
  command -v "$cmd" >/dev/null 2>&1 || die "Не найдена обязательная команда '$cmd'. Установи пакет, содержащий эту команду, и повтори запуск."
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

read -r -p "HTTPS URL webhook n8n [${EXISTING_N8N_URL:-обязательно указать}]: " N8N_URL
N8N_URL="${N8N_URL:-$EXISTING_N8N_URL}"
[[ "$N8N_URL" =~ ^https://[^[:space:]]+$ ]] || die "Укажи корректный HTTPS URL webhook n8n"

DEFAULT_CA_KEY="/root/med-notify-ca/ca.key"
read -r -p "Путь к закрытому ключу существующего корневого CA [${DEFAULT_CA_KEY}]: " CA_KEY
CA_KEY="${CA_KEY:-$DEFAULT_CA_KEY}"
[[ -f "$CA_KEY" ]] || die "Не найден закрытый ключ CA: $CA_KEY. Перед установкой безопасно размести его на сервере с правами root-only."
[[ "$(stat -c '%u' "$CA_KEY")" == "0" ]] || die "Закрытый ключ CA должен принадлежать root"
CA_KEY_MODE="$(stat -c '%a' "$CA_KEY")"
if (( (8#$CA_KEY_MODE & 077) != 0 )); then die "Права закрытого ключа CA должны запрещать доступ группе и остальным (например, chmod 600)"; fi

CA_CERT_TMP="$(mktemp)"
trap 'rm -f "$CA_CERT_TMP"' EXIT
cp "$CA_CERT_SOURCE" "$CA_CERT_TMP"
CA_PUB="$(openssl x509 -in "$CA_CERT_TMP" -pubkey -noout | openssl pkey -pubin -outform DER 2>/dev/null | sha256sum | awk '{print $1}')"
KEY_PUB="$(openssl pkey -in "$CA_KEY" -pubout -outform DER 2>/dev/null | sha256sum | awk '{print $1}')"
[[ -n "$CA_PUB" && "$CA_PUB" == "$KEY_PUB" ]] || die "Закрытый ключ не соответствует опубликованному certs/ca.crt. Сертификат и ключ клиентов менять нельзя."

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
trap 'rm -rf "$TMP_CERT" "$CA_CERT_TMP"' EXIT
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
openssl x509 -req -in "$TMP_CERT/server.csr" \
  -CA "$CA_CERT_SOURCE" -CAkey "$CA_KEY" -CAserial "$TMP_CERT/ca.srl" -CAcreateserial \
  -out "$TMP_CERT/server.crt" -days 730 -sha256 \
  -extfile "$TMP_CERT/server.ext" >/dev/null 2>&1 || die "Не удалось выпустить серверный сертификат"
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
printf '\nУстановщик не устанавливает n8n и не меняет клиентские файлы.\n'
