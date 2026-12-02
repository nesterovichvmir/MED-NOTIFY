#!/usr/bin/env bash
set -Eeuo pipefail

REPO="nesterovichvmir/MED-NOTIFY"
BRANCH="feature/linux-server-installer"
ARCHIVE_URL="https://codeload.github.com/${REPO}/tar.gz/refs/heads/${BRANCH}"

log() { printf '[MED-NOTIFY] %s\n' "$*"; }
die() { printf '[ОШИБКА] %s\n' "$*" >&2; exit 1; }

[[ "${EUID}" -eq 0 ]] || die "Запусти команду через sudo."
command -v apt-get >/dev/null 2>&1 || die "Не найден apt-get. Поддерживается Ubuntu."
export DEBIAN_FRONTEND=noninteractive
if ! command -v curl >/dev/null 2>&1 || ! command -v tar >/dev/null 2>&1; then
  log "Установка компонентов, необходимых для загрузки установщика"
  apt-get update
  apt-get install -y --no-install-recommends ca-certificates curl tar
fi
command -v curl >/dev/null 2>&1 || die "Не удалось установить curl."
command -v tar >/dev/null 2>&1 || die "Не удалось установить tar."
[[ -r /dev/tty && -w /dev/tty ]] || die "Для интерактивной установки нужен терминал."

TMP_DIR="$(mktemp -d -t med-notify-install.XXXXXX)"
cleanup() { rm -rf "$TMP_DIR"; }
trap cleanup EXIT

log "Загрузка MED-NOTIFY из GitHub (ветка $BRANCH)"
curl -fL --retry 3 --retry-delay 2 "$ARCHIVE_URL" -o "$TMP_DIR/source.tar.gz" || die "Не удалось скачать архив с GitHub."
mkdir "$TMP_DIR/source"
tar -xzf "$TMP_DIR/source.tar.gz" --strip-components=1 -C "$TMP_DIR/source" || die "Не удалось распаковать архив."

INSTALLER="$TMP_DIR/source/install.sh"
[[ -f "$INSTALLER" ]] || die "В архиве отсутствует корневой install.sh"
log "Запуск общего установщика MED-NOTIFY, СЭМД и VK → MAX"
bash "$INSTALLER" </dev/tty
