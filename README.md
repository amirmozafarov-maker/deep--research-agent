# Deep Research AI Agent (Go)

Автономный исследовательский AI-агент на **Go**, построенный по паттерну **AI Harness**. Агент декомпозирует сложные пользовательские запросы на подзадачи, конкурентно собирает и очищает данные из веб-источников с контролем лимитов и формирует структурированный аналитический отчёт в формате Markdown.

---

## Архитектура и AI Harness

Вокруг стохастической LLM реализован детерминированный программный слой (**AI Harness**), обеспечивающий предсказуемость, отказоустойчивость и наблюдаемость пайплайна:

```text
                        ┌──────────────────────┐
                        │   User CLI Query     │
                        └──────────┬───────────┘
                                   ▼
┌──────────────────────────────────────────────────────────────────────┐
│                         AI HARNESS LAYER                             │
│  • Structured Output & Self-Correction Loop (Generics + Retries)     │
│  • Bounded Concurrency (Semaphore Worker Pool + errgroup)            │
│  • Graceful Degradation & Provider Fallback                          │
│  • Observability (log/slog JSON + RunTrace telemetry)                │
└──────────────────────────────────────────────────────────────────────┘
        │                          │                          │
        ▼                          ▼                          ▼
┌───────────────┐        ┌───────────────────┐        ┌───────────────┐
│ 1. Planner    │───────▶│ 2. Worker Pool    │───────▶│ 3. Synthesizer│
│ LLM -> JSON   │        │ Tavily / Wiki +   │        │ Context ->    │
│ Sub-queries   │        │ goquery Scraper   │        │ report.md     │
└───────────────┘        └───────────────────┘        └───────────────┘
```

### Ключевые инженерные решения

* **Self-Healing Structured Output (`internal/harness/structured.go`):** дженерик-обёртка `GenerateStructured[T]` валидирует JSON-ответы модели. При синтаксической ошибке парсера обвязка автоматически запускает цикл самокоррекции, передавая LLM её невалидный ответ и текст ошибки `json.Unmarshal`, а при сетевых сбоях/429 использует *Exponential Backoff*.
* **Ограниченная конкурентность (`internal/harness/pool.go`):** комбинация `golang.org/x/sync/errgroup` и буферизованного семафора (`chan struct{}`) строго лимитирует число одновременно активных HTTP-воркеров (`-workers`), защищая от исчерпания дескрипторов и rate-limit блокировок.
* **Двухуровневый поиск и скрапинг (`internal/search`, `internal/scraper`):** интеграция с **Tavily Search API** для получения релевантных источников с автоматическим **Fallback** на **Wikipedia API** и DOM-парсинг страниц через `goquery` (очистка от `<script>`, `<style>`, `<nav>` и обрезка под контекстное окно).
* **Graceful Degradation:** сетевой сбой или блокировка отдельного источника не роняют весь пайплайн — воркер фиксирует статус `degraded` в телеметрии и передаёт синтезатору успешно собранные данные.
* **Observability (`internal/harness/tracer.go`):** структурированное логирование через стандартный `log/slog` (JSON) и сохранение полного аудита выполнения каждого этапа (`attempts`, `duration_ms`, `metadata`, `status`) в `trace.json`.

---

## Структура проекта

```text
deep-research-agent/
├── cmd/agent/
│   └── main.go              # Точка входа, CLI-флаги и оркестрация пайплайна
├── internal/
│   ├── agent/
│   │   ├── planner.go       # Декомпозиция запроса в план подзадач
│   │   └── synthesizer.go   # Агрегация источников и генерация отчёта
│   ├── harness/
│   │   ├── pool.go          # Семафорный пул для контроля конкурентности
│   │   ├── structured.go    # Дженерик-парсер с Self-Correction и Backoff
│   │   └── tracer.go        # Сбор метрик RunTrace и логгер log/slog
│   ├── llm/
│   │   └── client.go        # OpenAI-совместимый клиент (Groq / OpenAI)
│   ├── models/
│   │   └── task.go          # Доменные модели плана и результатов поиска
│   ├── scraper/
│   │   └── scraper.go       # HTML-парсер и экстрактор текста на goquery
│   └── search/
│       └── client.go        # Поисковый клиент (Tavily API + Wikipedia Fallback)
├── .env.example             # Шаблон переменных окружения
├── go.mod
└── README.md
```

---

## Быстрый запуск

### 1. Клонирование и настройка окружения

```bash
git clone <url-твоего-репозитория>
cd deep-research-agent
cp .env.example .env
```

Заполни `.env`:

```env
LLM_API_KEY=gsk_...
LLM_BASE_URL=[https://api.groq.com/openai/v1](https://api.groq.com/openai/v1)
LLM_MODEL=qwen/qwen3.8-27b
SEARCH_API_KEY=tvly-... # Опционально: при отсутствии используется Wikipedia Fallback
```

### 2. Запуск через CLI

```bash
go run cmd/agent/main.go \
  -query="Сравни плюсы и минусы покупки MacBook Air M2 16GB б/у: частые поломки, цены и чек-лист" \
  -out="report.md" \
  -workers=3
```

**Доступные флаги:**
* `-query` — исследовательский запрос;
* `-out` — путь для сохранения итогового Markdown-отчёта (по умолчанию `report.md`);
* `-workers` — максимальное количество параллельных HTTP-воркеров (по умолчанию `3`).

---

## Пример телеметрии (`trace.json`)

После каждого запуска агент сохраняет трассировку выполнения всех узлов:

```json
{
  "run_id": "run-1795715640",
  "original_query": "Сравни плюсы и минусы покупки MacBook Air M2 16GB б/у...",
  "total_ms": 9164,
  "steps": [
    {
      "step_name": "planner_decomposition",
      "status": "success",
      "attempts": 1,
      "duration_ms": 1193
    },
    {
      "step_name": "search_and_scrape",
      "status": "success",
      "attempts": 1,
      "duration_ms": 3480,
      "metadata": {
        "pages_scraped": "3",
        "urls_found": "3"
      }
    },
    {
      "step_name": "synthesizer",
      "status": "success",
      "attempts": 1,
      "duration_ms": 2564
    }
  ]
}
```