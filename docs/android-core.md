# Ядро для Android: libbox из sing-box-lx

Исследовано по `Leadaxe/sing-box-lx@v1.14.4-lx.33` (та же версия, что у desktop-ядра) и `Leadaxe/LxBox`.

## Как собирает upstream

`cmd/internal/build_libbox/main.go`:

- Использует **форк gomobile `github.com/sagernet/gomobile` v0.1.12**, а не `golang.org/x/mobile`.
  Сгенерированный код импортирует пакеты этого форка, поэтому и мы берём его (pin через `tool` в `go.mod`).
- `gomobile bind -target android -androidapi 24 -javapkg=io.nekohasekai -libname=box ./experimental/libbox`
  (+ отдельный legacy-AAR на API 21 без `with_naive_outbound`).
- Флаги: `-trimpath -buildvcs=false -ldflags "-X .../constant.Version=<tag> -X runtime.godebugDefault=multipathtcp=0,tlssha1=1 -checklinkname=0 -s -w -buildid="`.
  `-checklinkname=0` и теги `badlinkname,tfogo_checklinkname0` обязательны: ядро использует `//go:linkname`
  на внутренности рантайма, без них линковка падает на Go ≥ 1.23.
- Теги AAR: `with_gvisor,with_quic,with_wireguard,with_utls,with_naive_outbound,badlinkname,tfogo_checklinkname0,`
  `with_xhttp,with_awg,with_lx_command,with_lx_chain,with_lx_idle_suspend,with_openvpn,with_openconnect,`
  `with_trusttunnel,with_tailscale,ts_omit_*`.
- **`with_clash_api` в AAR намеренно не включён**: LxBox управляет ядром через нативный `CommandClient`.
  Конфиг с `experimental.clash_api` в такой сборке падает с «clash api is not included in this build».
- `with_naive_outbound` тянет cronet (нативная либа, +десятки МБ) — нам не нужен.
- NDK: закреплён `28.0.13004108` (иначе warning о воспроизводимости). Java: скрипт проверяет `openjdk 17`;
  сам gomobile зовёт `javac -source 1.8 -target 1.8`, что работает и на более новых JDK (с предупреждением).

LxBox ядро сам не собирает: `scripts/fetch-libbox.sh` скачивает готовый `libbox.aar` из релизов sing-box-lx
(с проверкой SHA256), minSdk приложения 24. Нам готовый AAR не подходит: нужен **один** `gomobile bind`
для `libbox` + нашего `mobile/`, иначе в процессе два Go-рантайма.

## Наша сборка (`scripts/build-aar.sh`)

- Минимальный API Android: **26** (`-androidapi 26`, совпадает с minSdk приложения; libbox требует ≥ 21/24).
- Теги: `with_gvisor,with_quic,with_wireguard,with_utls,with_awg,with_xhttp,badlinkname,tfogo_checklinkname0`.
  Без `with_clash_api` (на Android он не нужен, libbox его не требует), без tailscale/openvpn/openconnect/naive —
  они есть в desktop-сборке, но раздувают APK. Добавлять только по явной необходимости.
- `-javapkg=io.github.mlovo.vibevpn.core` → классы `io.github.mlovo.vibevpn.core.libbox.*` и `...core.mobile.*`.

## Статистика без clash_api: command server/client libbox

Для `Platform=android` генератор не включает `experimental.clash_api` вообще. Вместо REST на `127.0.0.1:9090`
используется gRPC command server libbox:

- `Libbox.setup(SetupOptions)` один раз на процесс: `BasePath`/`WorkingPath`/`TempPath` = каталоги приложения,
  `CommandServerListenPort = 0` → сервер слушает **unix-сокет `BasePath/command.sock`** (каталог приватен для
  приложения), плюс `CommandServerSecret` — случайный на запуск. Никакого TCP-порта.
- `VpnService` (процесс `:vpn`): `NewCommandServer(handler, platformInterface)` → `start()` →
  `startOrReloadService(configJSON, OverrideOptions)`; `closeService()` / `close()` при остановке.
  `PlatformInterface.openTun(TunOptions)` возвращает fd из `VpnService.Builder.establish()`.
- UI: `NewCommandClient(handler, CommandClientOptions)`; `options.addCommand(...)`, затем `connect()`:
  - **трафик/скорость** — `CommandStatus` + `StatusInterval` (нс) → `handler.writeStatus(StatusMessage)`:
    `Uplink`, `Downlink`, `UplinkTotal`, `DownlinkTotal`, `ConnectionsIn/Out`, `Memory`;
  - **соединения** — `CommandConnections` → `handler.writeConnectionEvents(ConnectionEvents)`;
    закрыть — `closeConnection(id)` / `closeConnections()`;
  - **журнал ядра** — `CommandLog` → `handler.writeLogs(LogIterator)`, `clearLogs()`; уровень — `setDefaultLogLevel`;
  - группы/выбор узла — `CommandGroup`, `selectOutbound(group, tag)`, `urlTest(tag)` (нам пока не нужно).

## Известные ограничения

- В процессе один `Libbox.setup`: пинг через ядро (`urlTest`) и основной туннель делят один command server.
- Обновление sing-box-lx: менять версию в `replace` в `go.mod` и проверять `/securitymaxxing:deps`.
