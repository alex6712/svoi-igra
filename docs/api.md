# HTTP API

Сервер по умолчанию доступен по адресу `http://localhost:8080`. Все тела запросов и ответов — JSON в кодировке UTF-8, если не указано иное. Пользовательские тексты (сообщения об ошибках) — на русском языке.

API решает две задачи:

- **управление ходом игры** — одно действие ведущего за раз через `POST /api/game/actions`; так же игрой может управлять скрипт или голосовой помощник;
- **библиотека пакетов** — список, просмотр, импорт и удаление пакетов вопросов.

## Авторизация

Пульт ведущего и все изменяющие методы требуют токен ведущего в заголовке:

```
Authorization: Bearer <токен>
```

Токен печатается при запуске сервера, хранится в базе и задаётся флагом `-token`.

| Доступ | Методы |
| --- | --- |
| Без токена | `GET /api/state`, `GET /api/events`, `GET /api/packs`, `POST /api/players/join` |
| С токеном ведущего | `GET /api/host/state`, `POST /api/game/actions`, `GET /api/packs/{id}`, `POST /api/packs`, `POST /api/packs/import`, `POST /api/packs/import-url`, `POST /api/packs/reload`, `DELETE /api/packs/{id}` |
| С токеном игрока | `GET /api/players/me`, `POST /api/play/buzz` |

Поток событий `/api/events` открывается браузером через `EventSource`, который не умеет задавать заголовки, поэтому для него токен передаётся параметром запроса: `/api/events?token=<токен>`. Без параметра поток отдаёт публичное состояние для табло, с неверным токеном — `401`.

## Ошибки

Все ошибки API имеют единый формат:

```json
{
  "error": {
    "code": "conflict",
    "message": "вопрос уже сыгран"
  }
}
```

| HTTP | `code` | Когда возникает |
| --- | --- | --- |
| 400 | `bad_request` | тело не JSON, неизвестное поле, лишние данные после объекта, неверная multipart-форма, некорректная ссылка |
| 400 | `invalid_action` | действие не прошло проверку полей: неизвестный тип, нет обязательного поля, несуществующий пакет, неправильное число игроков и т. п. |
| 400 | `invalid_pack` | пакет не прошёл проверку формата (см. [pack-format.md](pack-format.md)) |
| 401 | `unauthorized` | нет токена или он неверный |
| 404 | `not_found` | пакет не найден или метода API нет |
| 409 | `conflict` | действие корректно по форме, но противоречит текущему состоянию игры: не та фаза, вопрос уже сыгран, ставка вне диапазона и т. п. |
| 502 | `bad_gateway` | не удалось скачать пакет по ссылке (сеть или статус внешнего сервера) |
| 500 | `internal` | внутренняя ошибка; подробности пишутся в лог сервера |

Поле `message` можно показывать человеку как есть — оно объясняет, что именно пошло не так.

## Состояние игры

Состояние отдаётся в двух вариантах:

- **публичное** (`GET /api/state`, поток `/api/events` без токена) — то, что видит табло: без правильных ответов и скрытых полей;
- **для ведущего** (`GET /api/host/state`, ответ на действие, поток `/api/events?token=…`) — то же самое плюс правильные ответы, финальный вопрос до вскрытия и т. п.

```json
{
  "phase": "question",
  "pack": {
    "title": "Демо-пакет: Разминка",
    "author": "Своя игра",
    "description": "Небольшой пакет для знакомства с игрой…"
  },
  "players": [
    { "id": "p1", "name": "Аня", "score": 0 },
    { "id": "p2", "name": "Боря", "score": 200 },
    { "id": "p3", "name": "Витя", "score": -400 }
  ],
  "themes": [
    {
      "name": "Космос",
      "questions": [
        { "cell": 0, "value": 100, "closed": true },
        { "cell": 1, "value": 200, "closed": false },
        { "cell": 2, "value": 300, "closed": false }
      ]
    }
  ],
  "currentQuestion": {
    "cell": 1,
    "theme": "Космос",
    "value": 200,
    "text": "Какая планета Солнечной системы известна своими яркими кольцами?",
    "type": "normal",
    "stake": 200
  },
  "finalAvailable": true,
  "canUndo": true
}
```

