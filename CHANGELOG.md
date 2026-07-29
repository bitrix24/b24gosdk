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

### Known issues

- Ретрай при `QUERY_LIMIT_EXCEEDED` не срабатывает против реального портала:
  код ошибки не разбирается из не-2xx ответов
  (зафиксировано тестом `TestCallJSONRateLimit503NoRetry`, починка запланирована).
