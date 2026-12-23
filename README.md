# MED-NOTIFY — клиенты консилиумов

Ветка `feature/windows-conference-client` содержит актуальный общий исходный код клиента MED-NOTIFY Conference для двух платформ: **Windows** и **RED OS**.

Обе платформы используют одну реализацию уведомлений о консилиумах и счётчика неподписанных СЭМД. Платформенные различия вынесены в файлы автозапуска, защищённого хранения и системных уведомлений.

## Актуальные версии

| Платформа | Версия | Пакет | Статус проверки |
|---|---:|---|---|
| Windows x64 | 1.0.1 | `MED-NOTIFY-Conference-Setup.exe` | Установка, подключение, счётчик СЭМД и автозапуск после перезагрузки проверены на одном ПК с Windows 10 IoT Enterprise LTSC 2021 |
| RED OS x86_64 | 1.0.1 | `med-notify-conference-1.0.1-1.el7.x86_64.rpm` | Проверена установка и обновление RPM поверх 1.0.0 на одном тестовом ПК |

Релизы:
- [Windows v1.0.1](https://github.com/nesterovichvmir/MED-NOTIFY/releases/tag/med-notify-conference-windows-v1.0.1)
- [RED OS v1.0.1](https://github.com/nesterovichvmir/MED-NOTIFY/releases/tag/med-notify-conference-v1.0.1)

SHA256 установщика Windows:
`88C26DD86B856D79D51DA0BEF245A08A57F81E984A1D24208FE7D8C4CBFEC341`

SHA256 RPM RED OS:
`07ee03e51e3612589437b6790f57ed0eee09f0914c6904f7a40a98a32a211c`

Проверки выполнены на одном тестовом компьютере для каждой ОС. Это не является подтверждением совместимости со всеми конфигурациями рабочих мест.

## Возможности клиента

- Получение уведомлений о незакрытых консилиумах для врача, указанного в настройках.
- Отображение количества неподписанных СЭМД в системном трее.
- Выборка СЭМД за текущий календарный день по времени SQL Server.
- Фильтрация СЭМД по ФИО врача из настроек клиента.
- Обновление счётчика каждые 5 минут.
- Отображение значений больше 99 как `99+`.
- Сохранение работы уведомлений о консилиумах независимо от результата запроса счётчика.
- Автоматический запуск клиента при входе пользователя в систему.
- Сохранение настроек подключения и защищённое хранение пароля.

## SQL-запросы

Клиент подключается непосредственно к SQL Server МИС.

- `conference.sql` — запрос незакрытых консилиумов.
- `unsigned_semd.sql` — запрос количества неподписанных СЭМД.

Условия выборки СЭМД:
- статус документа: `MedicalDocumentStatusID_Ref = 2`;
- автор документа — врач, ФИО которого задано в настройках;
- дата документа — текущий календарный день по времени сервера БД.

## Структура репозитория

| Путь | Назначение |
|---|---|
| `cmd/conference-client/` | Общая точка входа клиента и платформенные реализации автозапуска |
| `internal/notification/` | Системные уведомления Windows и Linux |
| `internal/securestore/` | Защищённое хранение параметров подключения |
| `internal/traycounter/` | Формирование значка счётчика СЭМД |
| `conference.sql` | Запрос уведомлений о консилиумах |
| `unsigned_semd.sql` | Запрос количества неподписанных СЭМД |
| `packaging/windows/` | Сценарий Inno Setup для Windows |
| `packaging/redos/` | RPM spec и сценарии сборки/установки RED OS |
| `.github/workflows/windows-conference-client.yml` | CI-сборка Windows x64 и установщика |

## Установка и обновление

### Windows

Скачайте `MED-NOTIFY-Conference-Setup.exe` из [релиза Windows v1.0.1](https://github.com/nesterovichvmir/MED-NOTIFY/releases/tag/med-notify-conference-windows-v1.0.1) и запустите установщик от имени обычного пользователя. Установка выполняется в профиль пользователя и не требует прав администратора.

### RED OS

Скачайте RPM из [релиза RED OS v1.0.1](https://github.com/nesterovichvmir/MED-NOTIFY/releases/tag/med-notify-conference-v1.0.1). Для обновления установленного пакета:

```bash
sudo rpm -Uvh med-notify-conference-1.0.1-1.el7.x86_64.rpm
```

Проверка установленной версии:

```bash
rpm -q med-notify-conference
```

Пользовательские настройки RED OS находятся отдельно от RPM:

```text
~/.config/med-notify-conference/config.json
~/.config/med-notify-conference/password.key
```

При штатном обновлении RPM эти файлы сохраняются.

## Сборка

### Windows x64

Сборка выполняется GitHub Actions workflow `Windows Conference Client` на Windows Server 2022 с Go 1.27.4, MinGW-w64 UCRT64 и Inno Setup 6. Workflow запускается при изменениях исходников клиента, общих компонентов, SQL-файлов и `packaging/windows/`, а также вручную через `workflow_dispatch`.

### RED OS x86_64

Сборку выполняйте от обычного пользователя на RED OS с Go не ниже 1.27.4, RPM build tools и системными библиотеками GTK/Fyne:

```bash
git clone -b feature/windows-conference-client --single-branch https://github.com/nesterovichvmir/MED-NOTIFY.git
cd MED-NOTIFY
chmod +x packaging/redos/build-rpm.sh
./packaging/redos/build-rpm.sh
```

Сценарий собирает `cmd/conference-client`, включает оба SQL-файла в RPM и формирует контрольную сумму SHA-256.

## Безопасность

- Не публикуйте конфигурацию клиента, SQL-учётные данные, пароли, токены и ключи.
- Не добавляйте пользовательские файлы конфигурации и секреты в репозиторий.
- Перед распространением проверяйте SHA-256 установочного пакета.
- Учитывайте настройки TLS SQL Server и требования доверенной сети вашей организации.

## История релизов

- `med-notify-conference-v1.0.0` — первоначальный релиз клиента для RED OS.
- `med-notify-conference-v1.0.1` — счётчик неподписанных СЭМД и обновлённая сборка RED OS.
- `med-notify-conference-windows-v1.0.1` — первый отдельный релиз клиента Windows.
