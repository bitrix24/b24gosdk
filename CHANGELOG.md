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
