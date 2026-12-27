# Сервис заказов

[Презентация (PPTX)](docs/orders-final.pptx) · [Презентация (PDF)](docs/orders-final.pdf)

REST API на Go для работы с каталогом, корзиной и заказами. Заказ можно создать напрямую или собрать из товаров каталога. Сервис рассчитывает сумму в копейках и сохраняет историю статусов в PostgreSQL.

## Быстрый запуск

Понадобятся Docker с Compose v2, Make и OpenSSL. Команды выполняются из каталога `CW-1`.

```bash
git clone https://github.com/sardor014/itmo-golang-2026.git
cd itmo-golang-2026/CW-1
make env
docker compose up -d --build --wait
curl http://localhost:18080/health
```

`make env` создаёт `.env` по образцу `.env.example` со случайными паролем БД и ключом JWT. Если файл уже есть, команда добавит только недостающие `JWT_SECRET` и `DEMO_USERS`. Пароль существующего тома PostgreSQL нужно сохранить.

- Swagger UI (`http://localhost:18080/docs`) позволяет отправлять запросы к запущенному API.
- OpenAPI (`http://localhost:18080/docs/openapi.yaml`) содержит схемы запросов, ответов и ошибок.
- `docs/swagger.html` открывается с диска без сервера и интернета. Отправка запросов в этом режиме отключена.

`GET /health` проверяет доступность HTTP-шлюза и возвращает `{"status":"ok"}`. Состояние контейнеров можно посмотреть через `docker compose ps`, логи через `docker compose logs -f api orders cart catalog`. Команда `docker compose down` останавливает проект и сохраняет том `orders_data`.

## Архитектура

```mermaid
flowchart LR
    Client[Клиент] -->|HTTP / JSON| API[API Gateway]
    API -->|gRPC| Orders
    API -->|gRPC| Catalog
    API -->|gRPC| Cart
    Cart -->|gRPC| Catalog
    Cart -->|gRPC| Orders
    Cart -->|SQL| DB[(PostgreSQL)]
    Orders -->|SQL| DB
```

Все четыре процесса используют одну точку входа (`cmd/api/main.go`). Переменная `SERVICE` выбирает роль процесса. В `compose.yaml` у каждой роли свой контейнер. Порты gRPC доступны только внутри сети Compose.

| Процесс | Ответственность |
|---|---|
| `api` | Принимает HTTP-запросы, проверяет JWT, передаёт имя владельца в gRPC и преобразует ошибки в JSON |
| `catalog` | Отдаёт названия и цены товаров из фиксированного списка (`internal/shop/catalog.go`) |
| `cart` | Хранит выбранные товары и количество. При оформлении запрашивает цены у Catalog и передаёт позиции в Orders |
| `orders` | Проверяет позиции, рассчитывает итоговую стоимость, управляет статусами и историей |

В корзине достаточно хранить ID товара и количество. В заказ копируются название и цена на момент оформления, поэтому изменение каталога не повлияет на сумму уже созданного заказа. Правила оформления одинаковы для корзины и прямого запроса. Их проверяет OrderService (`internal/service/order_service.go`), который получает интерфейс репозитория (`internal/order/repository.go`) через конструктор.

Контракты всех трёх gRPC-сервисов описаны в `proto/shop.proto`. Сгенерированные Go-файлы из `internal/pb` уже включены в проект. Для их обновления нужны `protoc`, `protoc-gen-go` и `protoc-gen-go-grpc` в `PATH`. После изменения контракта выполните `make proto`, после изменения шаблонов Swagger в `docs` — `make swagger`.

## Доступ к API

В локальном примере есть два пользователя, `alice` с паролем `demo1` и `bob` с паролем `demo2`. Эти учётные записи предназначены для разработки. Регистрации нет. Список пользователей задаётся в `DEMO_USERS`.

После входа шлюз выдаёт JWT на один час. Для запросов передавайте `Authorization: Bearer <access_token>`. В Swagger UI нажмите **Authorize** и вставьте только значение `access_token`.

- Каталог открыт всем. Для работы с корзиной и заказами требуется JWT.
- Пользователь видит только свои заказы. Чужой ID вернёт `404`.
- Если токен отсутствует, недействителен или просрочен, сервер вернёт `401 UNAUTHORIZED`.

### Маршруты

