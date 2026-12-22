#!/usr/bin/env bash
set -Eeuo pipefail

REPO="nesterovichvmir/MED-NOTIFY"
BRANCH="feature/conference-semd-counter"
APP_DIR="/opt/med-notify-conference"
APP_BIN="${APP_DIR}/med-notify-conference"
BASE_URL="https://codeload.github.com/${REPO}/tar.gz/refs/heads/${BRANCH}"

if [[ "${EUID}" -eq 0 ]]; then
    echo "Запустите установщик от обычного пользователя, без sudo."
    exit 1
fi

for cmd in curl tar go sudo pkg-config; do
    command -v "$cmd" >/dev/null 2>&1 || {
        echo "Не найдена необходимая команда: $cmd"
        exit 1
    }
done

if [[ ! -x "$APP_BIN" ]]; then
    echo "Не найден установленный клиент: $APP_BIN"
    echo "Этот тестовый установщик рассчитан на обновление уже установленного MED-NOTIFY Conference."
    exit 1
fi

GO_VERSION="$(go env GOVERSION | sed 's/^go//')"
if [[ "$(printf '%s\n' "1.27.4" "$GO_VERSION" | sort -V | head -n1)" != "1.27.4" ]]; then
    echo "Требуется Go не ниже 1.27.4; обнаружен: $GO_VERSION"
    exit 1
fi

if [[ "$(go env CGO_ENABLED)" != "1" ]]; then
    echo "Для сборки графического клиента требуется CGO_ENABLED=1."
    exit 1
fi

if ! command -v cc >/dev/null 2>&1; then
    echo "Не найден C-компилятор (cc), необходимый для сборки Fyne."
    exit 1
fi

for module in gtk+-3.0 gl x11 xrandr xi xcursor xinerama; do
    if ! pkg-config --exists "$module"; then
        echo "Не найден development-модуль: $module"
        echo "Установите соответствующий пакет -devel в RED OS и повторите запуск."
        exit 1
    fi
done

if pgrep -u "$UID" -f "^$APP_BIN$" >/dev/null 2>&1; then
    echo "Клиент MED-NOTIFY сейчас запущен."
    echo "Полностью завершите его через меню значка в системном трее и повторите запуск."
    exit 1
fi

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

echo "Загрузка тестовой версии из ветки $BRANCH..."
curl -fL --retry 3 "$BASE_URL" -o "$TMP_DIR/source.tar.gz"
tar -xzf "$TMP_DIR/source.tar.gz" -C "$TMP_DIR"
SOURCE_DIR="$(find "$TMP_DIR" -mindepth 1 -maxdepth 1 -type d | head -n1)"

if [[ -z "$SOURCE_DIR" || ! -f "$SOURCE_DIR/go.mod" ]]; then
    echo "Не удалось найти исходный код после распаковки."
    exit 1
fi

echo "Проверка зависимостей и сборка клиента..."
(
    cd "$SOURCE_DIR"
    go build -trimpath -o "$TMP_DIR/med-notify-conference" ./cmd/conference-client
)

for file in conference.sql unsigned_semd.sql; do
    if [[ ! -s "$SOURCE_DIR/$file" ]]; then
        echo "Не найден SQL-файл: $file"
        exit 1
    fi
done

echo "Запрос sudo для резервного копирования и установки..."
sudo -v
BACKUP_DIR="/var/backups/med-notify-conference-test-$(date +%Y%m%d-%H%M%S)"
sudo install -d -m 700 "$BACKUP_DIR"
sudo cp -a "$APP_BIN" "$APP_DIR/conference.sql" "$BACKUP_DIR/"
echo "Резервная копия: $BACKUP_DIR"

sudo install -m 755 "$TMP_DIR/med-notify-conference" "$APP_BIN"
sudo install -m 644 "$SOURCE_DIR/conference.sql" "$APP_DIR/conference.sql"
sudo install -m 644 "$SOURCE_DIR/unsigned_semd.sql" "$APP_DIR/unsigned_semd.sql"

echo
echo "Тестовая версия установлена."
echo "Настройки пользователя и зашифрованный пароль не изменялись."
echo "Резервная копия предыдущего бинарного файла и conference.sql: $BACKUP_DIR"
echo "Запустите MED-NOTIFY из меню приложений."
