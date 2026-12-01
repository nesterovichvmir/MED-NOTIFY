%global debug_package %{nil}
Name:           med-notify
Version:        1.0.0
Release:        1%{?dist}
Summary:        MED-NOTIFY desktop client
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

%description
MED-NOTIFY desktop client for RED OS.

%prep
%setup -q

%build
# Binary is built on the target RED OS system.

%install
mkdir -p %{buildroot}/opt/med-notify/certs
install -m 755 opt/med-notify/med-notify %{buildroot}/opt/med-notify/med-notify
install -m 644 opt/med-notify/certs/ca.crt %{buildroot}/opt/med-notify/certs/ca.crt

mkdir -p %{buildroot}/usr/share/applications
cat > %{buildroot}/usr/share/applications/med-notify.desktop <<'DESKTOP'
[Desktop Entry]
Type=Application
Name=MED-NOTIFY
Comment=Уведомления MED-NOTIFY
Exec=/opt/med-notify/med-notify
Terminal=false
Categories=Utility;
StartupNotify=true
DESKTOP
chmod 644 %{buildroot}/usr/share/applications/med-notify.desktop

%files
%dir /opt/med-notify
%dir /opt/med-notify/certs
/opt/med-notify/med-notify
/opt/med-notify/certs/ca.crt
/usr/share/applications/med-notify.desktop

%post
/usr/bin/update-desktop-database /usr/share/applications >/dev/null 2>&1 || :

%postun
/usr/bin/update-desktop-database /usr/share/applications >/dev/null 2>&1 || :

%changelog
* Tue Dec 01 2026 Vladimir Nesterovich <nesterovichvmir@gmail.com> - 1.0.0-1
- Initial RED OS package
