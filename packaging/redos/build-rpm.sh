#!/usr/bin/env bash
set -Eeuo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
VERSION="1.0.1"
RELEASE="1"
PACKAGE="med-notify-conference"
ARCHIVE="${PACKAGE}-${VERSION}.tar.gz"

BINARY="${ROOT_DIR}/dist/${PACKAGE}"
SQL="${ROOT_DIR}/conference.sql"
SQL_UNSIGNED="${ROOT_DIR}/unsigned_semd.sql"
SPEC="${ROOT_DIR}/packaging/redos/med-notify.spec"

RPMBUILD_DIR="${HOME}/rpmbuild"
SOURCES_DIR="${RPMBUILD_DIR}/SOURCES"
SPECS_DIR="${RPMBUILD_DIR}/SPECS"
STAGING_DIR="$(mktemp -d)"

cleanup() {
    rm -rf "$STAGING_DIR"
}
trap cleanup EXIT

if [[ "$(id -u)" -eq 0 ]]; then
    echo "Запустите сборку от обычного пользователя."
    exit 1
fi

for cmd in go rpmbuild; do
    if ! command -v "$cmd" >/dev/null 2>&1; then
        echo "Ошибка: команда не найдена: $cmd"
        exit 1
    fi
done

for file in "$SQL" "$SQL_UNSIGNED" "$SPEC"; do
    if [[ ! -f "$file" ]]; then
        echo "Ошибка: не найден файл: $file"
        exit 1
    fi
done

mkdir -p "$SOURCES_DIR" "$SPECS_DIR" "${ROOT_DIR}/dist"

echo "Сборка приложения..."
(
    cd "$ROOT_DIR"
    go build -trimpath -o "$BINARY" ./cmd/conference-client
)

PACKAGE_ROOT="${STAGING_DIR}/${PACKAGE}-${VERSION}"

install -D -m 755 "$BINARY" \
    "${PACKAGE_ROOT}/opt/${PACKAGE}/${PACKAGE}"
install -D -m 644 "$SQL" \
    "${PACKAGE_ROOT}/opt/${PACKAGE}/conference.sql"
install -D -m 644 "$SQL_UNSIGNED" \
    "${PACKAGE_ROOT}/opt/${PACKAGE}/unsigned_semd.sql"

tar -czf "${SOURCES_DIR}/${ARCHIVE}" \
    -C "$STAGING_DIR" "${PACKAGE}-${VERSION}"

install -m 644 "$SPEC" "${SPECS_DIR}/${PACKAGE}.spec"

echo "Сборка RPM..."
rpmbuild -bb "${SPECS_DIR}/${PACKAGE}.spec"

mapfile -t RPM_FILES < <(find "${RPMBUILD_DIR}/RPMS" -maxdepth 2 -type f \
    -name "${PACKAGE}-${VERSION}-${RELEASE}*.rpm" -print)

if [[ "${#RPM_FILES[@]}" -ne 1 ]]; then
    echo "Ошибка: ожидался один RPM-файл версии ${VERSION}-${RELEASE}, найдено: ${#RPM_FILES[@]}"
    printf '%s\n' "${RPM_FILES[@]}"
    exit 1
fi

RPM="${RPM_FILES[0]}"

(
    cd "$(dirname "$RPM")"
    sha256sum "$(basename "$RPM")" > "$(basename "$RPM").sha256"
)

echo
echo "Сборка завершена:"
ls -lh "$RPM" "${RPM}.sha256"
