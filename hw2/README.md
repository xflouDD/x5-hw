## Запуск

```bash
go run ./cmd/api
```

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
curl -X POST http://localhost:8080/api/v1/orders \
  -H 'Content-Type: application/json' \
  -d '{"items":[{"name":"Keyboard","quantity":2,"price":500000}]}'
```

`price` — цена за штуку в копейках. Итоговую стоимость рассчитывает сервис.
Название товара должно быть заполнено, количество и цена - больше нуля.

Изменить статус заказа:

```bash
curl -X PATCH http://localhost:8080/api/v1/orders/1/status \
  -H 'Content-Type: application/json' \
  -d '{"status":"processing"}'
```

Статусы меняются по цепочке `new -> processing -> completed`.
Отменить заказ можно из `new` и `processing`. Статусы `completed` и `cancelled` конечные.

## Проверка

```bash
go test ./...
go test ./internal/service/... -cover
go vet ./...
go build ./...
```