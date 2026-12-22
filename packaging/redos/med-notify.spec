%global debug_package %{nil}
Name:           med-notify-conference
Version:        1.0.1
Release:        1%{?dist}
Summary:        MED-NOTIFY conference notification client
License:        Proprietary
BuildArch:      x86_64
Source0:        %{name}-%{version}.tar.gz

Requires:       gtk3
Requires:       glib2
Requires:       libX11
Requires:       libXrandr
Requires:       libXi
Requires:       libXcursor
Requires:       libXinerama
Requires:       mesa-libGL
Requires:       wmctrl

%description
MED-NOTIFY conference notification client for RED OS.

%prep
%setup -q

%build
# Binary is built on the target RED OS system.

%install
mkdir -p %{buildroot}/opt/med-notify-conference
install -m 755 opt/med-notify-conference/med-notify-conference %{buildroot}/opt/med-notify-conference/med-notify-conference
install -m 644 opt/med-notify-conference/conference.sql %{buildroot}/opt/med-notify-conference/conference.sql
install -m 644 opt/med-notify-conference/unsigned_semd.sql %{buildroot}/opt/med-notify-conference/unsigned_semd.sql

mkdir -p %{buildroot}/usr/share/applications
cat > %{buildroot}/usr/share/applications/med-notify-conference.desktop <<'DESKTOP'
[Desktop Entry]
Type=Application
Name=MED-NOTIFY — консилиумы
Comment=Уведомления о консилиумах
Exec=/opt/med-notify-conference/med-notify-conference
Terminal=false
Categories=Utility;
StartupNotify=true
DESKTOP
chmod 644 %{buildroot}/usr/share/applications/med-notify-conference.desktop

%files
%dir /opt/med-notify-conference
/opt/med-notify-conference/med-notify-conference
/opt/med-notify-conference/conference.sql
/opt/med-notify-conference/unsigned_semd.sql
/usr/share/applications/med-notify-conference.desktop

%post
/usr/bin/update-desktop-database /usr/share/applications >/dev/null 2>&1 || :

# Создание ярлыка и автозагрузки для пользователя, запустившего sudo.
if [ -n "$SUDO_USER" ] && [ "$SUDO_USER" != "root" ]; then
    TARGET_USER="$SUDO_USER"
else
    TARGET_USER="user"
fi

USER_HOME="$(getent passwd "$TARGET_USER" | cut -d: -f6)"

if [ -n "$USER_HOME" ] && [ -d "$USER_HOME" ]; then
    DESKTOP_DIR="$(su - "$TARGET_USER" -c 'xdg-user-dir DESKTOP' 2>/dev/null || true)"
    [ -n "$DESKTOP_DIR" ] || DESKTOP_DIR="$USER_HOME/Рабочий стол"

    mkdir -p "$DESKTOP_DIR" "$USER_HOME/.config/autostart"

    cp /usr/share/applications/med-notify-conference.desktop \
       "$DESKTOP_DIR/med-notify-conference.desktop"

    cp /usr/share/applications/med-notify-conference.desktop \
       "$USER_HOME/.config/autostart/med-notify-conference.desktop"

    chown "$TARGET_USER":"$(id -gn "$TARGET_USER")" \
       "$DESKTOP_DIR/med-notify-conference.desktop" \
       "$USER_HOME/.config/autostart/med-notify-conference.desktop"

    chmod 755 "$DESKTOP_DIR/med-notify-conference.desktop"
    chmod 644 "$USER_HOME/.config/autostart/med-notify-conference.desktop"
fi

%preun
if [ "$1" -eq 0 ]; then
    if [ -n "$SUDO_USER" ] && [ "$SUDO_USER" != "root" ]; then
        TARGET_USER="$SUDO_USER"
    else
        TARGET_USER="user"
    fi

    USER_HOME="$(getent passwd "$TARGET_USER" | cut -d: -f6)"

    if [ -n "$USER_HOME" ] && [ -d "$USER_HOME" ]; then
        DESKTOP_DIR="$(su - "$TARGET_USER" -c 'xdg-user-dir DESKTOP' 2>/dev/null || true)"
        [ -n "$DESKTOP_DIR" ] || DESKTOP_DIR="$USER_HOME/Рабочий стол"

        rm -f "$DESKTOP_DIR/med-notify-conference.desktop"
        rm -f "$USER_HOME/.config/autostart/med-notify-conference.desktop"
    fi
fi

%postun
/usr/bin/update-desktop-database /usr/share/applications >/dev/null 2>&1 || :

%changelog
* Tue Dec 22 2026 Vladimir Nesterovich <nesterovichvmir@gmail.com> - 1.0.1-1
- Добавлен счётчик неподписанных СЭМД за текущий день в системном трее

* Thu Dec 10 2026 Vladimir Nesterovich <nesterovichvmir@gmail.com> - 1.0.0-1
- Add desktop shortcut and user autostart entry
