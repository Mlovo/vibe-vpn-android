# CLAUDE.md — VibeVPN Android (форк vibe-vpn)

Этот файл читает Claude Code в начале каждой сессии. Держи его актуальным: если меняется
архитектура, команды сборки или правила — обнови этот файл в том же коммите.

## Что это за проект

Форк [zalupacode228/vibe-vpn](https://github.com/zalupacode228/vibe-vpn) — Windows VPN-клиента на
Go + Wails v2 + sing-box. Цель форка: **Android-клиент** с тем же набором возможностей
(VLESS/Reality/XHTTP, Hysteria2, TUIC, WireGuard/AmneziaWG, WARP-генератор и WARP Detour,
подписки, гео-списки, Bypass RU, AdBlock, split tunneling по приложениям, журнал ядра, бэкап профиля).

Десктопная версия остаётся в репозитории как есть и синхронизируется с upstream.

## Принятые решения

- Название: **VibeVPN Android**, `applicationId` = `io.github.mlovo.vibevpn` (форк: github.com/Mlovo/vibe-vpn-android).
- UI: нативный Kotlin + Jetpack Compose (Material 3). WebView/переиспользование `frontend/` — не делаем.
- Монорепо: `android/` и `mobile/` живут в этом же форке рядом с desktop.
- minSdk 26 (Android 8.0).
- Распространение: GitHub Releases (APK по ABI + universal). Без Google Play Services — F-Droid остаётся возможным.

## Структура репозитория (целевая)

```
/                      # upstream: desktop (Wails). Не ломать — мерджим upstream регулярно
├── app.go, main.go    # Wails-контроллер (Windows-only), в Android НЕ используется
├── pkg/               # Общий Go-код. Должен собираться под GOOS=android (см. правила ниже)
│   ├── models/        # Node, Settings, Subscription, AppRule, CustomList — общий формат JSON
│   ├── subs/          # Парсер ссылок/подписок (vless://, vmess://, ss://, trojan://, hy2://, tuic://, Clash, Base64)
│   ├── warp/          # Генерация WARP (AWG/MASQUE) и парсер WireGuard/AWG .conf
│   ├── singbox/       # config.go — генератор JSON-конфига sing-box; controller.go — запуск .exe (Windows)
│   ├── storage/       # JSON-хранилище (сейчас %APPDATA%\VPN — сделать путь инъецируемым)
│   ├── pinger/        # TCP/ICMP пинг
│   └── procmon/, tray/, autostart/   # Windows-only, на Android заменяются нативными аналогами
├── mobile/            # НОВОЕ: gomobile-фасад (package mobile) → libvibe.aar
└── android/           # НОВОЕ: Gradle-проект (Kotlin + Jetpack Compose)
    ├── app/           # UI, VpnService, QS-тайл, уведомления
    └── libs/          # сюда кладётся собранный libvibe.aar (не коммитить, собирается в CI)
```

## Ключевые архитектурные решения

1. **Ядро — sing-box-lx, встроенное как библиотека (libbox), а не отдельный процесс.**
   Desktop использует `sing-box.exe` версии `v1.14.4-lx.33` (форк Leadaxe/sing-box-lx, Go-модуль
   остаётся `github.com/sagernet/sing-box`). На Android процесс-бинарник не годится — собираем
   libbox через gomobile с тегами, минимально:
   `with_gvisor,with_quic,with_wireguard,with_utls,with_clash_api,with_awg,with_xhttp`.
   Desktop-сборка также включает `with_tailscale,with_openvpn,with_openconnect,with_lxd,...` —
   на Android их НЕ включаем без явной необходимости (размер APK).
   Референс рабочей Android-интеграции этого же ядра: Leadaxe/LxBox (GPLv3) и официальный SFA.
2. **Один AAR**: libbox + наш пакет `mobile/` собираются одним `gomobile bind`, иначе два Go-рантайма в процессе.
3. **Конфиг генерирует Go (`pkg/singbox/config.go`)**, Kotlin его не собирает. Kotlin передаёт
   Settings/Node/Rules как JSON → получает JSON конфига → отдаёт в libbox.
4. **Формат данных совместим с desktop**: `models.*` и экспорт профиля (`ExportProfile`) должны
   импортироваться в обе стороны. Не переименовывать JSON-теги в `pkg/models`.
5. **UI — нативный Compose (Material 3, тёмная тема по умолчанию)**, строки RU/EN берём из
   `frontend/src/i18n.js` → `res/values/strings.xml` и `res/values-ru/strings.xml`.

## Соответствие Windows → Android

| Desktop                          | Android                                                        |
|----------------------------------|----------------------------------------------------------------|
| wintun + права администратора    | `VpnService` + системный диалог разрешения VPN                 |
| `tun` inbound `interface_name`   | fd из `VpnService.Builder.establish()` через PlatformInterface |
| `process_name` / `process_path`  | `package_name` (sing-box) / `addAllowed/DisallowedApplication` |
| procmon (процессы + иконки .exe) | `PackageManager` (установленные приложения + иконки)           |
| tray                             | foreground-уведомление + Quick Settings Tile                   |
| autostart                        | Always-on VPN (системная настройка) + `BOOT_COMPLETED`         |
| Kill Switch (`strict_route`)     | «Блокировать соединения без VPN» — только через системные настройки (deep link) |
| CheckVPNConflicts / Kill         | Невозможно на Android — убрать                                 |
| Автообновление .exe              | Проверка GitHub Releases + скачивание APK / открытие страницы  |
| QR с экрана/веб-камеры           | CameraX + ZXing (без Google ML Kit — ради F-Droid)            |
| HWID                             | хеш `Settings.Secure.ANDROID_ID`                               |
| `%APPDATA%\VPN`                  | `context.filesDir` (путь передаётся в Go при инициализации)    |

## Правила для Go-кода

- `pkg/models`, `pkg/subs`, `pkg/warp`, `pkg/singbox/config.go`, `pkg/storage`, `pkg/pinger`
  обязаны собираться под `GOOS=android` и `GOOS=linux`. Windows-специфику — только в файлах
  `*_windows.go` или под `//go:build windows`.
- **Windows-only код** — только в `*_windows.go` (фаза 1 закрыта): `procmon` целиком, запуск
  `sing-box.exe`/`taskkill` (`singbox/controller_windows.go`), `NewController()`/`NewStorage()` с `%APPDATA%\VPN`,
  HWID из реестра. Портируемые конструкторы: `singbox.NewControllerWithDir`, `storage.NewStorageWithDir`.
  Платформа конфига: `ConfigBuilder.SetPlatform(singbox.PlatformAndroid)`.
- Пути не хардкодить (`os.Getenv("APPDATA")`) — принимать каталог параметром (`NewStorageWithDir` уже есть).
- **Безопасность clash_api**: на Android любое приложение может стучаться на `127.0.0.1:9090`.
  Константа `ClashSecret` захардкожена в `config.go` — для Android генерировать случайный секрет
  на каждый запуск или использовать command server libbox вместо clash_api.
- Экспортируемый API `mobile/` — только типы, которые понимает gomobile: string, []byte, int/int64,
  bool, error, структуры с такими полями и интерфейсы-колбэки. Сложные данные — JSON-строкой.
- Тесты, которые ходят в сеть (`pkg/pinger/icmp_test.go`), помечать `testing.Short()`-скипом.

## Правила для Android-кода

- Kotlin, Jetpack Compose, Material 3, Gradle Kotlin DSL + version catalog (`gradle/libs.versions.toml`).
- minSdk 26, targetSdk — последний стабильный. ABI: `arm64-v8a`, `armeabi-v7a`, `x86_64` (splits).
- VPN-сервис работает в отдельном процессе (`android:process=":vpn"`), UI общается через
  Binder/AIDL или command client libbox. Не держать ссылки на Activity в сервисе.
- Foreground service type: `specialUse` / `systemExempted` для VPN — проверять требования текущего targetSdk.
- Никаких Google Play Services/Firebase/аналитики — проект должен собираться для F-Droid.
- Не логировать ключи, UUID, пароли и URL подписок; в UI — режим приватности, как на desktop.

## Команды

```bash
# Go: проверки общих пакетов (после фикса controller.go)
go vet ./pkg/... && go test -short ./pkg/...
GOOS=android GOARCH=arm64 go build ./pkg/... ./mobile/...

# Сборка AAR (нужны Android SDK + NDK, gomobile)
go install golang.org/x/mobile/cmd/gomobile@latest && gomobile init
make android-aar            # → android/libs/libvibe.aar (скрипт: scripts/build-aar.sh)

# Android
cd android && ./gradlew assembleDebug        # debug APK
cd android && ./gradlew lint testDebugUnitTest
cd android && ./gradlew installDebug         # на подключённое устройство / эмулятор

# Desktop (как в upstream, только Windows)
wails dev / wails build
```

## Синхронизация с upstream

```bash
git remote add upstream https://github.com/zalupacode228/vibe-vpn.git
git fetch upstream && git merge upstream/main
```
Изменения в общих `pkg/` делать минимальными и по возможности предлагать в upstream PR —
так форк проще держать в синхроне.

## Лицензии

- Исходники vibe-vpn — MIT: сохранять `LICENSE` и копирайт «VibeVPN Contributors».
- sing-box / sing-box-lx — GPLv3-or-later. Desktop запускает ядро отдельным процессом, а Android
  линкует libbox в APK → **распространяемый APK должен соответствовать GPLv3** (открытые исходники
  всей сборки). MIT-код совместим с GPLv3. Перед первым релизом — проверить и оформить `android/LICENSE`/NOTICE.
- Сменить `applicationId` и отображаемое имя, чтобы не путать с оригинальным проектом.

## Плагины Claude Code и когда их использовать

- **gopls-lsp** — диагностика Go в `pkg/` и `mobile/`. После правок Go проверяй, что LSP чист.
- **kotlin-lsp / KotlinSense** — диагностика Kotlin. Перед написанием Compose/Kotlin-кода загружай
  скилл `kotlinsense:kotlin-android-patterns`; при ошибках сборки — `kotlinsense:kotlin-diagnostics`.
  Если оба LSP дают дубли диагностик — оставить один.
- **Oh My Android** (только macOS) — после изменения экрана проверяй его скиллом
  `oh-my-android:android-ui-check`: тёмная тема, крупный шрифт, RU/EN, logcat.
- **code-review** — `/code-review` на каждый PR перед мерджем.
- **github** — issues, PR, статусы GitHub Actions.
- **securitymaxxing** — при работе с VpnService, хранением ключей, clash_api/локальными портами,
  загрузкой подписок по URL загружай `securitymaxxing:secure-coding`. Перед релизом —
  `/securitymaxxing:ship-check`, на PR с чувствительными изменениями — `/securitymaxxing:diff`,
  при обновлении зависимостей (Go-модули, Gradle, sing-box-lx) — `/securitymaxxing:deps`.

## Как работать в этом репозитории

- Перед правкой фичи — найди её реализацию в `app.go` (методы `App.*`) и `frontend/src/main.js`:
  это спецификация поведения. Android-версия должна вести себя так же, если нет причины для отличия.
- Маленькие коммиты, Conventional Commits (`feat(android): ...`, `fix(core): ...`).
- Любое изменение `pkg/singbox/config.go` — с тестом в `config_test.go` и проверкой
  `sing-box check -c` на сгенерированном конфиге.
- План работ и статус фаз — в документе «План: VibeVPN для Android».