### Поля

| Поле | Когда присутствует | Описание |
| --- | --- | --- |
| `phase` | всегда | Текущая фаза игры (см. таблицу ниже). |
| `pack` | если игра есть | Название, автор и описание пакета. |
| `players` | если игра есть | Игроки в порядке добавления: `id` (`p1`, `p2`, …), `name`, `score`. Счёт может быть отрицательным. |
| `themes` | если игра есть | Клетки табло. `cell` — плоский номер вопроса для действий API: вопросы пронумерованы подряд по темам (сначала все вопросы первой темы, затем второй…), внутри темы — по возрастанию номинала. `closed: true` — вопрос уже сыгран. |
| `currentQuestion` | `question`, `cat_in_bag` | Открытый вопрос: `cell`, `theme`, `value` (номинал клетки), `text`, `type` (`normal` или `cat_in_bag`), `stake` (разыгрываемая сумма; 0 пока «Кот в мешке» не назначен), `responder` (id отвечающего у «Кота в мешке» после назначения), `buzzes` (id игроков в порядке нажатия кнопки на телефонах на обычном вопросе; первый — нажавший первым), `minStake`/`maxStake` (только у «Кота в мешке» до назначения), `answer` (только для ведущего). В фазе `cat_in_bag` текст вопроса скрыт от всех, включая ведущего, — он появляется после `assign_cat`. |
| `result` | `result` | Итог только что разыгранного вопроса: `cell`, `theme`, `text`, `answer`, `stake`, `delta` (изменение счёта; 0 — никто не ответил), `playerId` (кому начислено/списано; отсутствует, если никто не ответил), `catInBag`. Ответ здесь виден всем — вопрос уже вскрыт. |
| `final` | `final_wager`, `final_question`, `finished` (если финал игрался) | `theme`; `question` (на табло — начиная с `final_question`, ведущему — всегда); `answer` (ведущему — всегда, на табло — после `reveal_final_answer` или завершения игры); `answerRevealed`; `wagers` (`{playerId: ставка}`; на табло — начиная с `final_question`); `results` (`{playerId: {verdict, delta}}`, `verdict` — `correct`, `wrong` или `skipped`). |
| `finalAvailable` | если игра есть | `true`, если в пакете есть финальный вопрос и он ещё не начинался. |
| `canUndo` | если игра есть | `true`, если доступно действие `undo`. |

### Фазы игры

| Фаза | Что происходит |
| --- | --- |
| `idle` | Активной игры нет: ведущий выбирает пакет и игроков. В этом состоянии в ответе только `phase`. |
| `board` | На экране табло, ведущий выбирает вопрос. |
| `question` | Вопрос открыт и ждёт ответа. |
| `cat_in_bag` | Открыт «Кот в мешке»: текст скрыт, ждём назначения игрока и ставки. |
| `result` | Показан итог разыгранного вопроса; ведущий возвращается к табло действием `next_question`. |
| `final_wager` | Объявлена тема финала, собираются ставки. На табло видна только тема. |
| `final_question` | Финальный вопрос открыт, ведущий оценивает ответы игроков. |
| `finished` | Игра окончена, показаны итоги. |

## Поток событий (SSE)

