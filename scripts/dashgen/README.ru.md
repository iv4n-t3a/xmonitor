# dashgen

Генерирует готовый к импорту дашборд Grafana для xmonitor из подписки
на прокси и макета строк.

Требуется Python 3.10+ и PyYAML (`pip install pyyaml`).

[🇬🇧 English version](README.md)

## Использование

```sh
# обычный текст (JSON дашборда) в stdout, встроенный макет
python main.py --subscription-url "$SUBSCRIPTION_URL"

# запись в файл
python main.py -o dashboard.json

# свой макет
python main.py --layout layout.yaml -o dashboard.json

# сразу загрузить в Grafana API
python main.py --upload \
  --grafana-url https://grafana.example.com \
  --grafana-token "$GRAFANA_TOKEN"
```

`python main.py`, `python -m dashgen` (из этого каталога) и прямой вызов
`dashgen` равнозначны.

## Входные данные

| Источник | Флаг | Переменная окружения |
|---|---|---|
| Подписка (список ссылок в base64 или http(s) URL, отдающий список по GET) | `--subscription-url` / `-s` | `SUBSCRIPTION_URL` |
| Макет в YAML (необязателен, иначе используется встроенный) | `--layout` / `-l` | — |
| URL / токен Grafana (для `--upload`) | `--grafana-url`, `--grafana-token` | `GRAFANA_URL`, `GRAFANA_TOKEN` |

Флаги имеют приоритет над переменными окружения.

## Вывод

- `-o file.json` — записать JSON дашборда в файл,
- `-o -` (по умолчанию) — обычный текст в stdout,
- `--upload` — отправить дашборд через POST на `/api/dashboards/db`
  в Grafana (нужны `GRAFANA_URL` + `GRAFANA_TOKEN` или флаги `--grafana-*`).

Импортированный дашборд запросит источник данных Prometheus, который
скрейпит xmonitor; всё остальное уже настроено.

## Макет (layout)

Макет — это YAML-словарь с необязательными `title`/`uid` и секцией `rows`
(см. `layout.yaml`). Строки отрисовываются сверху вниз; каждая строка
может быть:

- `common` — одна строка сразу для всех прокси; серии различаются
  метками (`proxy_address`, `state`, …),
- `per_proxy` — по строке на каждую ссылку из подписки, все панели
  отфильтрованы по метке `proxy_address` этой прокси.

В каждой строке панели задаются тремя списками: `counters` (сколько
прокси/серий отдают `op`, по умолчанию 1), `statuses` (только OK/FAIL)
и `timelines` (графики по времени). Счётчик — это имя метрики либо
словарь с `metric`, необязательными `title`, `op` и `thresholds`
(список шагов Grafana `{color, value?}`). Любая запись метрики может
нести встроенный селектор меток — например
`xmonitor_healthcheck_check_status{result="ok"}` — он объединяется с
фильтром `proxy_address` строки per_proxy; по голому имени метрика
ищется в каталоге. Неизвестные имена метрик пропускаются
с предупреждением.
