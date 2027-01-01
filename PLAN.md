# План: сбор метрик (Prometheus) для nikitaredko-site

## Цель

Добавить сбор метрик бэкенда и фронтенда в формате Prometheus, чтобы можно было
проводить агрегированную аналитику (нагрузка, latency, кэш, ошибки, web vitals,
просмотры страниц). Эндпоинт `/metrics` закрывается авторизацией.

**Обсуждённые решения:**
- Формат — pull-модель Prometheus (обычные счётчики, без сырого event-store).
- Фронтенд не скрапится напрямую → события отправляются на приёмный эндпоинт
  бэкенда, который превращает их в Prometheus-счётчики.
- `/metrics` под авторизацией; при отсутствии токена эндпоинт fail-closed (503).
- Кардинальность label-значений ограничена (шаблоны маршрутов, whitelist событий).

## Архитектура

```mermaid
graph LR
    A[Vue SPA] -->|POST /api/collect события| B[Gin backend]
    B -->|инкремент счётчиков| C[Prometheus registry]
    P[Prometheus] -->|scrape GET /metrics + auth| B
    G[Grafana] --> P
```

- Бэкенд отдаёт `/metrics` (Prometheus-формат) под auth.
- Prometheus (на домашнем ПК) скрапит публичный `/metrics` на домене
  (`https://nikitaredko.ru/metrics`) по Bearer-токену.
- Фронтенд шлёт события на `POST /api/collect`; бэкенд инкрементит счётчики.
- Grafana читает Prometheus для дашбордов.

## Бэкенд

### Зависимость
- `github.com/prometheus/client_golang` (в `backend/go.mod`).

### Пакет метрик (новый, например `backend/metrics/`)
Реестр + набор метрик:

**HTTP (через gin middleware):**
- `http_requests_total{route,method,status}` — counter
- `http_request_duration_seconds{route,method}` — histogram
- `http_requests_in_flight{route}` — gauge

**Кэш:**
- `cache_hits_total`, `cache_misses_total` — counter

**Rate-limiter:**
- `rate_limited_total{limiter}` — counter

**Вебхук Outline:**
- `webhook_total{status}` — counter (success/failure)

**Прокси аттачментов:**
- `attachment_proxy_total{status}` — counter, плюс байты (histogram/counter)

**Фронтенд-события (через `/api/collect`):**
- `page_views_total{route}` — counter (route = шаблон, не сырой URL)
- `web_vitals_lcp_seconds`, `web_vitals_cls`, `web_vitals_inp_seconds`,
  `web_vitals_ttfb_seconds` — histogram/gauge
- `js_errors_total{type}` — counter
- `custom_events_total{name}` — counter (имя из whitelist)

### Middleware
- HTTP-метрики пишутся по **шаблону маршрута** (`c.FullPath()`), а не по сырому
  URL — иначе кардинальность раздувается на id статей.

### Приёмный эндпоинт `POST /api/collect`
- За существующим `middleware.IPRateLimiter` (отдельный лимит для collect).
- Валидация: whitelist имён событий, нормализация route → шаблон, ограничение
  размера тела.
- Инкремент соответствующих счётчиков.
- Ответ 204 (или минимальный JSON).

### Маршрут `GET /metrics`
- Auth middleware (см. раздел «Авторизация»).
- `promhttp.Handler()` для отдачи реестра.

## Авторизация `/metrics`

- Токен из env: `METRICS_TOKEN`. Генерация: `openssl rand -hex 32`
  (64 hex-символов = 256 бит, криптографически стойкий; лучше ручного пароля).
- Проверка в middleware: заголовок `Authorization: Bearer <METRICS_TOKEN>`.
  **Выбран Bearer-токен** (basic auth не используем).
- **Fail-closed по образцу `OUTLINE_WEBHOOK_SECRET`**: если `METRICS_TOKEN` не
  задан — `/metrics` отвечает 503 и не отдаёт данных (тот же паттерн, что у
  вебхука в `main.go`).
- В Prometheus scrape-конфиге — `authorization.credentials` с тем же токеном.

## Фронтенд

### Зависимость
- `web-vitals` (LCP, CLS, INP, TTFB).

### Мини-модуль аналитики (новый, например `src/services/analytics.ts`)
- Просмотры страниц: хук `afterEach` в vue-router → событие `page_view`.
- JS-ошибки: `window.onerror` / `unhandledrejection` → счётчик.
- Web Vitals: библиотека `web-vitals` → отправка метрик.
- Кастомные события: использование поиска, клики по статьям, внешние ссылки.

### Доставка
- Батчинг (раз в N секунд / при `visibilitychange`).
- Отправка через `navigator.sendBeacon` или `fetch` с `keepalive`, чтобы не
  терять события при уходе со страницы.
- Endpoint настраивается через env (Vite), по умолчанию `/api/collect`.

## Инфраструктура

### Prometheus
- Scrape-конфиг с auth-токеном, job для приложения.
- Хранение локально. **Retention: 90 дней** + страховочный лимит по размеру:
  `--storage.tsdb.retention.time=90d --storage.tsdb.retention.size=2GB`.
  Для личного сайта 90 дней — единицы/десятки МБ, не гигабайты.

### Grafana — сразу (в одном compose с Prometheus на домашнем ПК)
- Дашборды поверх Prometheus; поднимаем сразу, чтобы видеть метрики с первого
  дня.
