# Go Stream Analytics on Kubernetes

Сервис потоковой обработки метрик на Go: скользящее среднее по окну из 50 событий, z-score детекция аномалий (порог 2σ), Redis-кэширование ответа аналитики, метрики Prometheus, дашборды Grafana, автомасштабирование через HPA и нагрузочное тестирование Locust.

## Структура репозитория

- `cmd/server` — HTTP-сервис.
- `cmd/evaluate` — воспроизводимая оценка аналитики на синтетических данных.
- `internal/analytics` — скользящее окно, z-score и генератор тестового набора.
- `internal/service` — очередь событий и worker goroutine.
- `internal/httpapi` — HTTP API, Redis cache, Prometheus metrics и pprof.
- `k8s` — Redis, Go Deployment/Service, HPA и Ingress.
- `monitoring` — Helm values и три Grafana dashboard JSON.
- `load` — сценарии Locust.
- `scripts` — сборка и импорт образа, установка Metrics Server, Ingress и мониторинга; `summarize-locust.py` формирует сводку по CSV нагрузочного теста.

## Требования к окружению

Кластер Kubernetes с одним или несколькими узлами, containerd, Podman или Docker для сборки образа, Helm, Python 3 для Locust. Модуль собран на toolchain Go 1.27.5; зависимости требуют версию Go выше 1.18, поэтому системный Go 1.18 не подходит для `go test`. Сборка и тесты выполняются внутри builder-образа Go.

## Локальная проверка аналитики

Если доступен Podman:

```bash
podman run --rm -v "$PWD:/src" -w /src docker.io/library/golang:1.27.5-alpine go test ./...
podman run --rm -v "$PWD:/src" -w /src docker.io/library/golang:1.27.5-alpine go run ./cmd/evaluate
```

Перед публикацией репозитория сформируйте `go.sum`:

```bash
podman run --rm -v "$PWD:/src" -w /src docker.io/library/golang:1.27.5-alpine go mod tidy
```

При использовании Docker замените `podman` на `docker`. Команды через контейнерный toolchain не зависят от версии системного Go.

## Сборка образа и импорт в containerd

```bash
chmod +x scripts/*.sh
./scripts/build-load-image.sh
```

Проверка импорта:

```bash
sudo ctr -n k8s.io images ls | grep go-stream-analytics
```

Если `ctr` недоступна, используйте `sudo nerdctl -n k8s.io images ls`. Манифест ожидает локальный тег `docker.io/library/go-stream-analytics:0.1.0` и `imagePullPolicy: IfNotPresent`.

## Развёртывание

```bash
kubectl apply -f k8s/redis.yaml
kubectl rollout status deployment/redis --timeout=120s
kubectl apply -f k8s/app.yaml
kubectl rollout status deployment/go-service --timeout=180s
kubectl get pods -o wide
kubectl get svc
```

Проверка API через port-forward:

```bash
kubectl port-forward svc/go-service 8080:8080
```

В отдельном терминале:

```bash
curl -sS http://127.0.0.1:8080/healthz
curl -sS -X POST http://127.0.0.1:8080/ingest -H 'Content-Type: application/json' -d '{"cpu_percent":42,"rps":105}'
curl -sS http://127.0.0.1:8080/analyze
curl -sS http://127.0.0.1:8080/metrics | grep -E 'http_requests_total|anomalies_total|anomaly_rate|cache_'
```

Сравнение кэширования:

```bash
curl -sS 'http://127.0.0.1:8080/analyze?cache=true'
curl -sS 'http://127.0.0.1:8080/analyze?cache=false'
```

## Metrics Server и HPA

Установка Metrics Server:

```bash
./scripts/install-metrics-server.sh
```

Если `kubectl top nodes` возвращает ошибку проверки сертификата kubelet, добавьте аргумент:

```bash
kubectl patch deployment metrics-server -n kube-system --type='json' -p='[{"op":"add","path":"/spec/template/spec/containers/0/args/-","value":"--kubelet-insecure-tls"}]'
kubectl rollout status deployment/metrics-server -n kube-system --timeout=180s
kubectl top nodes
```

