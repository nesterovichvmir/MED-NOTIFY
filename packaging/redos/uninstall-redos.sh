#!/usr/bin/env bash
set -Eeuo pipefail

if [[ "$(id -u)" -eq 0 ]]; then
    echo "Запустите удаление от обычного пользователя, не через sudo."
    exit 1
fi

if pgrep -u "$UID" -x med-notify >/dev/null 2>&1; then
    echo "Закройте MED-NOTIFY перед удалением."
    exit 1
fi

if ! rpm -q med-notify >/dev/null 2>&1; then
    echo "MED-NOTIFY не установлен."
    exit 0
fi

sudo -v

echo "Удаление пакета MED-NOTIFY..."
sudo dnf remove -y med-notify

# Удаляем ярлык только текущего пользователя.
if command -v xdg-user-dir >/dev/null 2>&1; then
    DESKTOP_DIR="$(xdg-user-dir DESKTOP 2>/dev/null || true)"
    if [[ -n "$DESKTOP_DIR" ]]; then
        rm -f "${DESKTOP_DIR}/MED-NOTIFY.desktop"
    fi
fi

# Удаляем автозапуск с учётом XDG_CONFIG_HOME.
CONFIG_HOME="${XDG_CONFIG_HOME:-$HOME/.config}"
rm -f "${CONFIG_HOME}/autostart/med-notify.desktop"

echo
echo "MED-NOTIFY удалён."
echo "Пользовательские настройки и регистрационные данные сохранены."
