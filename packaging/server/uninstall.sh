#!/usr/bin/env bash
set -Eeuo pipefail

[[ $EUID -eq 0 ]] || { echo "Запусти от root: sudo bash packaging/server/uninstall.sh" >&2; exit 1; }
read -r -p "Удалить службу и исполняемый файл MED-NOTIFY? База, конфигурация и сертификаты сохранятся. [y/N]: " ANSWER
[[ "$ANSWER" == "y" || "$ANSWER" == "Y" ]] || { echo "Отменено."; exit 0; }
systemctl disable --now med-notify.service 2>/dev/null || true
rm -f /etc/systemd/system/med-notify.service
systemctl daemon-reload
rm -f /opt/med-notify/bin/med-notify
printf 'Служба и исполняемый файл удалены. Данные, настройки, сертификаты и резервные копии сохранены в /opt/med-notify.\n'
