# Bitrix24 Go SDK (b24gosdk)

[![CI](https://github.com/bitrix24/b24gosdk/actions/workflows/ci.yml/badge.svg)](https://github.com/bitrix24/b24gosdk/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/bitrix24/b24gosdk.svg)](https://pkg.go.dev/github.com/bitrix24/b24gosdk)

SDK для работы с Bitrix24 REST API на Go. Поддерживает вебхуки, OAuth и сценарии разработки приложений.

Требуется Go 1.21+. Внешних зависимостей нет.

## Установка

```bash
go get github.com/bitrix24/b24gosdk
```

```go
import b24 "github.com/bitrix24/b24gosdk"
```

Справочник API — на [pkg.go.dev](https://pkg.go.dev/github.com/bitrix24/b24gosdk).

**Пишете интеграцию с ИИ-агентом?** Дайте ему [`llms.txt`](llms.txt) — это точка
входа, написанная именно для него: чего в этом SDK нет (имён методов REST — их
нельзя выдумывать), семь вещей, которые агент делает не так именно с этим SDK, и
ловушки, которые стоят данных, а не ошибки.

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

Параметры — это `map[string]any`, а у него есть короткое имя `b24.Params`.
Параметры Битрикс24 вложенные, и каждый уровень вложенности — ещё одна карта
целиком; в литерале на три уровня разница заметна:

```go
params := b24.Params{
	"fields": b24.Params{
		"TITLE":          "Сделка",
		"UF_CRM_ADDRESS": b24.Params{"ADDRESS_1": "…", "CITY": "…"},
	},
}
```

Это **псевдоним**, а не отдельный тип: `b24.Params` и `map[string]any` — одно и
то же, их можно смешивать в одном литерале, и код, который про `Params` не знает,
работает без изменений.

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

**Одно и то же поле приходит разной формой**, и какой именно — зависит от
**данных**, а не от метода. Свойство товара с одним значением приезжает
объектом, с несколькими — массивом тех же объектов. Фиксированная цель
декодирования будет неверна ровно в половине случаев, поэтому форму сначала
спрашивают:

```go
switch b24.Result(raw).Kind() {
case b24.KindArray:
	err = json.Unmarshal(raw, &values)
case b24.KindObject:
	var one value
	err = json.Unmarshal(raw, &one)
	values = []value{one}
case b24.KindNull:
	values = nil
default:
	err = fmt.Errorf("неожиданная форма: %v", b24.Result(raw).Kind())
}
```

`IsEmpty` отвечает «есть ли тут что-нибудь», `Kind` — «что именно»: получивший
`null` не имеет значения, а получивший `""` держит скаляр, в который поле
переклассифицировали. Формы: `KindNull`, `KindBool`, `KindNumber`, `KindString`,
`KindArray`, `KindObject`, `KindInvalid`.

Форма читается по ведущему токену и **не валидируется** — валидатор это
следующий `Unmarshal`, он сообщит о битом JSON с позицией.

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
### Обход списка

`Pages` ведёт постраничный обход сам — отправляет `start` и возвращает `next`,
пока сервер их отдаёт:

```go
p, err := client.Core().Pages("crm.deal.list", map[string]any{
	"select": []any{"ID", "TITLE"},
})
if err != nil {
	return err
}
for p.Next(ctx) {
	for _, row := range p.Rows() {
		var d Deal
		if err := json.Unmarshal(row, &d); err != nil {
			return err
		}
	}
}
return p.Err()   // ПРОВЕРЯТЬ ВСЕГДА
```

`Next` возвращает `false` и в конце списка, и при ошибке, поэтому оборвавшийся
обход выглядит как завершившийся — `Err()` после цикла отличает одно от другого.

**Для больших выгрузок — `Scan`.** Постраничный обход заставляет сервер
отсчитывать все пропущенные строки, поэтому последние страницы длинного списка
идут всё медленнее. `Scan` идёт по идентификатору: `start=-1` (отключает подсчёт),
сортировка по id и фильтр по последнему увиденному — каждая страница стоит
одинаково:

```go
p, err := client.Core().Scan("crm.deal.list", nil)
```

Семейства с нестандартной формой ответа (`crm.item.*` — строки в `items` и
строчный `id`, `tasks.task.*` — возвращает `id`, но сортирует по `ID`,
`catalog.product.*`, `user`/`department` — верхнеуровневые `SORT`/`ORDER`)
известны SDK и работают без настройки. Для остальных есть `WithRowPath`,
`WithIDField`, `WithCursorParam`.

Если метод игнорирует курсор, обход не зацикливается: он останавливается с
`ErrCursorStalled` вместо того, чтобы бесконечно запрашивать одну и ту же
страницу за счёт лимитов портала.

**С конца — `WithDescending`.** Не переворачивайте `Scan` вручную: у убывающего
обхода **две** половины. `Scan` листает по id, сортируя по нему и фильтруя по
последнему увиденному; по возрастанию это `order ASC` + `filter >id`. Развернув
только сортировку, получите `order DESC` + `filter >id` — запрос строк **выше**
самой свежей из уже увиденных, которых нет. Обход получит пустую вторую
страницу, остановится и отрапортует о полной выгрузке, в которой лежит только
первая страница. Опция разворачивает обе половины.

**Ограничить одну страницу — `WithCallOptions(WithTimeout(...))`.** Обход берёт
один `ctx` на весь цикл, поэтому иначе выбор такой: дедлайн на всю выгрузку —
и тогда скан на 200 страниц обязан заранее угадать свою длительность — либо
никакого ограничения на зависшую страницу.

```go
p, err := client.Core().Scan("crm.deal.list", nil,
	b24.WithDescending(),                              // свежие первыми
	b24.WithCallOptions(b24.WithTimeout(30*time.Second)), // не дольше 30 с на страницу
)
```

`WithTimeout` ограничивает всё, что SDK делает ради одного вызова: попытку,
паузы между повторами и продление токена. С дедлайном вызывающего складывается,
побеждает более ранний. Обход остаётся идемпотентным при любых опциях —
`WithIdempotent` применяется первым и отнять его нельзя.

## Batch — до 50 вызовов одним запросом

Батч тратит **один** токен лимита вместо одного на команду, поэтому пятьдесят
созданий — это один запрос, а не пятьдесят.

```go
b := b24.NewBatch()
idUser, _ := b.Add("user.current", nil)
b.AddAs("deals", "crm.deal.list", map[string]any{"filter": map[string]any{">ID": 5}})

res, err := client.Core().CallBatch(ctx, b)
if err != nil {
	// Часть команд могла выполниться — см. ниже.
}
raw, err := res.Get(idUser)
```

Команды выполняются **в порядке добавления**, как бы они ни назывались, — на
этом и держится цепочка ниже.

`Get` отдаёт сырой результат команды. Служебные `next`/`total` внутрь него
**не попадают**: сервер выносит их в отдельные секции ответа, и SDK кладёт их в
`res.Next[id]` / `res.Total[id]`. Признак «есть ещё страница» — это **наличие
ключа**, а не значение: `next:0` — законное первое смещение, и сравнение с нулём
молча обрезало бы выдачу.

```go
if next, more := res.Next[idDeals]; more {
	// у этой команды есть ещё страницы, начиная со смещения next
}
```

### Цепочки: результат одной команды в параметрах другой

`Ref` строит подстановку `$result[...]`, которую сервер разворачивает между
командами:

```go
b := b24.NewBatch()
b.Halt = true                       // для цепочки — обязательно, см. ниже
b.AddAs("c", "crm.contact.add", map[string]any{"fields": map[string]any{"NAME": "Анна"}})

ref, _ := b24.Ref("c")              // без сегментов: результат crm.contact.add — сам ID
b.AddAs("note", "crm.timeline.comment.add", map[string]any{
	"fields": map[string]any{"ENTITY_ID": ref, "ENTITY_TYPE": "contact"},
})
```

**`Halt` для цепочки обязателен.** Если команда-источник упала, её `$result`
не становится ошибкой — сервер подставляет неразрешённый текст **как обычное
значение**, и следующая команда выполняется с испорченным параметром. `Halt`
останавливает цепочку вместо этого.

### Много независимых команд

`CallBatch` не делит батч: длиннее 50 — вернёт `ErrBatchLengthExceeded`, потому
что сервер ответил бы на такой батч тем, что выглядит как частичный успех.
Для независимых команд есть `CallBatchChunked` — он режет по 50 и склеивает
результаты:

```go
b := b24.NewBatch()
for _, c := range contacts {
	b.Add("crm.contact.add", map[string]any{"fields": c})
}
res, err := client.Core().CallBatchChunked(ctx, b)
```

Цепочку так делить **нельзя**: `$result` не переживает границу чанка — это
отдельные запросы с отдельными пространствами результатов.

### Ошибка батча — частичная

Сервер отвечает HTTP 200 и кладёт неудачи команд в `result_error`, поэтому
`err != nil` **не значит**, что не выполнилось ничего. Результат возвращается
вместе с ошибкой, и его нельзя выбрасывать: повторный прогон всего батча
переисполнил бы уже закоммиченные команды.

```go
res, err := client.Core().CallBatch(ctx, b)
var be *b24.BatchError
if errors.As(err, &be) {
	// be.Failed — что упало; res — всё, что прошло.
	// Пересобрать батч из be.Failed и повторить только его.
}
```

`res.Executed(id)` отличает «команда выполнилась и упала» от «не выполнялась,
потому что `Halt` остановил батч раньше».

## Тестирование интеграции без портала

Пакет `b24test` поднимает фейковый портал и собирает фикстуры в том виде, в
каком байты приходят с настоящего:

```go
import "github.com/bitrix24/b24gosdk/b24test"

func TestMyIntegration(t *testing.T) {
	p := b24test.NewPortal(t)
	p.On("crm.deal.get", b24test.Result(map[string]any{"ID": "42", "TITLE": "Сделка"}))

	title, err := findDealTitle(ctx, p.Client(), 42)   // код вашей интеграции
	// ...
	if p.CallsTo("crm.deal.get")[0].Params["id"] != float64(42) {
		t.Error("ушёл не тот id")
	}
}
```

Почему фикстуры, а не мок клиента: ломается обычно **провод**, а не логика.
Идентификатор приходит строкой, список спрятан под ключом, ошибка лимита
приезжает с HTTP 503 и телом, в батче одна команда упала внутри HTTP 200. Мок
воспроизводит ваши предположения, фикстура — то, что реально шлёт портал; запрос
при этом идёт через тот же разбор, ретраи и классификацию ошибок, что и в бою.

Есть: `Result`, `ListResult`, `WrappedListResult`, `BatchResult`, `ErrorBody`,
`InstallForm`, `UninstallForm`, `AppPageForm`. `Portal.OnError` сам подставляет
статус, который портал использует для этого кода (`StatusFor`), — на 200
проверить обработку `QUERY_LIMIT_EXCEEDED` невозможно.

Значения в фикстурах — подставные, из примеров документации: фикстуры попадают
в репозиторий, и настоящий токен в них означал бы утёкший доступ.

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

## REST API 3.0

Чтобы вызывать методы [REST 3.0](https://apidocs.bitrix24.ru/api-reference/rest-v3.html),
достаточно передать адрес новой версии — с сегментом `/rest/api/` вместо
`/rest/`. Никакой опции для этого нет:

```go
// v1: https://portal.bitrix24.ru/rest/1/токен/
// v3: https://portal.bitrix24.ru/rest/api/1/токен/
client := b24.NewClient("https://portal.bitrix24.ru/rest/api/1/токен/")

res, err := client.Core().Call(ctx, "tasks.task.list", b24.Params{
	"select":     []string{"id", "title"},
	"filter":     [][]any{{"id", ">", 500}},
	"pagination": b24.Params{"limit": 20, "page": 1},
})
```

Версия выводится из адреса, а не задаётся отдельно, потому что адрес её и так
задаёт: без `/api/` портал выполнит метод старой версии или ответит «метод не
найден». Второй источник истины можно было бы рассогласовать с первым — сказать
«версия 3» и забыть `/api/` в адресе, — и тогда каждый вызов уходил бы в v1, а
разбирался бы по правилам v3.

Для приложения адрес v3 — `https://portal.bitrix24.ru/rest/api/`, токен
по-прежнему уходит в теле запроса.

### Что на v3 работает

Проверено на живом портале (Битрикс24 облачный, август 2026):

- **`Call`, `CallJSON`** — да. Конверт успешного ответа у v3 тот же, что у v1,
  поэтому `CallResult`, `Result`, `Kind`, `Unwrap`, `UnwrapFold`, `IsEmpty`, `ID`
  работают без изменений.
- **Коды ошибок** — да: `errors.Is`, `CodeOf` и sentinel-ошибки заполняются из
  вложенного формата v3 (см. ниже).
- **Повторы и `WithIdempotent`** — да, логика та же. Ошибки инфраструктуры (в том
  числе `QUERY_LIMIT_EXCEEDED`) на адресе v3 приходят в **плоском** формате v1,
  и SDK разбирает оба.
- **`WithTimeout`, `WithHTTPClient`, `WithRetry`** — да, это транспорт, версии
  не касается.

### Что на v3 не работает

- **`Pages` и `Scan`** — `ErrV3WalkUnsupported`. У v3 нет курсора: `start`
  игнорируется, `next` и `total` в ответе отсутствуют, страница задаётся
  параметром `pagination` (`page`, `limit`, `offset`). Обход не «портится», а
  **отказывается стартовать** намеренно: на живом портале `Pages` по
  `tasks.task.list` прочитал первую страницу, не увидел `next` и отчитался о
  завершённом обходе с `Err() == nil` — 2 строки из 423. Частичная выгрузка,
  выглядящая как полная, хуже ошибки. Листайте `Call`-ом:

  ```go
  for page := 1; ; page++ {
  	res, err := client.Core().Call(ctx, "tasks.task.list", b24.Params{
  		"select":     []string{"id"},
  		"pagination": b24.Params{"limit": 50, "page": page},
  	}, b24.WithIdempotent())
  	if err != nil {
  		return err
  	}
  	items, _ := b24.Unwrap(res.Result, "items")
  	// пусто — страницы кончились
  }
  ```

- **`Batch`, `CallBatch`, `CallBatchChunked`, `Ref`, `Halt`** —
  `ErrV3BatchUnsupported`. Метод `batch` у v3 есть, но это другой протокол:
  команды кладутся в **корень** тела как `{"method": …, "query": {…}}`, ответ —
  **массив** в порядке отправки (ключи команд отбрасываются), а первая упавшая
  команда обрывает весь запрос вместо `result_error`. Пока SDK не говорит на этом
  формате, вызывайте его напрямую:

  ```go
  res, err := client.Core().Call(ctx, "batch", b24.Params{
  	"cnt": b24.Params{"method": "humanresources.employee.count", "query": b24.Params{}},
  	"tsk": b24.Params{"method": "tasks.task.list", "query": b24.Params{"select": []string{"id"}}},
  })
  // res.Result = [{"total":19},{"items":[{"id":25}]}] — позиционно
  ```

- **`CallMultipart`** — не проверялось. v3 заявляет только JSON-тело.
- **OAuth-авторизация на v3** — не проверялась: прогон шёл на вебхуке. Токен
  уходит в теле, как и на v1, так что работать должно, но замера нет.

### Список методов v3 — мимо SDK

Портал отдаёт его сам, методом `documentation`, в формате OpenAPI. Но **через SDK
его брать нельзя**: этот метод отвечает самим документом, без конверта
`{"result": …}`, поэтому `Call` вернёт `Result == nil` и **никакой ошибки** —
запрос успешен, а данных нет.

Берите его обычным HTTP-запросом:

```go
resp, err := http.Get(webhookURL + "documentation") // адрес v3, GET, без параметров
```

На проверявшемся портале в документе 177 методов, из них 25 доступны и по GET.

## Ошибки

Ошибки, о которых сообщил портал, возвращаются как `*APIError` — с кодом,
описанием и HTTP-статусом:

```go
var apiErr *b24gosdk.APIError
if errors.As(err, &apiErr) && apiErr.Code == "expired_token" {
	// ...
}
```

Ошибки сервера авторизации приходят как `*oauth.Error`.

### Коды ошибок сравнивайте через `errors.Is`, а не строкой

Опечатка в строковом литерале компилируется, запускается и молча уводит
выполнение не в ту ветку:

```go
if errors.Is(err, b24.ErrMethodNotFound) { … }
if errors.Is(err, b24.ErrAccessDenied) { … }
if errors.Is(err, b24.Code("CREATE_DYNAMIC_TYPE_RESTRICTED")) { … } // любой код
```

Сравнение **регистронезависимо** (портал шлёт `QUERY_LIMIT_EXCEEDED` в верхнем
регистре, а `expired_token` — в нижнем) и **только по коду**: `OVERLOAD_LIMIT` и
`QUERY_LIMIT_EXCEEDED` оба приезжают с HTTP 503, поэтому проверка по статусу
спутала бы ручную блокировку с превышением лимита. Прочитать код обратно —
`b24.CodeOf(err)`.

Готовые sentinel-ошибки: `ErrQueryLimitExceeded`, `ErrOperationTimeLimit`,
`ErrExpiredToken`, `ErrInvalidToken`, `ErrInvalidGrant`, `ErrInsufficientScope`,
`ErrMethodNotFound`, `ErrAccessDenied`, `ErrPaymentRequired`. Константы `Code*`
называют те же коды, а `b24.Code(...)` покрывает всё остальное — портал
выпускает новые коды без предупреждения, поэтому набор намеренно открытый.

### Ошибки REST 3.0

У v3 другая форма ответа — код и текст лежат во вложенном объекте
(`{"error":{"code":…,"message":…}}`), а не плоско, — но снаружи это не видно:
`*APIError` заполняется из обеих форм, `errors.Is` и `CodeOf` работают как
прежде. Разбор идёт **по форме тела, а не по версии адреса**, потому что адрес v3
отвечает обеими: ошибки шлюза (в том числе `QUERY_LIMIT_EXCEEDED`, на котором
держатся повторы) приходят в плоском формате v1 и на v3.

Коды у версий разные, и **один** из них SDK сводит к старому — тот, у которого
на обеих версиях одно и то же значение:

```go
// на адресе v3 это true, код на проводе — BITRIX_REST_V3_EXCEPTION_METHODNOTFOUNDEXCEPTION
errors.Is(err, b24.ErrMethodNotFound)
```

Остальные не сводятся, и это не недоделка. `BITRIX_REST_V3_EXCEPTION_ACCESSDENIEDEXCEPTION`
похож на `ACCESS_DENIED`, но замер показал, что v3 отвечает им и на **неверный
токен вебхука**, где v1 отвечает `INVALID_CREDENTIALS`: один код v3 покрывает два
кода v1. Свести их — значит заставить ветку «права не те, авторизация в порядке»
срабатывать на протухшей авторизации. Поэтому для таких случаев — свои sentinel'ы
`ErrV3Validation`, `ErrV3EntityNotFound`, `ErrV3AccessDenied` и константы
`CodeV3*`; любой не перечисленный код по-прежнему берётся через `b24.Code(...)`.

Приставка `BITRIX_REST_V3_EXCEPTION_` **не универсальна** — не выводите код из
неё. Замер: `crm.deal.timeline.activity.email.list` на плохой `id` отвечает
`CRM_EMAIL_INVALID_REQUEST`, в конверте v3 и без всякой приставки.

`CodeOf` возвращает код **как он пришёл**, без перевода: он идёт в лог, и чужой
код там отправил бы читателя искать строку, которой портал не присылал.
Для ветвления — `errors.Is`, для лога — `CodeOf`.

У ошибок валидации v3 есть то, чего у v1 нет вовсе: список полей, из-за которых
запрос отклонён. Код и текст у всех таких ошибок одинаково общие, так что без
него неизвестно, что именно не так:

```go
var apiErr *b24.APIError
if errors.As(err, &apiErr) {
	for _, v := range apiErr.Validation {
		log.Printf("поле %s: %s", v.Field, v.Message)
		// поле id: Обязательное поле `id` не указано
	}
}
```

### Повторы: важно не «временная ли ошибка», а «выполнился ли запрос»

- **`QUERY_LIMIT_EXCEEDED`** (HTTP 503) — это лимитер отказал в вызове **до
  того**, как портал его выполнил. Повтор ничего не задвоит, поэтому SDK
  повторяет такой запрос всегда, каким бы ни был метод.
- **Сетевой сбой, таймаут, нечитаемое тело, 5xx без кода ошибки** —
  **неоднозначны**: запрос мог дойти до портала и выполниться. По умолчанию они
  **не повторяются**, потому что повтор `crm.deal.add` создал бы вторую сделку.
- Если вызов безопасно повторять — скажите об этом явно:

```go
res, err := client.Core().Call(ctx, "crm.deal.get",
	map[string]any{"id": 42}, b24.WithIdempotent())
```

Ставьте `WithIdempotent` на чтения (`*.get`, `*.list`, `*.fields`) и на записи,
проставляющие фиксированные значения. **Не ставьте** на `*.add` и на обновление,
где новое значение вычисляется из старого.

SDK не угадывает: имя метода — строка, и по ней нельзя понять, идемпотентен ли
вызов. `Pages`/`Scan` повторяют страницу сами — обход списка это чтение. Батч не
повторяется никогда: в нём могут быть уже закоммиченные команды.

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
