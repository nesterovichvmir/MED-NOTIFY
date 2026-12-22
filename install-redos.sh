#!/usr/bin/env bash
set -Eeuo pipefail

REPO="nesterovichvmir/MED-NOTIFY"
TAG="med-notify-conference-v1.0.0"
RPM="med-notify-conference-1.0.0-1.el7.x86_64.rpm"
BASE_URL="https://github.com/${REPO}/releases/download/${TAG}"

if [[ "${EUID}" -eq 0 ]]; then
    echo "Запустите установщик от обычного пользователя, без sudo."
    exit 1
fi

for cmd in curl sha256sum sudo; do
    command -v "$cmd" >/dev/null 2>&1 || {
        echo "Не найдена необходимая команда: $cmd"
        exit 1
    }
done

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

echo "Загрузка MED-NOTIFY Conference..."
curl -fL --retry 3 "${BASE_URL}/${RPM}" -o "${TMP_DIR}/${RPM}"
curl -fL --retry 3 "${BASE_URL}/${RPM}.sha256" -o "${TMP_DIR}/${RPM}.sha256"

EXPECTED="$(awk '{print $1}' "${TMP_DIR}/${RPM}.sha256")"
ACTUAL="$(sha256sum "${TMP_DIR}/${RPM}" | awk '{print $1}')"

if [[ -z "$EXPECTED" || "$EXPECTED" != "$ACTUAL" ]]; then
    echo "Ошибка: контрольная сумма RPM не совпадает."
    exit 1
fi

echo "SHA256 проверен."
echo "Установка MED-NOTIFY Conference..."

sudo dnf install -y "${TMP_DIR}/${RPM}"

echo "Установка завершена."