- UI на `127.0.0.1` домашнего ПК (или за прокси с паролем, если нужен доступ
  снаружи).

### Размещение — РЕШЕНО: Prometheus + Grafana на домашнем ПК
- Prometheus и Grafana поднимаются на домашнем ПК отдельным docker-compose,
  **не** в compose сервера.
- **Способ доступа к `/metrics` — публичный маршрут на домене**
  (`https://nikitaredko.ru/metrics`) под Bearer-токеном. Это проще, чем
  SSH/VPN: не нужно держать туннель, Prometheus скрапит домен напрямую.
- Reverse-proxy (nginx/caddy) проксирует `/metrics` в приложение; приложение
  проверяет Bearer-токен.
- **Альтернатива (более приватный, но сложнее):** Tailscale/WireGuard или
  SSH-туннель — если не хочется публиковать `/metrics` вообще.
- **Осознанный компромисс:** при выключенном/спящем домашнем ПК скрап не
  происходит — в данных будут пропуски.

## Безопасность и кардинальность

- `/metrics` публикуется на домене, но **только под Bearer-токеном**. Риск —
  утечка токена = раскрытие операционной телеметрии (маршруты, ошибки,
  нагрузка); критичности низкая, но токен должен быть стойким.
- Токен: длинная случайная строка (≥32 байт, генерировать `openssl rand`),
  только в env, не логировать (gin.Logger пишет путь/метод/статус, не заголовки).
- Только HTTPS (токен в заголовке по TLS).
- Опционально: rate-limit на `/metrics` и логирование неудачных auth.
- Label-значения ограничены: шаблоны маршрутов, whitelist имён событий, коды
  статусов. Без user-id и сырых URL с параметрами.
- Reverse-proxy проксирует `/metrics` в приложение (приложение само проверяет
  токен); не кэшировать ответ.

## Что ещё нужно поправить в проекте

1. **`backend/.env.example`** — добавить `METRICS_TOKEN` (и описание). Файл
   существует; структуру примера дублирует README.
2. **`README.md`** — раздел «Конфигурация» (L183–252): добавить `METRICS_TOKEN`;
   добавить раздел про метрики (как поднять Prometheus/Grafana, как скрапить).
3. **`docker-compose.yml` (сервер)** — Prometheus/Grafana туда НЕ добавляем
   (они на домашнем ПК). На сервере нужно только `/metrics` + `METRICS_TOKEN`.
   Для домашнего ПК — отдельный compose (prometheus + grafana сразу).
4. **`prometheus.yml`** — новый файл (на домашнем ПК): scrape-конфиг с
   `authorization.credentials` (Bearer-токен), target — `https://nikitaredko.ru/metrics`.
5. **`backend/go.mod` / `go.sum`** — добавить `prometheus/client_golang`.
6. **`package.json` / `package-lock.json`** — добавить `web-vitals`.
7. **Продакшен-окружение** — `METRICS_TOKEN` должен передаваться через systemd
   `EnvironmentFile=` или Docker `env_file`/`environment` (в проде бэкенд не
   читает `.env` через godotenv — см. README L189). Обновить `deploy.yml` /
   описание деплоя при необходимости.
8. **Reverse-proxy (nginx/caddy)** — проксировать `/metrics` в приложение
   (auth проверяет само приложение по Bearer-токену); не кэшировать. Конфиг
   вне репозитория, зафиксировать в README.
9. **CI (`.github/workflows/`)** — новые зависимости и код должны проходить
   обязательные проверки: `go test ./...`, `go vet ./...`, `npm run test`,
   `npm run lint`, `npm run format:check`, `npm run build`. `dependabot.yml`
   подхватит новые deps; `codeql.yml` / `security-scan.yml` / `trivy.yaml`
   просканируют их (prometheus/client_golang и web-vitals — авторитетные пакеты).
10. **Тесты** — backend: тесты metrics middleware, auth `/metrics` (fail-closed),
    валидации `/api/collect` (в проекте сильная тест-культура, много `*_test.go`).
    Frontend: тесты модуля аналитики в `src/__tests__`.
11. **`.gitignore`** — если Prometheus/Grafana используют bind-mount volumes,
    исключить данные из git.

## Принятые решения

1. **Prometheus + Grafana — на домашнем ПК** (отдельный docker-compose).
2. **Доступ к `/metrics` — публичный маршрут на домене** под Bearer-токеном
   (проще, чем SSH/VPN). Альтернатива — Tailscale/SSH-туннель, если не хотим
   публиковать.
3. **Auth `/metrics` — Bearer-токен** (`METRICS_TOKEN`), генерация
   `openssl rand -hex 32` (64 символа).
4. **Retention Prometheus — 90 дней** + страховочный лимит по размеру (2GB).
5. **Конфиг домашнего ПК — локально, вне репозитория** (токен не светится в git).

Открытых вопросов нет — можно начинать реализацию.

## Проверки перед PR (по правилам проекта)

- Backend: `cd backend && go test ./...`, `cd backend && go vet ./...`
- Frontend: `npm.cmd run test`, `npm.cmd run lint`, `npm.cmd run format:check`,
  `npm.cmd run build`
- PR оформлять по `.github/pull_request_template.md`, ветка отдельная
  (не пушить в `main`), Conventional Commits.