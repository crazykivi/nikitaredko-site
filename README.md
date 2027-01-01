# nikitaredko-site

[![Build Status](https://github.com/crazykivi/nikitaredko-site/actions/workflows/test.yml/badge.svg)](https://github.com/crazykivi/nikitaredko-site/actions/workflows/test.yml)
![Go Version](https://img.shields.io/badge/Go-1.27-00ADD8?style=flat-square&logo=go)
![Vue Version](https://img.shields.io/badge/Vue-3.x-42b883?style=flat-square&logo=vue.js)
![License](https://img.shields.io/badge/License-Apache%202.0-blue?style=flat-square)
![PWA](https://img.shields.io/badge/PWA-Ready-5A0FC8?style=flat-square&logo=pwa)
![Android](https://img.shields.io/badge/Android-Capacitor-3DDC84?style=flat-square&logo=android)
[![codecov](https://codecov.io/gh/crazykivi/nikitaredko-site/branch/main/graph/badge.svg)](https://codecov.io/gh/crazykivi/nikitaredko-site)
[![CodeQL](https://github.com/crazykivi/nikitaredko-site/actions/workflows/codeql.yml/badge.svg)](https://github.com/crazykivi/nikitaredko-site/actions/workflows/codeql.yml)
[![Secret Scanning](https://img.shields.io/badge/secrets-gitleaks-brightgreen?style=flat-square)](https://github.com/gitleaks/gitleaks)

Персональный сайт, портфолио и технический блог. Проект демонстрирует подход к разработке современного веб-приложения с использованием **Vue 3** на фронтенде и **Go** на бэкенде. Реализована поддержка PWA, нативная сборка под Android через Capacitor, автоматизированный CI/CD и полная типизация кода.

🌐 **Демо:** [nikitaredko.ru](https://nikitaredko.ru)

---

## 📖 О проекте

Сайт построен по архитектуре **SPA (Single Page Application)**: для краулеров и AI-агентов бэкенд выполняет prerender-инъекцию SEO-тегов и статического контента в HTML-оболочку (это не SSR). Основные фокусы проекта:
- **Производительность:** минимальный размер бандла, кэширование, серверное уменьшение слишком больших изображений (прокси через бэкенд даунскейлит JPEG/PNG шире `IMAGE_MAX_WIDTH`, по умолчанию 1600px).
- **Надежность:** юнит-тесты на фронтенде и бэкенде, валидация данных.
- **Мобильность:** поддержка установки как приложение (PWA) и нативная сборка для Android.
- **Безопасность:** защита от XSS при рендеринге пользовательского контента, строгая конфигурация CORS.

## ✨ Особенности

- **Markdown-движок:** рендеринг статей с поддержкой кастомных контейнеров, подсветкой синтаксиса и безопасной очисткой HTML (DOMPurify).
- **PWA & Offline:** Service Workers, precache статики, манифест приложения.
- **Нативный Android:** автоматическая генерация APK через GitHub Actions и Capacitor.
- **Комментарии:** интеграция с GitHub Discussions через Giscus (для комментариев и реакций нужна учётная запись GitHub; анонимные читатели не могут ни писать, ни реагировать).
- **Адаптивная типографика:** кастомизированный дизайн на базе Tailwind CSS.
- **Строгая типизация:** TypeScript на фронтенде (кроме `public/theme-init.js` и Node-скриптов `scripts/*.mjs`) и строгая валидация на бэкенде.
- **Security-заголовки:** CSP, HSTS, Permissions-Policy и др. (цель — A+ на [observatory.mozilla.org](https://developer.mozilla.org/en-US/observatory)) — при этом полностью совместимы с мобильным приложением (см. [ниже](#-почему-security-заголовки-не-мешают-мобильному-приложению)).

## 🛠 Технологический стек

| Категория | Технологии |
| :--- | :--- |
| **Фронтенд** | Vue 3 (Composition API), Vite 8, TypeScript, Vue Router |
| **Стилизация** | Tailwind CSS (Typography), PostCSS |
| **Контент** | Markdown-it, DOMPurify, Highlight.js |
| **Бэкенд** | Go 1.27, Gin, go-cache, godotenv |
| **Мобильная сборка** | Capacitor 8 (Android) |
| **Тестирование** | Vitest, Vue Test Utils, Happy DOM, Go `testing` |
| **DevOps** | GitHub Actions, Docker, Nginx |

## 🚀 Быстрый старт

### Требования
- **Node.js:** 20.19+ или 22.12+ (требование Vite 8, зафиксировано в `engines`)
- **Go:** 1.27+
- **npm** или **pnpm**

### Установка

1. Клонируйте репозиторий:
   ```bash
   git clone https://github.com/crazykivi/nikitaredko-site.git
   cd nikitaredko-site
   ```

2. Установите зависимости фронтенда:
   ```bash
   npm ci
   ```

3. Настройте переменные окружения (см. раздел ниже).

### Запуск в режиме разработки

**Фронтенд:**
```bash
npm run dev
```
*Приложение будет доступно по адресу `http://localhost:5173`*

**Бэкенд:**
```bash
cd backend
go run .
```
*API будет доступен по адресу `http://localhost:8080`*

## 📦 Сборка и тестирование

### Фронтенд
```bash
npm run test          # Запуск юнит-тестов
npm run test:watch    # Режим наблюдения
npm run test:coverage # Отчет о покрытии кода
```

### Бэкенд
```bash
cd backend
go test ./...                             # Запуск всех тестов
go test ./... -v                          # Запуск с подробным выводом (verbose)
go test ./... -coverprofile=coverage.out  # Генерация профиля покрытия
go tool cover -html=coverage.out          # Визуализация покрытия в браузере
```

### Продакшен сборка
```bash
npm run build:local   # Сборка dist/ + автоматическое копирование в backend/dist/
```
*Или через Makefile: `make build`. Результат — собранный фронтенд в `backend/dist/`, готовый к запуску через Go-сервер (`make serve`).*

## Makefile

Все основные команды продублированы в `Makefile` — см. `make help`:

| Команда | Что делает |
| :--- | :--- |
| `make help` | Показать список всех таргетов (выполняется по умолчанию) |
| `make install` | `npm ci` + `go mod download` |
| `make dev-frontend` | Vite dev-сервер (`http://localhost:5173`) |
| `make dev-backend` | Go API-сервер (`http://localhost:8080`) |
| `make build` | Сборка фронтенда + копирование `dist/` → `backend/dist/` |
| `make copy-dist` | Копирование `dist/` → `backend/dist/` без пересборки |
| `make serve` | Сборка всего + запуск Go-сервера (API + статика) |
| `make test` | Тесты фронтенда (Vitest) и бэкенда (`go test`) |
| `make test-frontend` | Только тесты фронтенда |
| `make test-backend` | Только тесты бэкенда |
| `make test-coverage` | Тесты фронтенда с отчётом покрытия |
| `make fmt` | `gofmt` + `go vet` |
| `make clean` | Удалить `dist/`, `backend/dist/` и собранный бинарь |
| `make docker-build` | Сборка Docker-образа |
| `make docker-up` | Запуск через Docker Compose |
| `make docker-down` | Остановка контейнера |
| `make android` | Добавить android-платформу (`npx cap add android`, пропускается, если уже добавлена) |
| `make apk` | Сборка Android-ассетов + `cap sync` (автоматически добавит платформу) |
| `make cap-open` | Открыть Android-проект в Android Studio (автоматически добавит платформу) |

> Копирование выполняется кроссплатформенно через Node-скрипт (`scripts/copy-dist.mjs`), поэтому работает одинаково на Windows, Linux и macOS.

### Сборка для Android
```bash
npm run build:android # Сборка ассетов с абсолютными путями к API
npm run cap:sync      # Синхронизация с нативным проектом
npm run cap:open      # Открытие в Android Studio
```

### Непрерывная интеграция (CI)
В GitHub Actions настроен обязательный прогон тестов:

* `go test ./...` — падение билда при ошибках в Go-коде.
* `npm run test` — падение билда при ошибках во фронтенде.

## 🏗 Архитектура и структура проекта

```
.
├── .github/workflows/   # CI/CD: деплой, генерация и публикация APK
├── assets/              # Исходники иконок для генерации нативных ресурсов
├── backend/             # Go-сервер (API + раздача статики)
│   ├── cache/           # In-memory кэширование и обработка вебхуков Outline
│   ├── handlers/        # HTTP-обработчики (API, RSS, Sitemap, парсинг Markdown)
│   ├── middleware/      # Middleware (per-IP rate limiting и др.)
│   ├── .env.example     # Шаблон переменных окружения
│   ├── go.mod           # Зависимости Go
│   └── main.go          # Точка входа, инициализация Gin и роутов
├── public/              # Статика: favicon, PWA иконки
├── src/                 # Vue 3 приложение
│   ├── components/      # Переиспользуемые компоненты
│   ├── views/           # Страницы приложения
│   ├── router/          # Маршрутизация
│   ├── composables/     # Хуки и логика
│   └── styles/          # Глобальные стили (Tailwind, markdown, minecraft)
├── scripts/             # Кроссплатформенные Node-скрипты (копирование dist, clean)
├── Makefile             # Таргеты: build, serve, test, docker, apk (make help)
├── vite.config.ts       # Конфигурация Vite и PWA
├── capacitor.config.ts  # Настройки Capacitor
└── package.json         # Скрипты и зависимости
```

**Как это работает:**
1. **Разработка:** Фронтенд работает через Vite dev-сервер с проксированием запросов на Go-бэкенд.
2. **Продакшен:** Go-сервер (на базе Gin) обслуживает как REST API, так и статические файлы, собранные из Vue-приложения (при условии их наличия в `backend/dist/`).
3. **Мобильная версия:** При сборке под Android в конфиг внедряются абсолютные пути к API, а PWA-плагины отключаются, чтобы избежать конфликтов в WebView.

## ⚙️ Конфигурация (Переменные окружения)

### Локальная разработка
В режиме локальной разработки файл `.env` должен находиться **только** в директории `backend/`. Скопируйте `.env.example` в `backend/.env` и заполните его своими данными. Фронтенд использует переменные, внедряемые Vite на этапе сборки, либо проксирует запросы к бэкенду.

### Продакшен-сервер
В production (`GIN_MODE=release` или `PRODUCTION=true`) бэкенд не читает `.env`-файл через godotenv: переменные должны быть переданы окружением процесса (systemd `EnvironmentFile=`, Docker `env_file`/`environment`). Внешний `.env`-файл нужно подключать средствами systemd или Docker — бэкенд сам его не ищет.

**Пример структуры `.env` (для локальной `backend/.env`):**
```env
# Nikita Redko Personal Site — Backend Configuration
# ИНСТРУКЦИЯ:
# 1. Скопируй этот файл: cp .env.example .env
# 2. Заполни значения своими данными
# 3. Файл .env НЕ должен попадать в git (уже в .gitignore)

# Outline CMS

# Базовый URL вашего Outline-инстанса (без слэша на конце)
OUTLINE_API_URL=https://your-outline-instance.example.com

# API-ключ для доступа к Outline
OUTLINE_API_KEY=ol_api_xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx

# Разрешённые коллекции (через запятую).
OUTLINE_ALLOWED_COLLECTIONS=Гайды,Новости,Мысли

# Секрет для вебхуков от Outline. ОБЯЗАТЕЛЕН в продакшене: без вебхука
# скрытые/черновые статьи живут в списках, RSS, sitemap и prerender
# до истечения CACHE_TTL_MINUTES (30 минут).
OUTLINE_WEBHOOK_SECRET=your-webhook-secret-here

# ID документов со статическими страницами (опционально; оставьте пустыми,
# чтобы бэкенд искал документы по заголовку "About" / "Uses")
# ABOUT_DOCUMENT_ID=
# USES_DOCUMENT_ID=

# Cache
CACHE_TTL_MINUTES=30

# Images
# Максимальная ширина проксируемых изображений: более широкие JPEG/PNG
# уменьшаются на бэкенде. По умолчанию 1600.
IMAGE_MAX_WIDTH=1600

# RSS & SEO
SITE_TITLE=Nikita Redko — Блог
SITE_DESCRIPTION=Статьи о разработке, проектах и мыслях вслух
# Канонический URL сайта (без слэша на конце) для RSS/sitemap/OG.
# Если не задан — берётся схема и хост запроса, а кэш фидов изолируется по хосту.
SITE_URL=https://nikitaredko.ru

# Server & HTTP
PORT=8080
ALLOW_CORS=http://localhost:5173,http://localhost:3000,https://localhost,https://your-domain.com
# Доверенные прокси для gin.ClientIP(). В проде за docker-bridge nginx контейнер
# видит source IP 172.x.0.1 — без этой настройки все пользователи делят один
# IP и один бакет rate-limit. При network_mode: host укажите 127.0.0.1.
TRUSTED_PROXIES=172.16.0.0/12

# Раздавать ли собранную статику из ./dist через Go-сервер
SERVE_STATIC=true

# Runtime
GIN_MODE=release
```

> **Важно:** Никогда не коммитьте файлы `.env` с реальными секретами в репозиторий.

## 📱 Мобильное приложение (Android)

Проект поддерживает автоматическую генерацию APK файла. 
При создании релиза на GitHub, пайплайн CI/CD:
1. Собирает фронтенд с флагом `CAPACITOR_BUILD=true`.
2. Синхронизирует ассеты с нативным проектом.
3. Компилирует APK.
4. Прикрепляет артефакт к релизу.

### Почему security-заголовки не мешают мобильному приложению?

Изначально security-заголовки были убраны из-за опасений сломать APK. На практике это было не нужно: **WebView Capacitor грузит HTML локально из APK** (`webDir: dist`), а с сервера приложение только делает `fetch` за JSON. Поэтому:

- **CSP, HSTS, X-Frame-Options и т.п.** браузер применяет к документам, пришедшим с сервера. Локально загруженный в WebView HTML эти заголовки просто не получает — им нечего применять.
- Мобильному приложению для общения с API нужен был не отказ от заголовков, а **CORS-разрешение**: origin WebView Capacitor (`https://localhost`, т.к. `androidScheme: "https"`) добавлен в дефолтный список CORS в `backend/main.go` и может задаваться через `ALLOW_CORS` в `.env`.

**Как это работает:**

| Заголовок | Сайт (браузер) | Приложение (APK) |
| :--- | :--- | :--- |
| CSP / X-Frame-Options / Permissions-Policy | применяются | WebView получает локальный HTML — заголовки не приходят |
| HSTS | применяется (только по HTTPS) | не приходит, т.к. WebView не грузит страницы с сервера |
| CORS | ограничивает кросс-доменные запросы | origin `https://localhost` явно разрешён |

> ⚠️ **Примечание:** раньше заголовки были отключены полностью — это не лучшая практика: сайт оставался без защиты от XSS-инъекций, кликджекинга и MIME-sniffing. Сейчас включён полный набор, а совместимость с APK решена правильным способом — через CORS.

### Проверка

Сканер [Mozilla HTTP Observatory](https://developer.mozilla.org/en-US/observatory) оценивает набор заголовков сайта. Запуск сканирования: `https://developer.mozilla.org/en-US/observatory/analyze?host=nikitaredko.ru`.
![Mozilla Observatory: рейтинг A+](.github/docs/observatory-a-plus.png)

## 📄 Лицензия

Проект распространяется под лицензией **Apache-2.0**. Подробности в файле `LICENSE`.

## 👤 Автор

**Nikita Redko**
- Сайт: [nikitaredko.ru](https://nikitaredko.ru)
- GitHub: [crazykivi](https://github.com/crazykivi)