Установка HPA и наблюдение:

```bash
kubectl apply -f k8s/hpa.yaml
kubectl get hpa
kubectl get hpa -w
```

HPA не масштабирует приложение, если Metrics Server не работает или отсутствуют CPU requests. В Deployment CPU request задан как 50m, минимальное число реплик — 2. Фактический рост числа реплик зависит от CPU и доступных ресурсов узла.

## Ingress

```bash
./scripts/install-ingress.sh
kubectl apply -f k8s/ingress.yaml
kubectl get ingress
kubectl get svc -n traefik
```

Используется Traefik Ingress Controller. HTTP-порт Traefik публикуется через NodePort; для получения адреса смотрите `kubectl get svc traefik -n traefik`. Если внешний Ingress недоступен, для API и нагрузочного теста используйте `kubectl port-forward`.

## Prometheus и Grafana

```bash
./scripts/install-monitoring.sh
kubectl get pods -n monitoring
```

Prometheus:

```bash
kubectl port-forward svc/prometheus-server -n monitoring 9090:80
```

Grafana:

```bash
kubectl port-forward svc/grafana -n monitoring 3000:80
```

Откройте `http://127.0.0.1:3000`, логин `admin`, пароль хранится в `results/grafana-admin-password.txt`. Скрипт создаёт пароль при первом запуске; файл исключён из Git. В Grafana импортируются три dashboard: обзор сервиса, аномалии, масштабирование.

## Синтетическая оценка

```bash
podman run --rm -v "$PWD:/src" -w /src docker.io/library/golang:1.27.5-alpine go run ./cmd/evaluate
```

Фиксированный seed — 42, длина ряда — 1000, размер окна — 50. Генератор создаёт синусоидальный базовый сигнал с гауссовым шумом и детерминированными выбросами. Команда выводит MAPE, recall и false positive rate для текущей реализации аналитики.

## Нагрузочное тестирование Locust

Установка Locust:

```bash
python3 -m venv .venv
. .venv/bin/activate
python -m pip install --upgrade pip locust
mkdir -p results
```

В одном терминале оставьте port-forward на сервис. В другом запустите целевой тест на 5 минут:

```bash
locust -f load/locustfile.py --headless -H http://127.0.0.1:8080 -u 100 -r 20 -t 5m --csv results/ingest-100-users
```

Сценарий задаёт до 10 запросов в секунду на одного виртуального пользователя; фактический RPS считывается из Locust. Для изменения интенсивности меняйте `-u` и/или `constant_throughput(10)` в файле.

Во время теста в отдельном терминале:

```bash
kubectl get hpa -w
kubectl top pods -A
kubectl get pods -o wide
```

После теста:

```bash
kubectl get hpa
kubectl get pods -o wide
kubectl logs deployment/go-service --all-pods=true --tail=100
```

Сравнение режимов Redis-кэша — два одинаковых теста с одним сценарием анализа:

```bash
CACHE_MODE=true locust -f load/locustfile_analyze.py --headless -H http://127.0.0.1:8080 -u 30 -r 10 -t 2m --csv results/analyze-cache
CACHE_MODE=false locust -f load/locustfile_analyze.py --headless -H http://127.0.0.1:8080 -u 30 -r 10 -t 2m --csv results/analyze-no-cache
```


## Сбор состояния кластера

```bash
./scripts/collect-state.sh
kubectl describe hpa go-service
kubectl get events --sort-by=.lastTimestamp | tail -n 40
```

## API

| Метод | Путь | Назначение |
|---|---|---|
| POST | `/ingest` | Приём `{timestamp?, cpu_percent, rps}`; ответ 202 |
| GET | `/analyze` | Текущая аналитика с Redis cache |
| GET | `/analyze?cache=false` | Текущая аналитика без Redis cache |
| GET | `/stats` | Текущее состояние worker |
| GET | `/healthz`, `/readyz` | Проверка HTTP-доступности |
| GET | `/metrics` | Метрики Prometheus |
| GET | `/debug/pprof/` | Профилирование Go |
