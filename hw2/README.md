# Сервис заказов

Заказы, позиции и история статусов хранятся в PostgreSQL.

## Запуск через Docker

Из корня репозитория запусти:

```bash
cd hw2
docker compose up --build -d --wait
```

Compose поднимет PostgreSQL, применит миграции и запустит API. Проверь [состояние сервиса](http://localhost:8080/health) или открой [Swagger](http://localhost:8080/swagger/index.html).

Если порты заняты, создай `.env` по образцу `.env.example` и поменяй `HTTP_PORT` или `POSTGRES_PORT`. По умолчанию используются `8080` и `5432`.

`docker compose down` остановит сервис и базу. Заказы сохранятся в томе PostgreSQL.

## API

| Метод | Путь | Действие |
|---|---|---|
| GET | `/health` | Проверка работы сервера |
| POST | `/api/v1/orders` | Создать заказ |
| GET | `/api/v1/orders` | Список заказов |
| GET | `/api/v1/orders/{id}` | Заказ по ID |
| PATCH | `/api/v1/orders/{id}/status` | Изменить статус |
| GET | `/api/v1/orders/{id}/history` | История статусов |

Создать заказ:

```bash
curl -i -X POST http://localhost:8080/api/v1/orders \
  -H 'Content-Type: application/json' \
  -d '{"items":[{"name":"Keyboard","quantity":2,"price":500000}]}'
```

`price` - цена за штуку в копейках. Итоговую стоимость рассчитывает сервис.
Название товара должно быть заполнено, количество и цена - больше нуля.

Для следующих запросов подставь ID из ответа:

```bash
curl -i http://localhost:8080/api/v1/orders/1
curl -i -X PATCH http://localhost:8080/api/v1/orders/1/status \
  -H 'Content-Type: application/json' \
  -d '{"status":"processing"}'
curl -i http://localhost:8080/api/v1/orders/1/history
```

Статусы меняются по цепочке `new -> processing -> completed`.
Отменить заказ можно из `new` и `processing`. Статусы `completed` и `cancelled` конечные.

## База данных

Таблицы: `orders`, `order_items`, `order_status_history`.
В дочерних таблицах есть внешние ключи и индексы по заказу.
Создание заказа с позициями и историей выполняется одной транзакцией.
Изменение статуса и добавление записи истории - тоже одной транзакцией.
При изменении статуса заказ читается через `SELECT ... FOR UPDATE`.
Сервис проверяет переход и меняет заказ, пока транзакция удерживает блокировку строки.
На одну операцию репозитория даётся до 5 секунд. Более короткий дедлайн
или отмена HTTP-запроса прерывают обращение к БД раньше.

Миграции находятся в `migrations`. Повторный `up` ничего не меняет.
Для отката останови API (`docker compose stop api`) и выполни `docker compose run --rm migrate down`. Откат **удаляет таблицы с заказами**.

## Тесты

Для интеграционных тестов нужны Go и отдельная база в запущенном PostgreSQL. Если `orders_test` ещё не создана, выполни `docker compose exec db createdb -U orders orders_test`.

Скопируй `.env.example` в `.env`, если файла ещё нет. Если менял порт PostgreSQL, укажи его и в `TEST_DATABASE_URL`. Из папки `hw2` выполни:

```bash
set -a
. ./.env
set +a
go test ./... -coverprofile=coverage.out
go tool cover -func=coverage.out
```

Без `TEST_DATABASE_URL` интеграционные тесты пропускаются.
