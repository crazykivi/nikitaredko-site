# План работ по сайту (nikitaredko-site)

План разбит на батчи. Каждый батч = отдельная ветка → коммит → пуш → PR.
Формат PR — на русском (см. пример в истории). Коммиты — conventional commits на английском.

**Не трогать:** webhook (HMAC + constant-time + replay-окно + fail-closed + лимит тела), security headers,
singleflight в docs/collections/OG — всё это уже хорошо.

## Текущий статус

- ✅ **PR 1 — P0 бэкенд**: готово, ветка `fix/backend-p0-bugs` (коммит `29b9573`), `go test ./...` и `go vet ./...` pass.
  Исправлено: переполнение пагинации фида, потеря внуков в дереве статей, UTF-8 em dash, пагинация Outline,
  access-логи в проде, compose PORT-ловушка. В прод-`.env` выставить `TRUSTED_PROXIES=172.16.0.0/12` (или `network_mode: host`).
- ✅ **Лайтбокс + ленивая загрузка картинок статей**: смержено в `main` (PR #126, тег v0.9.0).
- ✅ **PR 2 — Надёжность бэкенда (cachedFetch + consistency)**: готово, ветка `fix/backend-reliability`.
  Дженерик `cachedFetch[T]` (кэш + singleflight + stale-fallback) заменил ~250 строк дублируемого
  cache+singleflight+corruption-retry в articles (`fetchCollectionsMap`/`fetchAllDocs`/`getSearchIndex`/`getPublicArticles`)
  и добавил singleflight + stale-fallback в about/uses. `GetPublicArticle` возвращает копию вместо указателя
  в кэшируемый слайс. `go test ./...` и `go vet ./...` pass.
- ✅ **Контроль доступа about/uses**: готово, ветка `fix/backend-access-control` (стек на `fix/backend-reliability`).
  `loadAbout`/`loadUses` теперь проходят через `canServeDocument` (скрытые/черновики/не-в-allowlist → 404), по заголовку
  берётся самый свежий документ (updatedAt, fallback createdAt), ошибки обёрнуты `%w`, клиенту уходит generic-сообщение
  (502 вместо 500/утечки внутренних ошибок), ошибка unmarshal больше не глотается в 404. `go test ./...` и `go vet ./...` pass.
- ✅ **Остаток бэкенд-надёжности**: готово, ветка `fix/backend-hardening` (стек на `fix/backend-stale-eviction`, PR #137).
  stale-eviction, GetArticle singleflight, таймауты http.Server, soft-404, cache-политики, attachments, golangci-lint в CI.
- ✅ **PR #146 — фиксы безопасности статей и лент** (ветка `fix/1`, коммит `d4f3adf`): валидация id и негативный кэш 404 в `GetArticle`, ревалидация статьи из кэшированного списка в `ResolveArticlePage`, ограничение host-вариантов кэша RSS/sitemap (≤8), предупреждение про обязательный `OUTLINE_WEBHOOK_SECRET` в README. Тесты — `backend/handlers/security_regressions_test.go`; `go test ./...`, `go vet ./...`, `npm run test` pass.
- ⏭️ **Следующая задача — PR 3** (распил раздутых файлов), затем PR 4 (фронтенд).

### Ревью PR #137 / #138 (P1–P6 + мелочи)

- [x] **P1 — cache-hit ревалидация ходила в Outline на каждый запрос**: `a4a6121` — per-article `verifiedAt`
      с окном 30с, singleflight `verify:<key>`, бэкофф при недоступности Outline (отдаём кэш); тесты
      `TestGetArticle_HitRevalidationThrottled`, `TestGetArticle_HitRevalidationSingleflightAndBackoff`.
- [x] **P2 — скрытая/удалённая статья воскресала из stale**: `47476d6` — `ErrOutlineNotFound` на hit-revalidation
      и на miss вытесняет fresh+stale и сбрасывает `verifiedAt`; stale используется только при недоступности
      Outline; тесты `TestGetArticle_HitRevalidationEvictsUnservable`, `TestGetArticle_MissNotFoundEvictsStale`,
      `TestGetArticle_StaleFallback` (404 не маскируется stale).
- [x] **P3 — `WriteTimeout` 15с обрывал скачивание больших вложений**: `053e1de` — `WriteTimeout` 3м
      (хватает на 120с клиентского таймаута + 50 МБ ответа); тест `TestNewHTTPServerTimeouts`.
- [x] **P4 — мягкие 404/амплификация на `/articles/<id>`**: `2a7849b` — валидация id
      (`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`, без `..`), ветка `/articles/<id>` раньше dotted-path,
      singleflight и негативный кэш 404 на 60с; `553011e` — негативный кэш ограничен 1024 записями;
      тесты в `main_test.go` и `articles_http_test.go`.
- [x] **P5 — установка golangci-lint из исходников в CI и PR на стековые ветки без тестов**: `9c93e6d` —
      официальный `golangci/golangci-lint-action@v10.0.0` (`version: v2.16.0`, `working-directory: backend`),
      убран фильтр `pull_request.branches`, добавлен завершающий newline в `backend/.golangci.yml`.
- [x] **P6 — вебхук сбрасывал весь контент при изменении одной статьи**: `c192ade` (PR #137) —
      `InvalidateDocument` чистит только `article_<id>`, `og_<id>` и производные ключи списков/поиска/RSS/sitemap/
      about/uses, сохраняя вложения и остальные статьи; события коллекций/без id/неизвестные — `FlushContent`.
- [x] **Мелочь — лимит поиска в байтах и отсутствие `maxlength` у поля**: `de414c6` — `utf8.RuneCountInString`,
      `maxlength="200"`; тесты на кириллицу/эмодзи и компонентный тест.
- [x] **Мелочь — общий маркер `проект` перебивал явные типы стадий**: `b5047d4` — порядок правил
      «специфичные маркеры → work → общий `проект`», тесты на «Работа над проектом», «учебный проект»,
      «open source проект», «фриланс-проект», «личный проект».
- [x] **Мелочь — ожидание семафора декодирования изображений без таймаута**: `ba97b96` — `optimizeImage(ctx, ...)`
      ждёт слот не дольше 5с или до отмены контекста, при таймауте отдаёт оригинал; детерминированный тест
      с отменённым контекстом.
- [x] **Мелочь — 401/403 Outline проксировались клиенту как есть**: `6c34392` — ошибки авторизации апстрима
      для вложений маппятся в 502, 404 проксируется; тесты обновлены.
- [x] **Мелочь — `isDraft` больше не смотрит на `[draft]`/`[wip]` в теле**: **не баг, проверено** — маркеры
      убраны намеренно (`678a7e7`), чтобы статья про фичу не скрывала себя; существующие документы Outline
      с такими маркерами в теле нужно один раз проверить вручную в проде.
- [x] **Мелочь — ключи кэша RSS/sitemap зависят от хоста при пустом `SITE_URL`**: **не баг, проверено** —
      изоляция по хосту намеренная; в проде задать канонический `SITE_URL` (см. план на завтра).

### План на завтра

1. Дождаться CI на PR остатка бэкенд-надёжности; красный — чинить в `fix/backend-hardening`.
2. Отложенный EXIF orientation при ресайзе аттачментов (нужна зависимость goexif) — follow-up из батча attachments.
3. Прод: настроить вебхук в Outline (URL `/api/webhook/outline` + `OUTLINE_WEBHOOK_SECRET`), `SITE_URL` для фидов.
4. Следующий батч — PR 3 (распил файлов) — только по команде.

---

## PR 1 — P0: реальные баги бэкенда + эксплуатационные грабли ✅ ГОТОВО

- [x] **Паника в пагинации фида** (`handlers/articles.go`, `GetArticlesFeed`): `page=MaxInt64` → `(page-1)*limit`
      переполняет int64 → отрицательный срез → паника → 500. Фикс: после получения `total` вычислить `maxPage`,
      при `page > maxPage` вернуть пустую страницу (сохранить семантику «страница за концом → пусто», как в тестах).
- [x] **Потеря внуков в дереве статей** (`handlers/articles.go`, `buildArticleTree`): `append(parent.Children, *article)`
      копирует заголовок слайса Children (len=0) → внуки глубже 2 уровней теряются; Level считается в порядке docs
      (ребёнок раньше родителя → неверный уровень). Фикс: строить дерево на `map[string]*node`, цеплять детей указателями,
      материализовать рекурсивно в конце, Level — по глубине от корня.
- [x] **UTF-8 баг в `extractStackItem`** (`handlers/about.go`): у сепаратора `" — "` захардкожен `len: 3`, а в байтах 5 →
      `txt[idx+3:]` режет посреди руны → Description начинается с `0x94` → невалидный JSON. Фикс: убрать поле `len`,
      резать `txt[idx+len(sep):]`.
- [x] **Outline без пагинации** (`handlers/articles.go`, `fetchCollectionsFromAPI` / `fetchDocsFromAPI`): один вызов
      `limit: 100` без offset-цикла → при >100 статей старые молча исчезают из выдачи/RSS/sitemap. Фикс: цикл
      `offset += limit`, пока не вернулось меньше limit (+ защита от бесконечного цикла). Проверено по исходникам
      Outline: API отдаёт `{ok, data, pagination}`, поддерживает `offset`, `maxLimit=100`.
- [x] **Логи в проде** (`main.go`, `loadConfig`): `gin.DefaultWriter = io.Discard` при release → access-логов нет.
      Фикс: убрать Discard (логи в stdout).
- [x] **compose PORT-ловушка** (`docker-compose.yml`): `ports: "${PORT:-8080}:8080"` + `env_file` пробрасывает PORT
      внутрь → при PORT≠8080 сервер слушает новый порт, а маппинг смотрит в 8080 → connection refused.
      Фикс: `ports: "${PORT:-8080}:${PORT:-8080}"`.
- [x] **TRUSTED_PROXIES** (эксплуатация): в проде за docker-bridge nginx → контейнер видит source IP `172.x.0.1`,
      gin не доверяет прокси → `ClientIP()` один для всех → весь сайт делит бакет rate-limit. Действие: в прод `.env`
      проставить `TRUSTED_PROXIES=172.16.0.0/12` (или `network_mode: host`). Код уже читает переменную — правка в конфиге.

Тесты: пагинация (overflow + за концом), дерево (внуки + уровень при ребёнке раньше родителя), em dash (сепаратор
`" — "` в обычном тексте), пагинация Outline (offset-цикл на mock с учётом offset).

## PR 2 — Надёжность бэкенда (cachedFetch + consistency)

> ✅ Этот PR: дженерик `cachedFetch[T]` для articles + about/uses и копия в `GetPublicArticle`. Остальные пункты
> секции — follow-up PR'ы.

- [x] Дженерик `cachedFetch[T any](c *cache.Cache, sf *singleflight.Group, key string, load func() (T, error)) (T, error)`
      вместо ~250 строк дублируемого cache+singleflight+corruption-retry (`fetchCollectionsMapSafe`, `fetchAllDocsSafe`,
      `getSearchIndex`, `getPublicArticles` + упрощённые копии в loadAbout/loadUses). Stale-fallback приезжает бесплатно
      в about/uses. _RSS/sitemap — отдельный follow-up (связка baseURL с кэш-ключом)._
- [x] Stale-eviction: `FlushContent` не трогает stale-карту → удалённая статья воскресает из stale при недоступном Outline.
      _Сделано в `fix/backend-stale-eviction`: `FlushContent` чистит stale-копии (кроме вложений); тесты
      `TestCache_FlushContentClearsStale` + `TestGetArticle_StaleEvictionOnFlushContent`._
- [x] Опубликованная статья не исчезала со страницы после снятия с публичного доступа: cache-hit ветка
      `GetArticle` не ревалидировала доступ (спрятанная статья отдаётся из кэша до истечения TTL) + зависимость
      от вебхука. _Сделано в `fix/backend-hardening` (`ab2bc35`): ревалидация через `isArticleServable` в
      cache-hit ветке; тест `TestGetArticle_HiddenInvalidationLifecycle`._
- [x] stale-on-notfound в `cachedFetch` — stale-fallback срабатывает на любую ошибку,
      включая «не найдено» → спрятанный/удалённый About/Uses вечно отдаётся из stale (200). Выровнять по
      семантике `GetArticle`: `errors.Is(err, ErrOutlineNotFound/errAboutNotFound/errUsesNotFound)` → не отдавать
      stale, пробрасывать ошибку. _Сделано в PR #134 (`6900eee`): тесты `TestCachedFetchStaleFallback` +
      `TestCachedFetchNotFoundSkipsStale`; `506b66f` — stale-копия вытесняется при not-found (иначе скрытый
      About/Uses «восставал» из stale при следующей недоступности Outline); тесты `TestGetAboutHiddenWithWarmStale`,
      `TestGetUsesHiddenWithWarmStale`._
- [x] about/uses: контроль доступа (нет `isHidden`/allowlist/`canServeDocument`; ветка `ABOUT_DOCUMENT_ID` без проверки;
      берётся первый матч, а не самый свежий); `%w` в ошибках; не отдавать `err.Error()` клиенту; глотание ошибки
      unmarshal → 404 вместо 502; singleflight + stale-fallback. _Сделано в `fix/backend-access-control`: хелперы
      `fetchServableDocumentByID`/`findServableDocumentByTitle` + `canServeDocument`; 502 + generic-сообщение + лог причины._
- [x] `GetArticle` без singleflight (stale есть, sf нет) → N параллельных походов в Outline под нагрузкой.
      _Сделано в `fix/backend-hardening` (`b6c5531`): miss-path обёрнут в `sfGroup.Do`; тест
      `TestGetArticle_Singleflight` (10 горутин → 1 вызов Outline)._
- [x] `GetPublicArticle` возвращает `&articles[i]` — указатель в кэшируемый слайс → гонка при мутации. Возвращать копию.
- [x] `callOutlineAPI`: `io.ReadAll` без лимита тела; любой 404 (включая опечатку в `OUTLINE_API_URL`) маскируется под
      «статья не найдена». _Сделано в `fix/backend-hardening` (`43fb5a7`): `io.LimitReader` (32 МБ); 404 →
      `ErrOutlineNotFound` только при маркере `not_found`, иначе generic-ошибка → 502._
- [x] `http.Server` без таймаутов (`main.go`): Slowloris (gosec G112). Добавить ReadHeaderTimeout/ReadTimeout/WriteTimeout/IdleTimeout.
      _Сделано в `fix/backend-hardening` (`449caf8`): `newHTTPServer` с таймаутами; тест `TestNewHTTPServerTimeouts`._
- [x] Soft-404: `NoRoute` — несуществующий файл с точкой → 200 HTML; неизвестный `/api/*` → 200 HTML; неизвестный
      `/articles/<id>` → 200. Для краулеров soft-404, для lazy-импортов смертельно. _Сделано в
      `fix/backend-hardening` (`1760fbc`): `newNoRouteHandler` — `/api/*` → JSON-404, точечные пути без файла →
      plain-404, `/articles/<id>` через `ResolveArticlePage` (свежая проверка в обход кэша); тесты
      `TestNewNoRouteHandler` + `TestResolveArticlePage`/`TestArticlePublicStatus`/`TestFindPublicArticle`._
- [x] Cache-политики: HTML/prerender без `Cache-Control: no-cache`; хэшированные `/assets` без `immutable`; `sw.js` без
      `no-cache`; `gin.Static("/assets")` отдаёт directory listing; HEAD только для `/sitemap.xml`.
      _Сделано в `fix/backend-hardening` (`f7131e0`): `ServeFrontend`/`serveStaticPage` → `no-cache`; `assetsHandler`
      (immutable, 404 на директории, GET+HEAD); `serveStaticFile` (sw.js → `no-cache`, GET+HEAD); тесты
      `TestServeStaticFile`/`TestAssetsHandler` + проверки `Cache-Control` в `TestServeFrontend`/`TestServeStaticPage`._
- [x] RSS/sitemap: baseURL из `c.Request.Host` фиксируется на первый запрос (кэш по глобальному ключу). Канонический URL
      из env (`SITE_URL`) или ключ с хостом. `template.Parse` на каждый промах → `template.Must` на уровне пакета.
      _Сделано в `fix/backend-hardening` (`b350e04`): `siteBaseURL` (SITE_URL приоритет, фолбэк схема+хост),
      `feedCacheKeySuffix` (изоляция кэша по хосту при unset SITE_URL), `template.Must` на уровне пакета;
      тесты `TestSiteBaseURL`/`TestFeedCacheKeySuffix` + интеграционные кейсы канонического URL и изоляции кэша._
- [x] Sitemap lastmod недостоверен: статьи — `createdAt` (не `updatedAt`), статические страницы — `time.Now()` при каждой
      генерации. `parseDateForRSS`/`parseDateForSitemap` — фолбэк на `time.Now()` (фейковая дата).
      _Сделано в `fix/backend-hardening` (`d3c0d49`): lastmod статей из `documentRecencyKey` (updatedAt, фолбэк
      createdAt), статические страницы без lastmod, битая дата → lastmod/pubDate опускаются; тесты
      `TestParseDateForSitemap_Invalid`, «article lastmod uses updatedAt when present», «invalid date omits
      lastmod», `TestParseDateForRSS_InvalidDate`/`_EmptyString`._
- [x] `isDraft` ищет `[draft]`/`[wip]` подстрокой в теле → статья про эту фичу спрячет сама себя. Оставить тег/publishedAt.
      _Сделано в `fix/backend-hardening` (`4a428c0`): маркеры в теле больше не проверяются; тесты
      `TestIsDraft` (маркеры → не draft) + кейс убран из «hidden documents return 404»._
- [x] `ListCollections`/`ListArticlesStructured` — итерация по map → случайный порядок (кэш замораживает на TTL). Сортировать.
      _Сделано в `fix/backend-hardening` (`4dbfcca`): хелпер `sortedCollections` (по имени, затем ID) в обоих
      хендлерах; тесты «sorts collections by name» в `TestListCollections`/`TestListArticlesStructured`._
- [x] `normalizeStageType`/`guessStageType` — гуляет по map → нестабильный тип при пересечении паттернов. Упорядоченный слайс.
      _Сделано в `fix/backend-hardening` (`ba7b46c`): `typeRules` — упорядоченный слайс (специфичные типы раньше
      генерического `work`); тест-кейсы пересечения паттернов в `TestNormalizeStageType`/`TestGuessStageType`._
- [x] Мелочи: `if len(parts) >= 1` всегда true (`about.go`); `Retry-After: 60` захардкожен; search — нет cap на длину
      запроса/число результатов, псевдотег `title-match` в Tags.
      _Сделано в `fix/backend-hardening` (`0f6e2bc`): убран избыточный `if len(parts) >= 1`; `Retry-After` вычисляется
      из скорости лимитера (`retryAfterSeconds`); капы поиска (`maxSearchQueryLen`=200 → 400, `maxSearchResults`=50).
      Псевдотег `title-match` — **не баг, проверено**: используется фронтом для бейджа «title match»
      (`ArticlesLayout.vue:334`), оригинальные Tags статьи не мутируются (копия перед append)._
- [x] Attachments: singleflight по id; кэшировать только ≤5 МБ; семафор на декодирование (64 МП → ~256 МБ RGBA на запрос,
      OOM на маленьком VPS); `413`/`502` вместо `504` за «too large»; теряется upstream `Content-Disposition`;
      content-type allowlist (нет `sandbox`); `httpClient.Timeout=15s` на весь download 50 МБ.
      _Сделано в `fix/backend-hardening` (`0b577f0`): singleflight по id (`sfGroup.Do`), кэш только ≤5 МБ
      (`maxCacheableAttachmentSize`), семафор декодирования (`imageDecodeSem`, 4 одновременных), `413` за «too large»,
      форвард upstream `Content-Disposition`, allowlist безопасных типов + `X-Content-Type-Options: nosniff` +
      `Content-Security-Policy: sandbox` для небезопасных, отдельный `attachmentClient` с таймаутом 120s на download.
      EXIF orientation при ресайзе — **отложено** (требует новой зависимости goexif; follow-up)._
- [x] **golangci-lint в CI** — отдельный step в `_reusable-tests.yml`; локально `make lint`.
      _Сделано в `fix/backend-hardening` (`380bc11` + `c0d48f8`): `backend/.golangci.yml` (v2: errcheck/govet/
      ineffassign/staticcheck/unused), найденные lint-замечания исправлены (ST1005 в about/uses, S1008 в articles),
      step в `_reusable-tests.yml` (пин `v2.16.0`, `working-directory: ./backend`), цель `lint` в Makefile._
- [x] **Унификация JSON** — `articles.go` использует `goccy/go-json`, `cache/webhook.go` и др. — `encoding/json`.
      Оставить `encoding/json`, убрать `goccy/go-json` из go.mod. _Сделано в `fix/backend-hardening` (`410b743`):
      прямой импорт goccy убран (`encoding/json`); goccy остался indirect (тянется через gin)._ 

## PR 3 — Распил раздутых файлов (тот же пакет, без ломки импортов)

Механическая работа, тесты уже есть — страховка хорошая.

| Было | Станет |
|------|--------|
| articles.go 1216 | `outline.go` (клиент+fetch), `model.go` (типы+mapToArticle/excerpt/readTime), `tree.go`, `articles_http.go`, `search.go`, `attachments.go` |
| about.go 541 | `about.go` (HTTP+load), `about_parse.go`, `about_render.go` |
| uses.go 288 | `uses.go` + `uses_parse.go` + `uses_render.go` |
| static.go 430 | `seo.go` (regex+inject), `prerender.go` (serve+render) |
| og.go 341 | `og.go` (HTTP), `og_draw.go` (рисование; фон через `sync.Once`) |
| main.go ~200 | `config.go` (env/CORS/proxies), `router.go` (роуты+static), `main.go` ~60 строк wiring |

Опционально (отдельная заявка): `internal/outline`, `internal/content`, `internal/render` — правильные границы, тонкие handlers.

## PR 4 — Фронтенд

> ✅ Лайтбокс и ленивая загрузка картинок уже смержены (PR #126). Ниже — оставшиеся фронтовые баги.

- [x] `return_url_articles` читается, но нигде не пишется (`ArticleView.goBack`) → «Назад к статьям» всегда на `/articles`.
      Хуже: watch'еры `ArticlesView` в keep-alive срабатывают при деактивации → возврат сбрасывает список на стр. 1,
      `onActivated` восстанавливает скролл старой позиции → restore сломан по построению.
      _Сделано: `router.beforeEach` пишет `from.fullPath` в `return_url_articles` при уходе со списка; watcher'ы
      `ArticlesView` игнорируют переход на статью и сравнивают query с последним применённым (не с `currentPage`),
      поэтому возврат из статьи (в т.ч. после infinite scroll) не перезагружает список. Тесты:
      `saves return url to the articles list when leaving articles route`,
      `does not reset or refetch when deactivated for an article route`._
- [x] Перенумерация карточек на мобильном infinite scroll: `:number="(currentPage-1)*limit+index+1"` — после `loadMore`
      первая карточка становится «11», номера сдвигаются.
      _Сделано: `pageOffset` фиксируется при не-append загрузке; номер карточки `pageOffset + index + 1` и выводится
      в `ArticleCard` (`number > 0`). Тесты: `renders the passed card number`,
      `keeps card numbers stable after loading more on mobile`._
- [x] Кнопки «Копировать» пропадают после prev/next: `injectCopyButtons()`/`updateActiveHeading()` только в `onMounted`;
      компонент переиспользуется, DOM-инъекции не повторяются.
      _Сделано: `watch(article)` после `nextTick()` повторно вызывает `injectCopyButtons()` и `updateActiveHeading()`.
      Тест: `reinjects copy buttons after navigating to prev or next article`._
- [x] APK сломан: `useServerStatus` пингует относительный `/api/cache/health` (не `API_BASE`) → в WebView вечный баннер;
      картинки статей с относительными `/api/attachments.redirect` не абсолютизируются через `VITE_API_URL`.
      _Сделано: `resolveApiUrl` (`utils/apiUrl.ts`) — `VITE_API_URL` для `/api/*`; используется в `useServerStatus`
      и в markdown-renderer (image-токены и raw HTML `src`). Тесты: `uses VITE_API_URL for health check in native builds`,
      `resolves relative /api image sources through VITE_API_URL`, `... in raw HTML ...`._
- [x] Навигация молча ломается после деплоя: `skipWaiting+clientsClaim`, старые чанки исчезают, сервер отдаёт 200 HTML
      вместо JS → dynamic import падает. Фикс: обработка `vite:preloadError` с reload. `dismissUpdate` оставляет на битой версии.
      _Сделано: `installPreloadErrorHandler()` в `main.ts` (preventDefault + reload); `dismissUpdate` вместо тихого
      скрытия тоста применяет обновление (reload). Тесты: `preloadError.test.ts`,
      `dismissUpdate resets needRefresh and reloads instead of staying on a broken bundle`._
- [x] `:href="item.url"` в About/Uses без валидации схемы → `javascript:` из Outline-документа кликабелен в SPA
      (defense-in-depth, рассинхрон static/SPA).
      _Сделано: `safeExternalUrl` (`utils/safeUrl.ts`) пропускает только `http(s)://`; About/Uses рендерят небезопасный URL
      как обычный элемент без ссылки. Тесты: `does not render javascript: urls as links`,
      `does not render javascript: stack urls as links`._
- [x] AboutView: фронтовый `CAREER_TYPES` не знает `community`/`other` → показываются как «Работа»; логика типов
      дублируется и расходится с `guessStageType`.
      _Сделано: добавлены `community`/`other`; fallback-эвристика приведена к упорядоченным правилам `typeRules` бэкенда.
      Тест: `renders community and other career types and matches backend type guessing`._
- [x] NotFoundView: внутренний 40ms-interval глитча не чистится в `onUnmounted`.
      _Сделано: `animateInterval` сохраняется, сбрасывается при завершении и очищается в `onUnmounted`.
      Тест: `clears the inner glitch animation interval when unmounted mid-animation`._
- [x] articleSeo: `dateModified = createdAt` (updatedAt нет в API), `publisher.logo` = OG-картинка статьи вместо логотипа,
      canonical = `window.location.href` (тянет query/utm).
      _Сделано: API статей отдаёт `updatedAt` (`Article.UpdatedAt` в бэкенде), `dateModified` берёт `updatedAt || createdAt`;
      `publisher.logo` — `/icons/icon-192.png`; canonical и `og:url` — `origin + pathname` без query/hash.
      Тесты: `uses updatedAt for dateModified when present`, `uses the site logo instead of the article og image for publisher`,
      `strips query and hash from canonical and og:url`, `TestMapToArticlePreservesUpdatedAt`._
- [x] Мелочи: `slugify` без дедупликации → duplicate `id`, TOC ведёт на первый.
      _Сделано: `dedupeHeadingId` (`base`, `base-1`, `base-2`, ...) в renderer и `useArticleTOC`; TOC учитывает h1/h4-h6
      в счётчике, чтобы id совпадали с отрендеренными заголовками. Тесты: `deduplicates heading ids for repeated heading texts`,
      `deduplicates repeated heading ids in sync with the renderer`._
- [x] Мелочи: CommandPalette ищет только по 20 последним (не через `/articles/search`).
      _Сделано: при непустом query команда ищет через `searchArticles` с debounce 200мс и отменой прошлого запроса;
      пустой query показывает recent feed. Тесты: `searches all articles through the search endpoint for non-empty queries`,
      `finds articles beyond the latest feed via search endpoint`._
- [x] Мелочи: `img.loading='lazy'` после вставки `v-html`.
      _Сделано: markdown-renderer сразу выставляет `loading="lazy"` image-токенам и raw HTML `<img>` (до вставки через `v-html`).
      Тест: `sets loading="lazy" on markdown and raw HTML images at render time`._
- [x] Мелочи: в лайтбоксе нет focus trap.
      _Сделано: `ImageLightbox` при открытии фокусирует первый элемент, удерживает `Tab`/`Shift+Tab` внутри
      диалога и возвращает фокус на элемент-триггер после закрытия. Тесты: `moves focus into the dialog and traps
      Tab/Shift+Tab inside it`, `restores focus to the previously focused element when closed`._
- [x] Мелочи: `ArticleCardTree.vue`/`ArticleTreeItem.vue` — мёртвый код с тестами.
      _Сделано: `ArticleCardTree.vue` удалён; `ArticleTreeItem` используется в сайдбаре для вложенных статей
      (раскрытие/сворачивание по `expandedArticles`), поиск по-прежнему остаётся плоским списком с пометкой
      «(заголовок)». Тест: `renders nested sidebar articles as an expandable tree`._

## PR 5 — SEO и документация

- [x] `index.html lang="en"` → `ru` (manifest `lang: 'ru'`, JSON-LD `inLanguage: 'ru'`).
      _Сделано: `index.html` — `lang="ru"`; тест `TestIndexHTMLSEOTags`._
- [x] Дефолтный `og:image` = `favicon.svg` (SVG не поддерживается соцсетями, не 1200×630). OG-генератор не используется
      для главной/статических; нет `og:image:width/height`, `og:locale`, `twitter:card` в prerender.
      _Сделано: статичный `public/og-default.png` 1200×630, в `index.html` и prerender-инъекциях добавлены
      `og:image:width/height`, `og:locale=ru_RU`, `twitter:card` и twitter-теги; тесты
      `TestDefaultOGImageAsset`, `TestStaticSEOCanonicalAndSocialMetadata`, `TestArticleSEOCanonicalAndSocialMetadata`._
- [x] Нет `<link rel="canonical">` в index.html и prerender.
      _Сделано: canonical в `index.html` и подмена/вставка в `injectStaticSEO`/`injectArticleSEO`; тесты
      `TestStaticSEOReplacesExistingCanonical`, `TestArticleSEOCanonicalAndSocialMetadata`._
- [x] robots.txt: `Allow: /api/cache/health` (служебный эндпоинт открыт краулерам); `Allow: /api/articles/` плодит JSON-дубли.
      _Сделано: оба `Allow` убраны, `Disallow: /api/` сохранён (исключения только `/api/og/` и `/api/rss.xml`);
      тест `TestRobotsTxtDoesNotExposeAPI`._
- [x] README: «100% TypeScript» (есть `public/theme-init.js`, `scripts/*.mjs`); «Node.js 20+» (Vite 8 требует 20.19+/22.12+,
      `engines` не задан); `src/assets/` → реально `src/styles/`; «серверный рендеринг» → prerender-инъекция, не SSR;
      `npm install` → `npm ci`; **giscus «анонимные читатели могут только реагировать» — неверно** (реации требуют
      GitHub-логина) — и в README, и в комментарии `ArticleView.vue`.
      _Сделано: README и комментарий `ArticleView.vue` исправлены, в `package.json` добавлен `engines.node`;
      тесты `seoDocs.test.ts`._
- [x] `.env.example`: `ABOUT_DOCUMENT_ID=00000000-...` — непустой placeholder ломает fallback по заголовку → пусто/закомментировано;
      `SITE_TITLE/SITE_DESCRIPTION` «используются в SEO-инъекциях» — реально только в RSS; комментарий про проверку
      уязвимых маршрутов в release — gin этого не делает; дрейф `IMAGE_MAX_WIDTH` между README и `backend/.env.example`;
      путь `/etc/nikitaredko-site/.env` бэкенд не читает.
      _Сделано: `backend/.env.example` и пример в README приведены к реальному поведению (пустые ID закомментированы,
      `IMAGE_MAX_WIDTH=1600`, `SITE_URL`, только RSS, честный комментарий про release и загрузку env); тест `seoDocs.test.ts`._

## PR 6 — CI/CD и инфраструктура

- [x] `alpine:3.20` → `3.25` (3.20 EOL с 01.04.2026; **3.21 EOL с 01.11.2026 — не перепрыгивать**).
      _Сделано: runtime-образ `alpine:3.25`; тест `infra.test.ts`._
- [x] Dependabot для Dockerfile (экосистема `docker`, без `ignore: semver-major` — мажорные бампы спасают от EOL).
      _Сделано: добавлена экосистема `docker` для `/`, все `version-update:semver-major` удалены; тест `infra.test.ts`._
- [x] Trivy: сканировать собранный образ + `exit-on-eol`. В `trivy-action@v0.36.0` нет input `exit-on-eol` → через
      конфиг `.github/trivy.yaml` (`exit-on-eol: 1`). Новый job `image-scan` в `security-scan.yml` (workflow_call —
      образ начнёт проверяться на PR и перед продом). Пинь экшен по commit SHA (компрометация тегов trivy-action в марте
      2026 — **проверить через браузер перед действием**).
      _Сделано: `.github/trivy.yaml`, job `image-scan` со сборкой образа и `trivy-config`, `trivy-action` пинован по SHA
      `ed142fd…` (v0.36.0); тест `infra.test.ts`._
- [x] `.dockerignore` без `.env*` → `COPY . .` тащит локальный `backend/.env` в слои builder-кэша.
      _Сделано: добавлены `.env*` и `**/.env*` (плюс `coverage*`); тест `infra.test.ts`._
- [x] `.gitignore`: `.env` не покрывает `.env.test`/`.env.production` → `.env*` + `!.env.example`.
      _Сделано: `.env*` + `!.env.example`; тест `infra.test.ts`._
- [x] auto-tag: `contains(head_commit.author.name, 'dependabot')` подделываемо → `github.actor`; два быстрых мержа →
      одинаковый тег → падение второго workflow (нет concurrency).
      _Сделано: `github.actor == 'dependabot[bot]'`, concurrency group `auto-tag-${{ github.ref }}` без отмены,
      обновление тегов перед расчётом версии; тест `infra.test.ts`._
- [x] `test.yml` только на `pull_request` → push в main не тестируется; нет `go vet` в CI; ESLint/Prettier для фронта отсутствуют.
      _Сделано: `push: [main]` уже был и проверен тестом; в reusable workflow добавлены `go vet ./...`, `npm run lint`
      и `npm run format:check`; настроены ESLint 9 и Prettier (`eslint.config.js`, `.prettierrc.json`,
      `.prettierignore`); тест `infra.test.ts`._
- [x] Prod-деплой без верификации: smoke-тесты только у test-окружения; `up -d` возвращает 0 при crash-loop →
      «Rollback on Failure» почти никогда не срабатывает; `PREV_IMAGE` в `/tmp`; rollback не возвращает предыдущий `.env`.
      _Сделано: `docker compose up -d --wait` для test/prod/rollback, `Wait and Smoke Test Production`, `.prev-image`
      и `.env.prev` в `/opt/nikitaredko` с восстановлением `.env`, условие rollback покрывает провал smoke-теста;
      тест `infra.test.ts`._
- [x] Dockerfile: нет `USER` (root) и `HEALTHCHECK`; compose без healthcheck и mem_limit.
      _Сделано: `USER appuser` и `HEALTHCHECK` уже были; в compose добавлены healthcheck на `/api/cache/health`,
      `mem_limit: 512m` и `ENV_FILE`; тест `infra.test.ts`._
- [x] Мелочи: actions пинованы тегами, не SHA; debug-APK fallback публикуется в релиз; dependabot глушит все major;
      полный импорт `highlight.js` (+~1 МБ) → `lib/core` + нужные языки; `@types/dompurify` — deprecated stub;
      `package.json` name `my-site`/version `0.0.0`; закомментированный `<style scoped>` после `</html>`.
      _Сделано: все внешние actions во workflows пинованы 40-символьными SHA; debug-APK fallback удалён (сборка падает
      без signing secrets); major-игноры dependabot убраны; `highlight.js/lib/core` + явная регистрация языков;
      `@types/dompurify` удалён; `name: nikitaredko-site`, `version: 1.2.82` в `package.json`/lock; мёртвый
      `<style scoped>` удалён из `index.html`; тест `infra.test.ts`._

---

## Проверено — НЕ баги (ложные вердикты, не трогать)

- Prerender на goldmark безопасен (raw HTML → комментарий, `javascript:` вырезается `IsDangerousURL`).
- DOMPurify реально применяется к контенту статей и excerpt — заявление README честное.
- `onNeedReload` — валидный колбэк vite-plugin-pwa 1.3.0, UpdateToast рабочий.
- Прокси аттачментов используется (Outline хранит относительные `/api/attachments.redirect` → same-origin → `img-src 'self'`).
  Внешние картинки в статьях CSP молча блокирует — задокументировать.
- prev/next статьи перезагружаются (watch в `useArticleLoader`).
- Webhook — образцовый.
