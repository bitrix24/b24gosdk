# Bitrix24 Go SDK (b24gosdk)

SDK для работы с Bitrix24 REST API на Go. Поддерживает вебхуки, OAuth и сценарии разработки приложений.

## Установка

SDK доступен как пакет:

```go
import b24 "github.com/bitrix24/b24gosdk"
```

## Быстрый старт (вебхук)

```go
client := b24.NewClient(webhookURL)
res, err := client.Core().Call(ctx, "crm.deal.add", map[string]any{
	"fields": map[string]any{"TITLE": "New Deal"},
})
```

Любой метод REST вызывается по имени — обёрток на каждый метод нет намеренно,
поэтому метод, выпущенный Битрикс24 сегодня, доступен сегодня же.

## OAuth (приложения)

Если приложение открывается внутри Битрикс24, токены приходят вместе с
POST-данными страницы — смотрите раздел
[Приложение в интерфейсе Битрикс24](#приложение-в-интерфейсе-битрикс24), это
самый короткий путь.

Полный протокол нужен, когда пользователь работает во внешнем сервисе и тот
получает доступ к порталу. Сначала пользователя отправляют на страницу
авторизации портала, оттуда он возвращается с кодом (`code`), который живёт
30 секунд и обменивается на пару токенов:

```go
import (
	"github.com/bitrix24/b24gosdk"
	"github.com/bitrix24/b24gosdk/oauth"
)

oauthClient := oauth.NewClient(clientID, clientSecret)

// 1. Отправить пользователя на страницу авторизации его портала.
url := oauthClient.AuthorizeURL("portal.bitrix24.com", state, redirectURI)

// 2. Обменять полученный code на токены.
resp, err := oauthClient.ExchangeCode(ctx, code)
client := b24gosdk.NewOAuthClient(resp.ClientEndpoint, resp.AccessToken)
```

Сохраните `resp.RefreshToken` — без него доступ придётся получать заново.

### Автоматическое продление токенов

Access-токен живёт около часа. Чтобы SDK продлевал его сам, передайте
`WithTokenRefresher`. Готовая реализация — `oauth.NewRefresher`: она хранит
актуальный refresh-токен (сервер авторизации выдаёт новую пару при каждом
продлении) и отдаёт новую пару в колбэк, где её нужно сохранить.

```go
refresher := oauth.NewRefresher(oauthClient, savedRefreshToken, func(t oauth.TokenResponse) {
	// Сохранить новую пару: после перезапуска работа продолжится с неё.
	storeTokens(t.AccessToken, t.RefreshToken)
})

client := b24gosdk.NewOAuthClient(clientEndpoint, savedAccessToken,
	b24gosdk.WithTokenRefresher(refresher.Refresh))
```

Дальше вызовы делаются как обычно: если портал ответит `expired_token`, SDK
один раз продлит токен и повторит запрос. Продление по таймеру не выполняется —
сервер авторизации дёргается только когда токен действительно истёк. Если
несколько запросов истекли одновременно, продление будет одно на всех.

Продлить вручную тоже можно:

```go
resp, err := oauthClient.RefreshToken(ctx, refreshToken)
client.SetAccessToken(resp.AccessToken)
```

## Структура SDK

- `Client` — точка входа.
- `Core()` — универсальный вызов любого метода REST: `Call`, `CallJSON`,
  `CallMultipart`.

## Универсальный вызов

Имя метода — строка, поэтому доступен весь REST, а не подмножество, которое
успели обернуть:

```go
res, err := client.Core().CallJSON(ctx, "crm.deal.list", params)
```

Для загрузки файлов:

```go
res, err := client.Core().CallMultipart(ctx, "bizproc.workflow.template.add", params, files)
```

### Списки и постраничный вывод

`CallJSON` возвращает только `result`. Если нужны служебные поля ответа —
`Call`: в `Total` приходит общее число записей, в `Next` — смещение следующей
страницы (`nil`, когда данные закончились).

```go
res, err := client.Core().Call(ctx, "crm.deal.list", map[string]any{"start": 0})
if err != nil {
	return err
}
// res.Result — данные, res.Total — сколько всего, res.Next — следующий start.
for res.Next != nil {
	res, err = client.Core().Call(ctx, "crm.deal.list", map[string]any{"start": *res.Next})
	if err != nil {
		return err
	}
}
```

### Разбор ответа

Ответ — сырой JSON, поэтому его разбирает вызывающий. Четыре вещи в API повторялись
в примерах достаточно часто, чтобы попасть в SDK.

**Идентификаторы приходят то числом, то строкой** — иногда в рамках одного
сценария: `disk.*` отдаёт `"ID": 6687`, `tasks.*` — `"id": "3711"`. Поле типа
`b24.ID` разбирает оба варианта, а обратно сериализуется числом:

```go
var task struct {
	ID    b24.ID `json:"id"`
	Title string `json:"title"`
}
err := json.Unmarshal(res.Result, &task)
```

**Многие методы заворачивают ответ в объект с одним ключом** — `{"task": {…}}`,
`{"products": […]}`. `Unwrap` снимает обёртку, не заводя структуру ради одного
поля:

```go
raw, ok := b24.Unwrap(res.Result, "task")
```

Ключи сравниваются точно. Если портал переименовал поле (в `select` уходит
`UF_TASK_WEBDAV_FILES`, в ответе — `ufTaskWebdavFiles`), поможет `UnwrapFold`
(игнорирует регистр и подчёркивания) или `Keys` — посмотреть, что реально пришло.

**Пустое поле** приходит как `null`, `""`, `false`, `[]` или `{}` — в зависимости
от метода и типа поля. `b24.IsEmpty(raw)` покрывает все пять; числовой `0`
пустым не считается.

### Телефоны и почта (`crm_multifield`)

CRM хранит их списком строк, и набор ключей в строке решает, что произойдёт.
Строки, которые вы не упомянули, остаются как были, поэтому удаление должно быть
явным:

```go
"PHONE": []map[string]any{
	b24.MultifieldAdd("+7 900 000-00-00", "MOBILE"), // без ID — добавляет
	b24.MultifieldSet(rowID, "+7 900 111-11-11"),    // по ID — меняет
	b24.MultifieldDelete(rowID),                     // по ID — удаляет
}
```

Строка без `ID` всегда **добавляет**: повторно отправленный существующий телефон
без его `ID` создаст дубль, а не обновит запись.

## События установки/удаления приложения

Битрикс24 присылает события POST-запросом в формате `application/x-www-form-urlencoded`.
Разбор — прямо из `*http.Request`:

```go
func handler(w http.ResponseWriter, r *http.Request) {
	evt, err := b24gosdk.ParseOnAppInstallRequest(r)
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	// Сохранить для дальнейшей работы: access_token, refresh_token,
	// client_endpoint, member_id и application_token.
}
```

Для удаления — `ParseOnAppUninstallRequest`. Если payload уже сохранён как JSON,
есть `ParseOnAppInstall` / `ParseOnAppUninstall`.

Входящие события нужно проверять по `application_token`, сохранённому при установке:

```go
if !evt.Auth.VerifyApplicationToken(savedToken) {
	http.Error(w, "forbidden", http.StatusForbidden)
	return
}
```

## Приложение в интерфейсе Битрикс24

При открытии страницы приложения (и на странице установки) Битрикс24 передаёт
авторизационные данные POST-запросом:

```go
req, err := b24gosdk.ParseAppRequest(r)
if err != nil {
	http.Error(w, "bad request", http.StatusBadRequest)
	return
}
client, err := b24gosdk.NewClientFromAppRequest(req)
```

`req.AuthID` — access-токен, `req.RefreshID` — refresh-токен; чтобы работать с REST
дольше часа, сохраните оба.

## installFinish

`installFinish` вызывается со страницы установки приложения через фронтенд (BX24 JS). В SDK доступен метод:

```go
_, err := client.App().InstallFinish(ctx, nil)
```

Используйте его только если сценарий действительно требует серверного вызова. В стандартных сценариях метод вызывается во фронтенде.

## Ошибки

Ошибки, о которых сообщил портал, возвращаются как `*APIError` — с кодом,
описанием и HTTP-статусом:

```go
var apiErr *b24gosdk.APIError
if errors.As(err, &apiErr) && apiErr.Code == "expired_token" {
	// ...
}
```

Превышение лимита запросов (`QUERY_LIMIT_EXCEEDED`) SDK обрабатывает сам:
повторяет запрос с нарастающей паузой. Ошибки сервера авторизации приходят
как `*oauth.Error`.

## Новые методы REST

Ничего добавлять не нужно. Метод вызывается по имени, поэтому новый метод
Битрикс24 доступен сразу, без обновления SDK:

```go
res, err := client.Core().Call(ctx, "crm.newmethod.add", params)
```

Точные имена методов и их параметры — в
[официальной документации REST](https://apidocs.bitrix24.ru/).

Правила разработки — в [CONTRIBUTING.md](CONTRIBUTING.md).

## Лицензия

MIT, смотрите [LICENSE](LICENSE).