| Метод | Путь | Успешный ответ |
|---|---|---|
| GET | `/health` | 200, состояние шлюза |
| POST | `/api/v1/auth/login` | 200, `access_token` и `token_type` |
| GET | `/api/v1/products` | 200, список товаров |
| GET | `/api/v1/products/{id}` | 200, товар |
| GET | `/api/v1/cart` | 200, содержимое корзины |
| POST | `/api/v1/cart/items` | 200, корзина после добавления |
| DELETE | `/api/v1/cart/items/{id}` | 200, корзина после удаления товара по ID |
| POST | `/api/v1/cart/checkout` | 201, созданный заказ |
| POST | `/api/v1/orders` | 201, созданный заказ |
| GET | `/api/v1/orders` | 200, заказы в порядке создания |
| GET | `/api/v1/orders/{id}` | 200, заказ |
| PATCH | `/api/v1/orders/{id}/status` | 200, обновлённый заказ |
| GET | `/api/v1/orders/{id}/history` | 200, история статусов по порядку |

### Пример оформления через корзину

Для извлечения токена и ID из JSON в примерах используется `jq`.

```bash
API=http://localhost:18080/api/v1
TOKEN=$(curl -fsS "$API/auth/login" -H 'Content-Type: application/json' \
  -d '{"username":"alice","password":"demo1"}' | jq -r .access_token)
AUTH="Authorization: Bearer $TOKEN"

curl "$API/products"
curl "$API/products/1"
curl "$API/cart/items" -H "$AUTH" -H 'Content-Type: application/json' \
  -d '{"product_id":1,"quantity":2}'
curl "$API/cart" -H "$AUTH"
ORDER=$(curl -fsS -X POST "$API/cart/checkout" -H "$AUTH")
echo "$ORDER" | jq
ID=$(echo "$ORDER" | jq -r .id)
curl "$API/orders/$ID" -H "$AUTH"
curl "$API/orders/$ID/status" -X PATCH -H "$AUTH" \
  -H 'Content-Type: application/json' -d '{"status":"processing"}'
curl "$API/orders/$ID/history" -H "$AUTH"
```

Если корзина была пустой, две клавиатуры обойдутся в `300000` копеек. При повторном добавлении одного товара количество суммируется до 1 000 000 единиц включительно. До оформления товар можно удалить целиком командой `curl -X DELETE "$API/cart/items/1" -H "$AUTH"`. После оформления корзина очищается.

### Создание заказа напрямую

Используйте переменные `API` и `AUTH` из примера выше.

```bash
curl -i "$API/orders" -H "$AUTH" -H 'Content-Type: application/json' \
  -d '{"items":[{"name":"Mouse","quantity":2,"price":75000}]}'
```

Пример ответа `201 Created` для созданного заказа

```json
{
  "id": 1,
  "items": [{"name": "Mouse", "quantity": 2, "price": 75000}],
  "total_price": 150000,
  "status": "new",
  "created_at": "2026-05-20T10:00:00Z"
}
```

В прямом запросе клиент сам указывает название и цену. Нужна хотя бы одна позиция. Название не может быть пустым или состоять из пробелов. Количество и цена должны быть целыми и положительными. Сумма произведений `quantity × price` должна помещаться в `int64`.

### Статусы и ошибки

| Текущий статус | Следующий статус |
|---|---|
| `new` | `processing` или `cancelled` |
| `processing` | `completed` или `cancelled` |
| `completed`, `cancelled` | Изменения запрещены |

История начинается с `new`. Попытка повторить статус или перейти из `new` сразу в `completed` вернёт `409 Conflict`. История останется прежней.

```json
{"error":"status transition is not allowed","code":"INVALID_STATUS_TRANSITION"}
```

| HTTP | Причина |
|---|---|
| 400 | Ошибка в JSON, ID, позициях или названии статуса |
| 401 | Неверные данные для входа или ошибка проверки токена |
| 404 | Ресурс не найден или заказ принадлежит другому пользователю |
| 405 | Метод не поддерживается |
| 409 | Запрещённый переход статуса или пустая корзина |
| 500 | Внутренняя ошибка |
| 503, 504 | Сервис недоступен или истёк срок ожидания ответа |

## PostgreSQL и транзакции

Orders и Cart используют одну БД PostgreSQL 16 и работают со своими таблицами. При запуске они применяют миграции `*.up.sql` из каталога `migrations` в порядке имён файлов. Таблица `schema_migrations` хранит выполненные миграции. Транзакционная блокировка `pg_advisory_xact_lock` исключает одновременное применение. Обратные скрипты выполняются в порядке `002`, затем `001` и удаляют данные соответствующих таблиц.

