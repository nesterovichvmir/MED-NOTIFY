#!/usr/bin/env bash
set -Eeuo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
fail() { printf '\\n[ОШИБКА] %s\\n' "$*" >&2; exit 1; }

[[ "$EUID" -eq 0 ]] || fail "Запусти общий установщик через sudo."
[[ -r /dev/tty && -w /dev/tty ]] || fail "Для интерактивной установки нужен терминал."

. /etc/os-release
[[ "${ID:-}" == "ubuntu" && ( "${VERSION_ID:-}" == "22.04" || "${VERSION_ID:-}" == "24.04" ) ]] || \\
  fail "Поддерживаются Ubuntu Server 22.04 и 24.04 LTS."

printf '\\nУСТАНОВКА MED-NOTIFY И ИНТЕГРАЦИЙ\\n\\n'
printf '1. MED-NOTIFY + СЭМД + VK → MAX\\n'
printf '2. MED-NOTIFY + СЭМД\\n'
printf '3. MED-NOTIFY + VK → MAX\\n'
printf '4. Только MED-NOTIFY (с базовой интеграцией n8n для регистрации ПК)\\n\\n'
read -r -p "Выберите вариант [1-4]: " choice

case "$choice" in
  1) SELECTED_MODULES="med semd vk" ;;
  2) SELECTED_MODULES="med semd" ;;
  3) SELECTED_MODULES="med vk" ;;
  4) SELECTED_MODULES="med" ;;
  *) fail "Нужно выбрать 1, 2, 3 или 4." ;;
esac

export MED_NOTIFY_MODULES="$SELECTED_MODULES"
printf '\\n[1/2] Установка n8n и настройка выбранных workflow...\\n'
bash "$ROOT/packaging/n8n/install.sh"

WEBHOOK_FILE="/root/.med-notify-n8n-webhook-url"
[[ -s "$WEBHOOK_FILE" ]] || fail "Не найден адрес webhook интеграции MED-NOTIFY: $WEBHOOK_FILE"
MED_NOTIFY_N8N_WEBHOOK_URL="$(cat "$WEBHOOK_FILE")"
[[ "$MED_NOTIFY_N8N_WEBHOOK_URL" =~ ^https://[^[:space:]]+/webhook/[A-Za-z0-9_-]+$ ]] || fail "В файле интеграции MED-NOTIFY сохранён некорректный HTTPS webhook URL."
export MED_NOTIFY_N8N_WEBHOOK_URL

printf '\\n[2/2] Установка серверной части MED-NOTIFY...\\n'
bash "$ROOT/packaging/server/install.sh"

printf '\\nУСТАНОВКА MED-NOTIFY И ВЫБРАННЫХ МОДУЛЕЙ ЗАВЕРШЕНА.\\n'
