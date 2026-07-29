# Changelog

Все значимые изменения проекта фиксируются в этом файле.

Формат — [Keep a Changelog](https://keepachangelog.com/ru/1.1.0/),
нумерация версий — [semver](https://semver.org/lang/ru/).

## [Unreleased]

### Added

- LICENSE (MIT).
- CI на GitHub Actions: сборка, `go vet`, проверка форматирования `gofmt`,
  тесты с детектором гонок (`go test -race`), проверка актуальности
  сгенерированного кода (`cmd/sdkgen`).
- `.gitignore`, `CHANGELOG.md`.
- Юнит-тесты текущего поведения (30 тестов, `httptest`, без сети):
  `internal/rest` (вызовы, ошибки, ретраи, multipart, сборка URL),
  ядро (подстановка `auth`, опции, nil-безопасность), `oauth`
  (обмен кода, продление, ошибки, `AuthorizeURL`), парсеры событий приложения.

- Разбор событий приложения из `*http.Request`: `ParseOnAppInstallRequest`,
  `ParseOnAppUninstallRequest` (формат выбирается по `Content-Type`) и
  `ParseOnAppInstallForm`, `ParseOnAppUninstallForm` для `url.Values`.
  Битрикс24 присылает события как `application/x-www-form-urlencoded`
  с ключами вида `auth[access_token]` — прежние JSON-парсеры на реальном
  событии не срабатывали.
- Токены в `AppAuth`: `AccessToken`, `RefreshToken`, `ExpiresIn`, `Scope`.
  Без них событие установки не давало главного — авторизационных данных.
- `AppAuth.VerifyApplicationToken` — сверка `application_token` входящего
  события с сохранённым при установке, сравнение константное по времени.
- `AppRequest`, `ParseAppRequest`, `ParseAppRequestForm`,
  `AppRequest.ClientEndpoint` и `NewClientFromAppRequest` — разбор POST-данных,
  которые Битрикс24 передаёт странице приложения, и создание клиента из них.
  Читается только тело запроса: токены не принимаются из query-строки.
  `DOMAIN` проверяется на то, что это host — подделанное значение не может
  превратиться в произвольный URL.

### Changed

- README: разделы про события установки и про приложение в интерфейсе
  переписаны под работающий способ разбора.

### Known issues

- Ретрай при `QUERY_LIMIT_EXCEEDED` не срабатывает против реального портала:
  код ошибки не разбирается из не-2xx ответов
  (зафиксировано тестом `TestCallJSONRateLimit503NoRetry`, починка запланирована).
