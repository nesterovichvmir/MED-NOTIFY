#!/usr/bin/env bash
set -Eeuo pipefail

REPO="nesterovichvmir/med-notify-client-dev"
TAG="redos-v1.0.0"
RPM_NAME="med-notify-1.0.0-1.el7.x86_64.rpm"
BASE_URL="https://github.com/${REPO}/releases/download/${TAG}"

if [[ "$(id -u)" -eq 0 ]]; then
    echo "Запустите установщик от обычного пользователя, не через sudo."
    exit 1
fi

if [[ ! -f /etc/redos-release ]]; then
    echo "Ошибка: эта версия установщика предназначена для RED OS."
    exit 1
fi

if [[ "$(uname -m)" != "x86_64" ]]; then
    echo "Ошибка: поддерживается только архитектура x86_64."
    exit 1
fi

if ! command -v xdg-user-dir >/dev/null 2>&1; then
    echo "Ошибка: не найдена команда xdg-user-dir."
    exit 1
fi

DESKTOP_DIR="$(xdg-user-dir DESKTOP)"
if [[ -z "$DESKTOP_DIR" || ! -d "$DESKTOP_DIR" ]]; then
    echo "Ошибка: не удалось определить папку рабочего стола."
    exit 1
fi

if pgrep -u "$UID" -x med-notify >/dev/null 2>&1; then
    echo "Закройте MED-NOTIFY перед установкой или обновлением."
    exit 1
fi

command -v curl >/dev/null 2>&1 || {
    echo "Ошибка: не установлена утилита curl."
    exit 1
}
command -v sha256sum >/dev/null 2>&1 || {
    echo "Ошибка: не найдена утилита sha256sum."
    exit 1
}

sudo -v

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

cd "$TMP_DIR"

echo "Скачивание пакета MED-NOTIFY..."
curl -fL --retry 3 -o "$RPM_NAME" "${BASE_URL}/${RPM_NAME}"
curl -fL --retry 3 -o "${RPM_NAME}.sha256" "${BASE_URL}/${RPM_NAME}.sha256"

echo "Проверка SHA-256..."
sha256sum -c "${RPM_NAME}.sha256"

echo "Установка MED-NOTIFY..."
sudo dnf install -y "$TMP_DIR/$RPM_NAME"

echo "Создание ярлыка на рабочем столе..."
cat > "${DESKTOP_DIR}/MED-NOTIFY.desktop" <<'DESKTOP'
[Desktop Entry]
Type=Application
Name=MED-NOTIFY
Comment=Уведомления MED-NOTIFY
Exec=/opt/med-notify/med-notify
Terminal=false
Categories=Utility;
StartupNotify=true
DESKTOP

chmod 755 "${DESKTOP_DIR}/MED-NOTIFY.desktop"
if command -v gio >/dev/null 2>&1; then
    gio set "${DESKTOP_DIR}/MED-NOTIFY.desktop" metadata::trusted true 2>/dev/null || true
fi

echo
echo "MED-NOTIFY успешно установлен."
echo "Ярлык создан на рабочем столе."
echo "Автозапуск приложения настраивается самим MED-NOTIFY после регистрации."
