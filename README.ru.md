# XMonitor

[🇬🇧 English version](README.md)

XMonitor - экспортер метрик для xray-прокси, который следит за поведением ТСПУ(DPI)
и помагает отследить изменения по времени.

Более подробная документация на [вики проекта](https://github.com/iv4n-t3a/xmonitor/wiki)

## Быстрый старт

Docker (рекомендуемый вариант):

```bash
docker run -d --name xmonitor \
  --cap-add SYS_ADMIN --cap-add NET_ADMIN \
  -e SUBSCRIPTION_URL="https://example.com/sub" \
  -p 127.0.0.1:9102:9102 \
  --restart unless-stopped \
  iv4nt3a/xmonitor
```

так же поддерживается docker compose (надо указать `SUBSCRIPTION_URL`
в `docker-compose.yml`):

```bash
docker compose up -d
```

Бинарник:

```bash
make # или скачать бинарник со страницы релизов
SUBSCRIPTION_URL="vless://..." sudo ./xmonitor
```

Далее можно собрать метрики с `http://127.0.0.1:9102/metrics`.

Поддерживается два формата подписки: список ссылок в base64 или http(s)-ссылка
на подписку (https ссылка скачивается при старте и не обновляется)

## Генерация дашбордов

`scripts/dashgen` генерирует дашборд Grafana (JSON) из SUBSCRIPTION_URL.

```bash
pip install -r scripts/dashgen/requirements.txt
python scripts/dashgen/main.py --subscription-url "$SUBSCRIPTION_URL" -o dashboard.json
```

Скрипт поддерживает кастомные лейауты дашбордов и загрузку в grafana по API, подробнее в
[документации по дашбордам](docs/Dashboards.ru.md).

**NOTE**: для управления сетевыми неймспейсами и доступа к raw-сокетам нужны capabilities SYS_ADMIN и NET_ADMIN.

## Собираемые метрики

По каждой ссылке подписки экспортер отдаёт:

- **healthcheck**
- **MTU** - [«Август 2026 отвал серверов. Почему ваш VLESS/Reality не работает»](https://web.archive.org/web/20260804160553/https://habr.com/ru/articles/1066610/).
- **TCP state** - метрики TCP соединений с прокси по состояниям ядра, их
  Send-Q и как долго они застревают в `FIN_WAIT1`. (согласен, странно собирать для прокси, но может пригодиться)

## Credits

- https://github.com/kutovoys/xray-checker
- https://github.com/xtls/xray-core
- https://github.com/lilendian0x00/xray-knife
- https://github.com/goxray/tun (клиентский поток перенесён в `pkg/proxy/client/xray`)