- `orders` хранит владельца, статус, сумму и время создания. Индекс `(owner_name, id)` используется при выборке заказов владельца. Таблицы `order_items` и `order_history` связаны с заказом внешним ключом. Ключ `(order_id, position)` задаёт порядок записей.
- Создание заказа, позиций и первой записи истории проходит в одной транзакции. При смене статуса репозиторий (`internal/repository/postgres/order_repository.go`) блокирует строку через `SELECT … FOR UPDATE`, сверяет прежний статус и сохраняет изменение вместе с записью истории.
- `carts` хранит владельца и версию корзины, `cart_items` — товары и количество. При оформлении Cart блокирует корзину до ответа Orders. У каждого сервиса своя транзакция. Если Orders сохранил заказ, а Cart не получил ответ, повторите оформление **до изменения корзины**. Уникальный индекс `(owner_name, checkout_id)` позволит вернуть уже созданный заказ для той же версии корзины.

## Локальная разработка

Понадобятся Go 1.23+, Make и PostgreSQL. Dockerfile использует Go 1.25. Версии библиотек указаны в `go.mod`.

```bash
make env
docker compose stop api orders cart catalog
docker compose up -d --wait db
go mod download
```

В каждом из четырёх терминалов из каталога `CW-1` загрузите переменные командой `set -a; source .env; set +a`. Запустите по одному процессу в каждом терминале.

| Команда | Адрес по умолчанию при использовании `.env` |
|---|---|
| `SERVICE=orders go run ./cmd/api` | `127.0.0.1:50051` |
| `SERVICE=catalog go run ./cmd/api` | `127.0.0.1:50052` |
| `SERVICE=cart go run ./cmd/api` | `127.0.0.1:50053` |
| `make run` | `http://localhost:18080` |

При локальном запуске шлюз открывает `/docs` в браузере. В контейнере эта функция отключена.

| Переменная | Назначение |
|---|---|
| `POSTGRES_PASSWORD` | Пароль пользователя `orders` в Compose |
| `DATABASE_URL`, `TEST_DATABASE_URL` | Рабочая БД `orders` на порту 15432 и тестовая `orders_test` на 15433 |
| `JWT_SECRET` | Ключ подписи HS256 длиной от 32 байт |
| `DEMO_USERS` | Список пар `имя:пароль` через запятую |
| `HTTP_ADDR`, `OPEN_BROWSER` | Адрес шлюза и автоматическое открытие Swagger UI |
| `SERVICE`, `GRPC_ADDR` | Роль процесса и адрес прослушивания gRPC |
| `ORDERS_ADDR`, `CATALOG_ADDR`, `CART_ADDR` | Адреса внутренних сервисов для gRPC-клиентов |

Middleware (`internal/handler/middleware.go`) задаёт таймаут 15 секунд. Контекст HTTP-запроса передаётся через gRPC до SQL-запросов. При отключении клиента операции получают сигнал отмены. В JSON-логах есть `method`, `path`, `status`, `duration` и `request_id`. Идентификатор также возвращается в заголовке `X-Request-ID`.

При `SIGINT` или `SIGTERM` сервер прекращает принимать запросы и даёт активным операциям до 30 секунд на завершение. Затем закрываются соединения и пулы PostgreSQL.

## Тесты

Без `TEST_DATABASE_URL` тесты PostgreSQL пропускаются. Для полного запуска используйте отдельную БД с временным хранилищем. Каждый интеграционный тест создаёт собственную схему и удаляет её после проверки. Для `-race` нужен C-компилятор.

```bash
make env
set -a
source .env
set +a
docker compose --profile test up -d --wait test-db
go test -count=1 ./internal/service
go test -count=1 ./internal/handler
make integration
go test -count=1 -race -cover ./...
go vet ./...
go build ./...
docker compose --profile test stop test-db
```

| Уровень | Что проверяется |
|---|---|
| Модульные (`internal/service/order_service_test.go`) | Валидация, сумма, допустимые переходы и история |
| HTTP API (`internal/handler`) | Маршруты, JSON, коды ошибок, логи и проверка JWT |
| PostgreSQL (`internal/repository/postgres/order_repository_test.go`) | Миграции и откат, транзакции, конкурентные обновления, отмена запросов |
| gRPC с PostgreSQL (`internal/repository/postgres/shop_test.go`) | Корзина, изоляция заказов и повтор оформления одной версии корзины |
