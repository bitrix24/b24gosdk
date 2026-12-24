[English](README.md)

# Bitrix24 Go SDK (b24gosdk)

[![CI](https://github.com/bitrix24/b24gosdk/actions/workflows/ci.yml/badge.svg)](https://github.com/bitrix24/b24gosdk/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/bitrix24/b24gosdk.svg)](https://pkg.go.dev/github.com/bitrix24/b24gosdk)

SDK для работы с Bitrix24 REST API на Go. Поддерживает вебхуки, OAuth и сценарии разработки приложений.

Требуется Go 1.21+. Внешних зависимостей нет.

## Установка

```bash
go mod init example.com/ваш/модуль   # если модуль уже есть — шаг пропускается
go get github.com/bitrix24/b24gosdk
```

```go
import b24 "github.com/bitrix24/b24gosdk"
```

`go get` работает только внутри модуля: снаружи он отвечает `go.mod file not
found in current directory or any parent directory` и ничего не ставит.

Справочник API — на [pkg.go.dev](https://pkg.go.dev/github.com/bitrix24/b24gosdk).

**Пишете интеграцию с ИИ-агентом?** Дайте ему [`llms.txt`](llms.txt) — это точка
входа с правилами работы с SDK, ссылками на документацию REST и примерами.

## Быстрый старт (вебхук)

```go
client := b24.NewClient(webhookURL)
res, err := client.Core().Call(ctx, "crm.deal.add", map[string]any{
	"fields": map[string]any{"TITLE": "New Deal"},
})
```

Через Core можно вызвать по имени любой метод REST, в том числе только что
выпущенный. Для отдельных вызовов есть [типизированные методы](#типизированные-методы).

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

## Типизированные методы

Передайте существующий `Core` в типизированный клиент. Так вызовы используют
те же настройки HTTP и авторизации.

| Пакет | Методы REST | Адрес |
| --- | --- | --- |
| `user` | `profile`, `user.current`, `user.get`, `user.admin`, `user.fields` | `/rest/` |
| `crm` | `crm.deal.get`, `crm.deal.list`, `crm.deal.add`, `crm.deal.update`, `crm.deal.delete`, `crm.deal.field.list` | `/rest/api/` |
| `crm` | `crm.contact.get`, `crm.contact.list`, `crm.contact.add`, `crm.contact.update`, `crm.contact.delete`, `crm.contact.field.list` | `/rest/api/` |
| `crm` | `crm.company.get`, `crm.company.list`, `crm.company.add`, `crm.company.update`, `crm.company.delete`, `crm.company.field.list` | `/rest/api/` |
| `crm` | `crm.lead.get`, `crm.lead.list`, `crm.lead.add`, `crm.lead.update`, `crm.lead.delete`, `crm.lead.field.list` | `/rest/api/` |
| `tasks` | `tasks.task.get`, `tasks.task.list`, `tasks.task.add`, `tasks.task.update`, `tasks.task.delete` | `/rest/api/` |

```go
import (
	b24 "github.com/bitrix24/b24gosdk"
	"github.com/bitrix24/b24gosdk/restv3"
	"github.com/bitrix24/b24gosdk/tasks"
)

// В адресе webhookV3 есть сегмент /rest/api/.
client := b24.NewClient(webhookV3)
rows, err := tasks.New(client.Core()).List(ctx, tasks.ListParams{
	Select:     []string{"id", "title"},
	Pagination: &restv3.Pagination{Page: 1, Limit: 20},
})
```

Поле `Raw` в данных пользователей, CRM и задач сохраняет поля ответа
за пределами Go-структуры, включая пользовательские поля и связанные объекты.
`user.Client.Get` возвращает `Next` и `Total`, если они есть в ответе сервера.
Для списков записей CRM и задач REST 3.0 используйте `Pagination`.
Методы CRM `field.list` возвращают все описания полей за один вызов
и не поддерживают пагинацию. Примеры адресов есть в разделе [REST API 3.0](#rest-api-30).

### Поиск лидов по началу названия города

В [примере](crm/lead_example_test.go) через `crm.LeadListParams` передаются
два условия в `restv3.Filter`. Первое ограничивает поиск тестовыми ID.
Второе, `[]any{"address.city", "like", "Бор%"}`, находит города «Бор»
и «Борисоглебск», но исключает «Сосновый Бор». Запрашиваем только ID
лидов, доступных пользователю вебхука.

Запустите `go test ./crm -run ExampleClient_LeadList_like -v` из корня
репозитория. Пример использует локальный HTTP-сервер. Минимальная локально
проверенная версия SDK — **v0.3.0**. Для проверки на портале используйте
вебхук REST 3.0 с доступом к CRM и подставьте свои тестовые ID. Портал
должен поддерживать [фильтры по адресу лида](https://apidocs.bitrix24.ru/api-reference/crm/rest-v3/items/crm-entity-list-rest-v3.html).
У лидов `like` доступен только для полей `address.*`. Для `title` сервер
вернёт ошибку REST. Передавайте фильтр при запросе каждой страницы.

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

### Телефоны и почта

**Классический REST (`/rest/`).** В `crm_multifield` строка без `ID` добавляет
значение. Если повторно передать существующий номер без `ID`, появится дубль.
Остальные строки сохраняются. Для удаления укажите `ID` явно.

```go
"PHONE": []map[string]any{
	b24.MultifieldAdd("+7 900 000-00-00", "MOBILE"), // без ID — добавляет
	b24.MultifieldSet(rowID, "+7 900 111-11-11"),    // по ID — меняет
	b24.MultifieldDelete(rowID),                     // по ID — удаляет
}
```

**REST 3.0 (`/rest/api/`). Переданный массив заменяет весь список.**
Если отправить один номер, остальные номера будут удалены. В типизированных
методах оставьте `Phone` или `Email` равным `nil`, чтобы не менять список.
Пустой срез `[]crm.FieldValueInput{}` очистит его. Функции `Multifield*`
предназначены только для классического REST.

Чтобы изменить один номер, прочитайте все телефоны, найдите строку по ID
и отправьте полный список с сохранением типов. Пример использует пакеты
`context`, `errors`, `strings`, SDK с именем `b24` и пакет `crm`.
Чтение и запись выполняются отдельно. Если несколько процессов меняют
телефоны одного контакта, согласуйте запись, чтобы не затереть чужие изменения.

```go
func changePhone(ctx context.Context, c *crm.Client, contactID, rowID b24.ID, number string) error {
	if rowID <= 0 || strings.TrimSpace(number) == "" {
		return errors.New("missing phone ID or number")
	}
	contact, err := c.ContactGet(ctx, crm.ContactGetParams{
		ID: contactID, Select: []string{"phone"},
	})
	if err != nil {
		return err
	}
	var phones []crm.FieldValueInput
	found := false
	for _, row := range contact.Phone {
		if row.ID == rowID {
			row.Value = number
			found = true
		}
		phones = append(phones, crm.FieldValueInput{
			Value: row.Value, ValueTypeID: row.ValueTypeID,
		})
	}
	if !found {
		return errors.New("phone not found")
	}
	ok, err := c.ContactUpdate(ctx, crm.ContactUpdateParams{
		ID: contactID, Fields: crm.ContactFields{Phone: phones},
	})
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("contact update failed")
	}
	return nil
}
```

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

**Нужно N строк — `Take`.** Очевидная запись «взять 45 сделок» молча тратит
лишний запрос:

```go
for p.Next(ctx) {                       // 46-я строка лежит на первой странице,
	for _, row := range p.Rows() {      // но условие внешнего цикла — это вызов
		if len(taken) == want { break } // портала, и после break оно проверяется
		taken = append(taken, row)      // заново
	}
}
```

`break` выходит из внутреннего цикла, внешнее условие вычисляется ещё раз — а это
запрос за страницей, которую никто не прочитает. Компилируется, выглядит верно,
строки отдаёт правильные. Правильная форма — отсечка в заголовке цикла
(`for len(taken) < want && p.Next(ctx)`), но её надо знать. `Take` — это она же,
упакованная:

```go
rows, err := p.Take(ctx, 45)
```

Меньше `n` строк `Take` вернёт только в конце списка или при ошибке, и ошибку
отдаст **вместе** с уже прочитанными строками. Строки, прочитанные, но не
отданные, не теряются: следующий `Take` или `Next` отдаст их **без обращения к
порталу** — так что `Take` и `Next` свободно смешиваются.

`Count()` считает **отданные** строки, а не пройденные страницы: после
`Take(ctx, 45)` это 45, а не 50. Чего он посчитать не может — что вы сделали с
ними дальше: `Next` отдаёт страницу целиком, и `break` внутри вашего цикла до
`Pager` не доходит. Если важно число строк — берите их через `Take`.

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
	b24.WithDescending(),                                 // свежие первыми
	b24.WithCallOptions(b24.WithTimeout(30*time.Second)), // не дольше 30 с на страницу
)
```

`WithTimeout` ограничивает всё, что SDK делает ради одного вызова: попытку,
паузы между повторами и продление токена. С дедлайном вызывающего складывается,
побеждает более ранний. Обход остаётся идемпотентным при любых опциях —
`WithIdempotent` применяется первым и отнять его нельзя.

## Batch — до 50 вызовов одним запросом

Батч тратит **один** токен лимита **частоты** вместо одного на команду, поэтому
пятьдесят созданий — это один запрос, а не пятьдесят.

### Чего батч не экономит

**Работу.** Портал всё равно выполняет все пятьдесят команд, одну за другой, и
всё равно списывает их время с лимита **ресурсоёмкости** (секунды `operating` в
блоке `time` ответа). Счётчик этот ведётся **по методам**, и батч списывается на
свой собственный — поэтому счётчик `crm.deal.add` после батча из пятидесяти
созданий выглядит почти нетронутым, а расход при этом есть. Батч переносит
давление с одного лимита на другой, а не убирает его.

**Время.** Батч идёт столько, сколько идут все его команды вместе, — внутри
**одного** HTTP-запроса: 50 `crm.deal.add` на живом портале это **28–32 секунды**,
около 0,6 с на команду, и первая команда финиширует за полминуты до последней.

Это дольше большинства таймаутов по умолчанию, а отказ получается самый дорогой:

```go
client := b24.NewClient(webhookURL,
	b24.WithHTTPClient(&http.Client{Timeout: 30 * time.Second}))  // не хватит
```

Соединение оборвётся **после** того, как портал создал часть сделок. Это
неоднозначный отказ — SDK его не повторяет, потому что повтор создал бы их
второй раз, — и идентификаторы всего созданного пропадают вместе с ответом.
Ограничивайте батч записи тем, сколько он реально идёт: дедлайном `ctx`,
переданного в `CallBatch`, и таймаутом HTTP-клиента выше ожидаемой суммы.
У клиента SDK по умолчанию таймаута нет, поэтому попадается на это только код,
который его выставил.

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

### Идентификаторы созданного — `IDs`

«Создать N сущностей и получить N идентификаторов» — самый частый батч, и
разбор его результата каждый раз один и тот же: пройти `Order`, дёрнуть `Get`,
размаршалить в `b24.ID`, как-то обойтись с упавшими командами. Последнее — самое
интересное, и именно его обычно пропускают.

```go
res, err := client.Core().CallBatchChunked(ctx, b)
ids, idErr := res.IDs()   // ids[i] — идентификатор i-й добавленной команды
```

`IDs` **всегда** возвращает срез длиной с `Order`, позиционно с ним совпадающий,
поэтому строй, из которого собирали батч, сохраняется. Команда, не давшая
идентификатора, оставляет на своём месте **ноль** (`ID.IsZero`), а не выпадает из
среза: выбросив пропуски, мы сдвинули бы все последующие идентификаторы на чужие
сущности — а это нигде не ошибка, идентификаторы-то настоящие, просто относятся
не к тому.

Ошибка называет каждый пропуск и оборачивает исходные, поэтому `errors.Is` и
`errors.As` доходят до `*APIError` упавшей команды. Возвращается она **вместе** с
идентификаторами, а не вместо них.

Разбирается результат, который **сам является** идентификатором, — так отвечают
классические `*.add`. Метод, заворачивающий его (`crm.item.add` отвечает
`{"item":{"id":…}}`) или отвечающий чем-то другим (`crm.deal.update` отвечает
`true`), попадает в пропуски с цитатой своего ответа, а не превращается в
правдоподобный `0`; для таких — `Get` и `Unwrap`.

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
	if _, err := b24gosdk.VerifyAppAuth(r.Context(), &evt.Auth, clientID); err != nil {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	// Сохранить для дальнейшей работы: access_token, refresh_token,
	// client_endpoint, member_id и application_token.
}
```

**Проверяйте событие установки, прежде чем сохранять.** Последующие события
сверяются с сохранённым `application_token`, но при установке сохранённого
ещё нет, а отправить событие установки с любыми `member_id` и
`client_endpoint` может кто угодно. Сохранённая без проверки, поддельная
установка подменяет адрес чужого портала на выбранный отправителем.
`VerifyAppAuth` спрашивает о `access_token` сервер авторизации и требует,
чтобы совпали приложение, `member_id`, `domain` и `client_endpoint`.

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
if _, err := b24gosdk.VerifyAppRequest(r.Context(), req, clientID); err != nil {
	http.Error(w, "forbidden", http.StatusForbidden)
	return
}
client, err := b24gosdk.NewClientFromAppRequest(req)
```

**`ParseAppRequest` не проверяет подлинность.** POST приходит через браузер
пользователя, поэтому отправить его может кто угодно, с любыми `DOMAIN` и
`member_id`. Клиент, собранный прямо из такого запроса, обратится к хосту,
который выбрал отправитель, передаст ему токен (и каждый токен, обновлённый через
`WithTokenRefresher`) и вернёт ответы этого хоста — в том числе
`user.admin = true` — как ответы портала. `VerifyAppRequest` спрашивает о
`AUTH_ID` сервер авторизации — не `DOMAIN` из запроса, а только
`oauth.bitrix24.tech` или `oauth.bitrix.info`, в зависимости от региона — и
принимает запрос,
только если токен выдан вашему приложению (`clientID`) на портале с теми же
`member_id` и `DOMAIN`, что в запросе; иначе ошибка оборачивает
`ErrAppRequestNotVerified`. Для фоновой работы собирайте клиент из
`client_endpoint`, сохранённого при установке, а не из запроса.

`req.AuthID` — access-токен, `req.RefreshID` — refresh-токен; чтобы работать с REST
дольше часа, сохраните оба.

## installFinish

`installFinish` вызывается со страницы установки приложения через фронтенд
(BX24 JS). Это обычный метод REST, поэтому через SDK он вызывается по имени:

```go
_, err := client.Core().CallJSON(ctx, "installFinish", nil)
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

В декабре 2026 года на облачном портале проверили типизированные методы CRM
и задач REST 3.0 через OAuth и входящий вебхук.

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

**`Pages`/`Scan` повторяют страницу сами, а `Call(ctx, "crm.deal.list", …)` —
нет.** Метод один и тот же, и асимметрия здесь намеренная.

Обход знает, что делает, **по построению**: `Pager` умеет только переспрашивать
тот метод, с которым его создали, двигая курсор, и никакой набор опций не
заставит его писать. У `Call` есть лишь строка, которую ему передали, — а
вычитывать из этой строки намерение SDK не станет. Правило «`*.list` — это
чтение» было бы догадкой обо всех семействах методов, которые Битрикс24 уже
выпустил, и обо всех, которые выпустит, применяемой молча и с той стороны, где
ошибка означает дубли. Поэтому на **своих** читающих вызовах `WithIdempotent`
ставьте сами.

Батч не повторяется никогда: в нём могут быть уже закоммиченные команды.

## Новые методы REST

Ничего добавлять не нужно. Метод вызывается по имени, поэтому новый метод
Битрикс24 доступен сразу, без обновления SDK:

```go
res, err := client.Core().Call(ctx, "crm.newmethod.add", params)
```

Точные имена методов и их параметры — в
[официальной документации REST](https://apidocs.bitrix24.ru/).

Правила разработки — в [CONTRIBUTING.ru.md](CONTRIBUTING.ru.md).

## Лицензия

MIT, смотрите [LICENSE](LICENSE).
