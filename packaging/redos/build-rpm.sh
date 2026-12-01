#!/usr/bin/env bash
set -Eeuo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
VERSION="1.0.0"
RELEASE="1"
PACKAGE="med-notify"
ARCHIVE="${PACKAGE}-${VERSION}.tar.gz"

BINARY="${ROOT_DIR}/dist/med-notify"
CERT="${ROOT_DIR}/certs/ca.crt"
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

for file in "$BINARY" "$CERT" "$SPEC"; do
    if [[ ! -f "$file" ]]; then
        echo "Ошибка: не найден файл: $file"
        exit 1
    fi
done

if ! command -v rpmbuild >/dev/null 2>&1; then
    echo "Ошибка: rpmbuild не установлен."
    exit 1
fi

mkdir -p "$SOURCES_DIR" "$SPECS_DIR"

PACKAGE_ROOT="${STAGING_DIR}/${PACKAGE}-${VERSION}"
install -D -m 755 "$BINARY" \
    "${PACKAGE_ROOT}/opt/med-notify/med-notify"
install -D -m 644 "$CERT" \
    "${PACKAGE_ROOT}/opt/med-notify/certs/ca.crt"

tar -czf "${SOURCES_DIR}/${ARCHIVE}" \
    -C "$STAGING_DIR" "${PACKAGE}-${VERSION}"

install -m 644 "$SPEC" "${SPECS_DIR}/${PACKAGE}.spec"

echo "Сборка RPM..."
rpmbuild -bb "${SPECS_DIR}/${PACKAGE}.spec"

RPM="${RPMBUILD_DIR}/RPMS/x86_64/${PACKAGE}-${VERSION}-${RELEASE}.el7.x86_64.rpm"

if [[ ! -f "$RPM" ]]; then
    echo "Ошибка: RPM не создан: $RPM"
    exit 1
fi

(
    cd "$(dirname "$RPM")"
    sha256sum "$(basename "$RPM")" > "$(basename "$RPM").sha256"
)

echo
echo "Сборка завершена:"
ls -lh "$RPM" "${RPM}.sha256"