`GET /api/events` — поток [Server-Sent Events](https://developer.mozilla.org/ru/docs/Web/API/Server-sent_events) с состоянием игры. Браузерное табло и пульт ведущего используют именно его; для внешних клиентов он тоже удобен: не нужно опрашивать сервер.

Особенности:

- сразу после подключения сервер отправляет текущее состояние, поэтому переподключение в любой момент безопасно;
- каждое событие имеет имя `state`, а его `data` — одна строка с JSON состояния (публичного или для ведущего);
- каждые 25 секунд приходит комментарий-пульс `: keepalive` — клиенту его нужно игнорировать;
- `EventSource` в браузере переподключается сам; другим клиентам стоит делать так же.

```
event: state
data: {"phase":"board","pack":{"title":"Демо-пакет: Разминка"},"players":[...],...}

```

Пример на Python (чтение потока):

```python
import json
import urllib.request

request = urllib.request.Request("http://localhost:8080/api/events")
with urllib.request.urlopen(request) as stream:
    for raw_line in stream:
        line = raw_line.decode("utf-8").rstrip("\n")
        if line.startswith("data: "):
            state = json.loads(line[len("data: "):])
            print(state["phase"])
```

Для потока ведущего добавьте к адресу `?token=<токен>`.

## Действия ведущего

`POST /api/game/actions`

Тело запроса — одно действие:

```json
{ "type": "open_question", "cell": 1 }
```

Ответ `200 OK` — новое состояние игры для ведущего. Неизвестные поля в теле действия запрещены. После каждого успешного действия все SSE-подписчики получают обновлённое состояние.

### Список действий

| `type` | Поля | Из фазы | В фазу | Что делает |
| --- | --- | --- | --- | --- |
| `start_game` | `packId`, `players` | `idle`, `finished` | `board` | Начинает новую игру: пакет из библиотеки, 2–20 имён игроков. Игроки получают id `p1`, `p2`, … и нулевые счета. Снимок отмены и подключения телефонов очищаются. |
| `reset_game` | — | любая | `idle` | Сбрасывает игру (в том числе завершённую) и подключения телефонов. Повторный вызов в `idle` — не ошибка. |
| `undo` | — | любая (если `canUndo`) | предыдущая | Отменяет последнее действие. Отменить можно только одно действие: после отмены `canUndo` становится `false`. |
| `open_question` | `cell` | `board` | `question` или `cat_in_bag` | Открывает вопрос. Обычный сразу показывает текст; «Кот в мешке» уходит в фазу `cat_in_bag`. |
| `assign_cat` | `playerId`, `stake` | `cat_in_bag` | `question` | Назначает отвечающего на «Кота в мешке» и ставку в диапазоне от `minStake` до `maxStake` (минимальный и максимальный номиналы табло). После этого на табло виден вопрос. |
| `award_answer` | `playerId` | `question` (обычный вопрос) | `result` | Игрок ответил верно: начисляет номинал, закрывает клетку. |
| `no_answer` | — | `question` (обычный вопрос) | `result` | Никто не ответил: закрывает клетку без изменения счёта. |
| `judge_cat` | `correct` (boolean) | `question` (после `assign_cat`) | `result` | Оценка ответа на «Кота в мешке»: `true` — прибавить ставку, `false` — вычесть. |
| `reset_buzzes` | — | `question` (обычный вопрос, уже есть нажатия) | без изменений | Очищает порядок нажатий кнопки, чтобы игроки могли нажать заново. |
| `next_question` | — | `result` | `board` | Убирает результат с табло и возвращает к сетке вопросов. |
| `start_final` | — | `board` (в пакете есть финал, он ещё не игрался) | `final_wager` | Начинает финальный раунд. Несыгранные вопросы табло остаются как есть. |
| `set_final_wagers` | `wagers`: `{playerId: ставка}` | `final_wager` | `final_wager` | Задаёт ставки. Каждая ставка — целое число от 0 до текущего счёта игрока; при неположительном счёте — только 0. Ставки можно передавать частями: новые значения дополняют уже сохранённые. Если хотя бы одна ставка неверна, не применяется ничего. |
| `reveal_final_question` | — | `final_wager` (ставки всех игроков заданы) | `final_question` | Открывает на табло финальный вопрос и ставки. |
| `reveal_final_answer` | — | `final_question` | `final_question` | Показывает правильный ответ на табло (повторный вызов безопасен). |
| `judge_final` | `playerId`, `verdict` | `final_question` | `final_question` | Оценивает ответ игрока: `correct` (+ставка), `wrong` (−ставка) или `skipped` (0). Каждый игрок оценивается один раз. |
| `finish_game` | — | `board` или `final_question` (все игроки оценены) | `finished` | Завершает игру. С табло можно завершить досрочно (например, если в пакете нет финала). При завершении финала правильный ответ раскрывается на табло. |
| `adjust_score` | `playerId`, `delta` (целое ≠ 0) | любая, кроме `finished` | без изменений | Вручную меняет счёт игрока на `delta` — для исправления ошибок ведущего. На фазу игры не влияет. |

Действия `award_answer` и `no_answer` недоступны на «Коте в мешке» (и наоборот, `judge_cat` — только для него), сервер вернёт `409 conflict` с пояснением.

Нажатия кнопки на телефонах (`POST /api/play/buzz`) не создают снимок отмены ведущего: `undo` по-прежнему отменяет последнее действие ведущего. При этом `reset_buzzes` — обычное действие ведущего, и его можно отменить.

### Примеры

Начать игру:

```json
{
  "type": "start_game",
  "packId": "8ae4c29d8304b4c0",
  "players": ["Аня", "Боря", "Витя"]
}
```

Открыть обычный вопрос и присудить очки:

```json
{ "type": "open_question", "cell": 1 }
{ "type": "award_answer", "playerId": "p2" }
{ "type": "next_question" }
```

«Кот в мешке»:

```json
{ "type": "open_question", "cell": 3 }
{ "type": "assign_cat", "playerId": "p3", "stake": 400 }
{ "type": "judge_cat", "correct": false }
{ "type": "next_question" }
```

Финал:

```json
{ "type": "start_final" }
{ "type": "set_final_wagers", "wagers": { "p1": 100, "p2": 0, "p3": 0 } }
{ "type": "reveal_final_question" }
{ "type": "reveal_final_answer" }
{ "type": "judge_final", "playerId": "p1", "verdict": "correct" }
{ "type": "judge_final", "playerId": "p2", "verdict": "skipped" }
{ "type": "judge_final", "playerId": "p3", "verdict": "wrong" }
{ "type": "finish_game" }
```

### Партия целиком через curl

```sh
BASE=http://localhost:8080
TOKEN=<токен из консоли сервера>
AUTH="Authorization: Bearer $TOKEN"
JSON="Content-Type: application/json"

# 1. Узнать id пакета (список публичный)
curl -s $BASE/api/packs

# 2. Начать игру
curl -s -X POST $BASE/api/game/actions -H "$AUTH" -H "$JSON" \
  -d '{"type":"start_game","packId":"<id пакета>","players":["Аня","Боря","Витя"]}'

# 3. Обычный вопрос cell=1: отвечает Боря (p2), +200 → у Бори 200
curl -s -X POST $BASE/api/game/actions -H "$AUTH" -H "$JSON" \
  -d '{"type":"open_question","cell":1}'
curl -s -X POST $BASE/api/game/actions -H "$AUTH" -H "$JSON" \
  -d '{"type":"award_answer","playerId":"p2"}'
curl -s -X POST $BASE/api/game/actions -H "$AUTH" -H "$JSON" \
  -d '{"type":"next_question"}'

# 4. Открыли cell=2 по ошибке — отменяем: игра возвращается к табло, клетка снова доступна
curl -s -X POST $BASE/api/game/actions -H "$AUTH" -H "$JSON" \
  -d '{"type":"open_question","cell":2}'
curl -s -X POST $BASE/api/game/actions -H "$AUTH" -H "$JSON" \
  -d '{"type":"undo"}'

# 5. «Кот в мешке» cell=3: отдаём Вите (p3) со ставкой 400, он отвечает неверно → −400
curl -s -X POST $BASE/api/game/actions -H "$AUTH" -H "$JSON" \
  -d '{"type":"open_question","cell":3}'
curl -s -X POST $BASE/api/game/actions -H "$AUTH" -H "$JSON" \
  -d '{"type":"assign_cat","playerId":"p3","stake":400}'
curl -s -X POST $BASE/api/game/actions -H "$AUTH" -H "$JSON" \
  -d '{"type":"judge_cat","correct":false}'
curl -s -X POST $BASE/api/game/actions -H "$AUTH" -H "$JSON" \
  -d '{"type":"next_question"}'

# 6. Финал: у Бори 200, у Ани 0 (не участвует), у Вити −400.
#    Боря ставит 200 и отвечает верно (+200 → 400), остальные пропускают ход.
curl -s -X POST $BASE/api/game/actions -H "$AUTH" -H "$JSON" -d '{"type":"start_final"}'
curl -s -X POST $BASE/api/game/actions -H "$AUTH" -H "$JSON" \
  -d '{"type":"set_final_wagers","wagers":{"p1":0,"p2":200,"p3":0}}'
curl -s -X POST $BASE/api/game/actions -H "$AUTH" -H "$JSON" -d '{"type":"reveal_final_question"}'
curl -s -X POST $BASE/api/game/actions -H "$AUTH" -H "$JSON" -d '{"type":"reveal_final_answer"}'
curl -s -X POST $BASE/api/game/actions -H "$AUTH" -H "$JSON" \
  -d '{"type":"judge_final","playerId":"p2","verdict":"correct"}'
curl -s -X POST $BASE/api/game/actions -H "$AUTH" -H "$JSON" \
  -d '{"type":"judge_final","playerId":"p1","verdict":"skipped"}'
curl -s -X POST $BASE/api/game/actions -H "$AUTH" -H "$JSON" \
  -d '{"type":"judge_final","playerId":"p3","verdict":"skipped"}'
curl -s -X POST $BASE/api/game/actions -H "$AUTH" -H "$JSON" -d '{"type":"finish_game"}'
```

> `undo` отменяет ровно одно последнее действие: после `next_question` отмена вернёт экран результата, после `open_question` — табло и так далее. Старт и сброс игры не отменяются.

## Кнопка игрока на телефоне

Телефоны открывают страницу `/play` в той же локальной сети и выбирают своё имя из списка игроков. Подключение работает только при запущенной игре; при старте новой игры или `reset_game` все токены игроков сбрасываются.

| Метод и путь | Доступ | Описание |
| --- | --- | --- |
| `POST /api/players/join` | публичный | Тело `{"playerId": "p1"}`. Выдаёт токен игрока: `{"playerId": "p1", "token": "…"}`. Повторное подключение того же игрока делает старый токен недействительным. |
| `GET /api/players/me` | токен игрока | Проверяет токен и возвращает `{"playerId": "p1"}`. |
| `POST /api/play/buzz` | токен игрока | Нажатие кнопки на текущем обычном вопросе. Возвращает публичное состояние игры. |

Токен игрока передаётся в заголовке `Authorization: Bearer <токен>` и не даёт доступа к действиям ведущего. Нажатия принимаются только в фазе `question` для обычного вопроса; на «Коте в мешке» кнопка не используется. Порядок нажатий определяется порядком обработки запросов на сервере (запросы сериализуются мьютексом): кто первым дошёл до сервера, тот первый в `currentQuestion.buzzes`. Повторное нажатие того же игрока возвращает `409 conflict`, нажатие вне вопроса — тоже `409 conflict`, неверный или устаревший токен — `401 unauthorized`.

Пример:

```sh
# Получить токен игрока (телефон выбирает своё имя)
TOKEN_P1=$(curl -s -X POST $BASE/api/players/join -H "$JSON" \
  -d '{"playerId":"p1"}' | python3 -c 'import json,sys; print(json.load(sys.stdin)["token"])')

# Нажать кнопку, пока открыт обычный вопрос
curl -s -X POST $BASE/api/play/buzz -H "Authorization: Bearer $TOKEN_P1" -H "$JSON" -d '{}'

# Порядок нажатий виден всем в публичном состоянии и SSE
curl -s $BASE/api/state
```

```json
{
  "phase": "question",
  "currentQuestion": {
    "cell": 1,
    "theme": "Космос",
    "value": 200,
    "text": "…",
    "type": "normal",
    "stake": 200,
    "buzzes": ["p2", "p1"]
  }
}
```

Чтобы телефоны в локальной сети могли открыть `/play`, запустите сервер с `-addr 0.0.0.0:8080`. Не выставляйте сервер в интернет без дополнительной защиты: токен игрока защищает только кнопку, а выбор имени не подтверждается паролем.

## Пакеты вопросов

| Метод и путь | Доступ | Описание |
| --- | --- | --- |
| `GET /api/packs` | публичный | Список пакетов без текстов вопросов и ответов. |
| `GET /api/packs/{id}` | ведущий | Полный пакет: темы, вопросы, ответы, финал. |
| `POST /api/packs` | ведущий | Создать пакет из JSON-тела запроса. Ответ `201` — краткие сведения о пакете. |
| `POST /api/packs/import` | ведущий | Импорт файла: `multipart/form-data` с файлом в поле `file`. Если тело не multipart, работает как `POST /api/packs`. |
| `POST /api/packs/import-url` | ведущий | Импорт по ссылке: `{"url": "https://…/pack.json"}`. Новый пакет — `201`, повторный импорт той же ссылки обновляет его же — `200`. |
| `POST /api/packs/reload` | ведущий | Перечитать папку `packs/` и синхронизировать с библиотекой. |
| `DELETE /api/packs/{id}` | ведущий | Удалить пакет из библиотеки (`204`). Текущая игра не затрагивается: в ней хранится снимок пакета. |

Краткие сведения о пакете (`PackSummary`):

```json
{
  "id": "8ae4c29d8304b4c0",
  "title": "Демо-пакет: Разминка",
  "author": "Своя игра",
  "description": "Небольшой пакет для знакомства с игрой…",
  "themeCount": 4,
  "questionCount": 20,
  "catInBagCount": 1,
  "hasFinal": true,
  "origin": "file:demo-razminka.json",
  "createdAt": "2026-12-29T12:00:00Z",
  "updatedAt": "2026-12-29T12:00:00Z"
}
```

Поле `origin` показывает источник: `file:<имя файла>` — пакет из папки `packs/`, `url:<адрес>` — импортирован по ссылке; у пакетов, загруженных файлом или через `POST /api/packs`, поле отсутствует.

Ответ `POST /api/packs/reload`:

```json
{
  "packs": [ /* PackSummary[] */ ],
  "added": 1,
  "updated": 0,
  "removed": 0,
  "unchanged": 2,
  "problems": ["broken.json: некорректный пакет вопросов: …"]
}
```

`problems` содержит файлы, которые не удалось прочитать или разобрать; остальные файлы при этом обрабатываются как обычно.

Подробности формата пакета и правил синхронизации — в [pack-format.md](pack-format.md).

## Как подключить голосового помощника

1. Возьмите токен ведущего из консоли сервера (или задайте свой флагом `-token`).
2. Подпишитесь на `/api/events?token=<токен>`, чтобы всегда знать текущую фазу, открытый вопрос и доступные поля, либо запрашивайте `GET /api/host/state` перед каждой командой.
3. Превращайте распознанную команду в действие `POST /api/game/actions`. Например: «открыть третий вопрос» → `{"type":"open_question","cell":2}`; «Боре двести» → `{"type":"award_answer","playerId":"p2"}`; «отмена» → `{"type":"undo"}`.
4. Если сервер ответил `409 conflict`, ничего не сломалось: действие не подошло к текущей фазе. Об ошибке можно сообщить голосом (`error.message`), а состояние осталось прежним. Ответ `400 invalid_action` означает, что команда собрана неверно.

Минимальный клиент на Python (только стандартная библиотека):

```python
import json
import urllib.error
import urllib.request

BASE = "http://localhost:8080"
TOKEN = "<токен ведущего>"


def action(payload: dict) -> dict:
    request = urllib.request.Request(
        f"{BASE}/api/game/actions",
        data=json.dumps(payload).encode("utf-8"),
        headers={
            "Authorization": f"Bearer {TOKEN}",
            "Content-Type": "application/json",
        },
        method="POST",
    )
    try:
        with urllib.request.urlopen(request) as response:
            return json.load(response)
    except urllib.error.HTTPError as error:
        message = json.load(error)["error"]["message"]
        raise RuntimeError(message) from None


state = action({"type": "open_question", "cell": 1})
print(state["currentQuestion"]["text"])  # текст вопроса, который увидело табло
```
