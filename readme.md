# Разработка и развертывание высоконагруженного сервиса с ИИ-оптимизацией на Go в Kubernetes

Сервис для обработки потоковых данных (симуляция метрик от IoT-устройств), включающий простую аналитику нагрузки на основе статистических методов (rolling average и z-score).

## Архитектура

- GO 1.27-alpine
- Redis
- Locust
- Minikube
- K8s
- Prometheus
- Grafana
- HPA
- Ingress

### Схема взаимодействия компонентов

- Входной шлюз (NGINX Ingress): маршрутизирует внешние HTTP-запросы (/telemetry, /analyze, /metrics) во внутренний ClusterIP Service.
- Асинхронный буфер и пул воркеров (Go): входящая телеметрия помещается в буферизованный канал (QUEUE_SIZE), откуда вычитывается пулом горутин-воркеров. При переполнении очереди включается защита backpressure (HTTP 503), предотвращающая исчерпание памяти контейнера (OOMKilled).
- Гибридный слой состояния (4 режима): поддерживает переключение на лету между локальной оперативной памятью Go (sync.RWMutex) и распределенным хранилищем Redis (атомарный расчет окна и Z-оценки через Lua-скрипт EVALSHA и кэширование с политикой allkeys-lru).
- Prometheus автоматически обнаруживает новые реплики подов через kubernetes_sd_configs, контроллер HPA масштабирует приложение от 2 до 5 подов при нагрузке на CPU > 70%.

```mermaid
flowchart TD
    Devices["IoT-датчики<br/>(Locust / Go-генератор)"] -->|"POST /telemetry, GET /analyze"| Ingress["NGINX Ingress Controller"]

    subgraph K8s["Kubernetes Cluster (Minikube, namespace: monitoring)"]
        direction TB
        Ingress --> Svc["ClusterIP Service :8080"]
        Svc --> API

        subgraph App["Go Service: monitoring-app (2..5 Pods)"]
            direction TB
            API["HTTP Handler & Middleware"] --> Queue[("Буферный канал (QUEUE_SIZE)")]
            Queue --> Worker["Пул воркеров (Goroutines)"]
            Worker --> Window["Скользящее окно (50 отсчетов)"]
            Window --> Avg["Rolling Average (сглаживание)"]
            Window --> ZScore["Z-score > 2σ (детекция аномалий)"]
            API -.-> Metrics["/metrics & pprof (:6060)"]
        end

        Worker <-->|"memory / cache / redis-calc / full-redis"| Redis[("Redis Master: Lua & Cache (allkeys-lru, 256MB)")]
        API -->|"GET /analyze (L1 → Redis)"| Redis
        HPA["Kubernetes HPA (CPU > 70% → 2..5 pods)"] -.->|"Масштабирует"| App

        subgraph Monitoring["Стек наблюдаемости и алертинга"]
            direction TB
            Prom["Prometheus"] --> Graf["Grafana Dashboard<br/>(RPS, Latency, Recall, FPR)"]
            Prom --> Alert["Alertmanager<br/>(>5 аномалий/мин)"]
        end

        Alert -->|"webhook POST /api/v1/alerts"| API
        Metrics --> Prom
    end

```

### API-эндпоинты


| Метод | Путь | Описание |
|:------|:-----|:---------|
| GET | /health | Состояние приложения |
| POST | /telemetry | Прием JSON-метрик от устройства (device, timestamp, CPU, RPS) |
| GET | /analyze/{device} | Получение текущей аналитики устройства |
| POST | /mode/{mode} | Переключение режима работы (memory, cache, redis-calc, full-redis) |
| POST | /reset | Сброс скользящих окон и счетчиков статистики |
| GET | /metrics | Метрики Prometheus |
| POST | /api/v1/alerts | Alertmanager |

### Анализ данных

Для каждого датчика поддерживается скользящее окно размером W = 50 нормальных наблюдений без использования ресурсоемких ML-моделей:

1. Сглаживание и краткосрочный прогноз:

```

if len(window.DataCPU) > 0 {
    sensor.CPUInfo.AvgValue = window.SumCPU / float64(len(window.DataCPU))
}
if len(window.DataRPS) > 0 {
    sensor.RPSInfo.AvgValue = window.SumRPS / float64(len(window.DataRPS))
}

```

2. Детекция аномалий:

```

func calculateZScore(
	data []float64,
	sum float64,
	sumSq float64,
	value float64,
) (float64, bool) {

	n := len(data)

	if n < windowSize {
		return 0, false
	}

	mean := sum / float64(n)

	variance := math.Max(
		0,
		sumSq/float64(n)-mean*mean,
	)

	stddev := math.Sqrt(variance)

	if stddev < 0.5 {
		return 0, false
	}

	score := (value - mean) / stddev

	return score, math.Abs(score) > anomalyThreshold
}

```

Подтвержденные выбросы не добавляются в окно W.

### Генератор данных

Для детерминированной и воспроизводимой проверки качества детекции аномалий и прогнозирования разработан автономный многопоточный генератор телеметрии на языке Go (cmd/generator).

Каждый виртуальный датчик sensor-i инициализируется собственным генератором псевдослучайных чисел math/rand/v2 (rand.NewPCG(seed+i, ...)), что гарантирует идентичную последовательность значений и аномалий при повторных запусках и сравнении режимов memory и full-redis. Каждый запускается в отдельной горутине и отправляет пакеты по POST /telemetry.

Базовое значение метрики колеблется в пределах равномерного шума MAX_STEP с жестким ограничением границ [MIN, MAX]. С вероятностью ANOMALY_PROB текущее значение умножается на коэффициент ANOMALY_MULTIPLIER, в JSON-сообщение записывается эталонная разметка (CPU_anomaly: true / RPS_anomaly: true) для точного подсчета матрицы ошибок (TP, FP, FN) на стороне сервера.

```

func GenerateValue(rng *rand.Rand, cfg model.SensorConfig) (float64, bool) {
	delta := (rng.Float64()*2 - 1) * cfg.MaxStep

	value := cfg.BaseValue + delta

	if value < cfg.Min {
		value = cfg.Min
	}
	if value > cfg.Max {
		value = cfg.Max
	}
	isAnomaly := false
	if rng.Float64() < cfg.AnomalyProb {
		value *= cfg.AnomalyMultiplier
		isAnomaly = true
	}

	return value, isAnomaly
}

```


### Структура проекта

```
iot-monitoring/
├── cmd/
│   └── generator/          # Синтетический генератор телеметрии на Go
│   └── monitoring/         # Детекция аномалий
├── internal/
│   ├── analytics/          # Скользящее окно, Rolling Average, Z-score
│   ├── cache/              # Интеграция с Redis
│   ├── config/             # Конфигурация проекта
│   ├── generator/          # Генерация значений телеметрии
│   ├── handler/            # HTTP-роутинг и обработка запросов
│   ├── metrics/            # Метрики Prometheus
│   ├── model/              # Модели данных
│   └── worker/             # Пул воркеров
├── deploy/
│   ├── k8s/                # Манифесты Deployment, Service, HPA, Ingress, ConfigMap, Secret
│   ├── helm/               # Конфигурации values для Redis, Prometheus и Grafana
│   └── grafana/            # JSON-дашборд и правила алертинга
├── loadtest/               # Сценарии нагрузочного тестирования Locust
├── test_results/           # Логи, CSV-отчеты и замеры производительности
└── Dockerfile              # Dockerfile приложения

```

### Docker-образ

![Docker-образ](./images/size.png)


## Запуск проекта

Скрипт запуска проекта, включающий в себя запуск Minikube, включение аддонов HPA и Ingress, подготовку пространства имен, сборку Docker-образа, применение секретов и конфигов приложения, установку Redis и стека мониторинга, применение манифестов приложения, ожидание запуска подов и переброс портов.

```
./start_minikube.sh
```

После запуска скрипта развертывания все поды, сервисы, HPA и Ingress переходят в рабочее состояние:

![Поды и сервисы кластера](images/pods-services.png)
![HPA и NGINX Ingress](images/hpa-ingress.png)



## Результаты тестирования

### Точность аналитики на синтетических данных


```
./run_anomaly_detect_test.sh
```


Для точности аналитики было выбрано значение SEED=42 при генерации аномалии 2.5%.


Результаты тестирования представлены в папке [test_results/accuracy](test_results/accuracy).

| Метрика / Режим |  Реальные аномалии | Найдено (TP) | Пропущено (FN) | Ложные (FP) | Recall (цель ≥ 70%) | FPR (цель < 10%) |
|:---|:---|:---|:---|:---|:---|:---|
| CPU (memory) | 30 | 29 | 1 | 12 | 96.7% | 0.51% |
| RPS (memory) | 32 | 31 | 1 | 17 | 96.9% | 0.72% |
| CPU (full-redis) | 30 | 29 | 1 | 12 | 96.7% | 0.51% |
| RPS (full-redis) | 32 | 31 | 1 | 17 | 96.9% | 0.72% |


Общие метрики идентичны. Режимы memory и full-redis дают идентичную детекцию - Redis (Lua) не ломает аналитику:
- Общее количество запросов: 2400 (2398 при full-redis)
- Количество реальных аномалий: 62
- Количество обнаруженных аномалий: 89
- Количество FP: 29
- Количество FN: 2
- Recall: 96.8%
- FPR: 1.24%



### Сравнительная таблица режимов работы (на 1 реплике в Minikube)


```
./run_load_test.sh
```

Результаты тестирования представлены в папке [test_results/comparison](test_results/comparison).


| Режим работы | Всего запросов | Ошибки (fails) | Throughput (RPS) | Средняя задержка (Avg), мс | Медиана (p50), мс | Задержка p95, мс | Серверная часть. Средняя задержка, мс | Серверная часть. Медиана (p50), мс  |  Серверная часть. Задержка p95, мс | 
|:---|:---|:---|:---|:---|:---|:---|:---|:---|:---|
| memory (чистый Go в RAM) | 68745 | 0 (0.00%) | 1146.08 | 35.47 | 45 | 55 | 3.96 | 3.55 | 6.78 |
| redis-calc (Lua-скрипт в Redis) | 67455 | 0 (0.00%) | 1124.94 | 35.76 | 45 | 55 | 4.27 | 3.83 | 7.48 |
| cache (кэш ответов в Redis) | 66742 | 0 (0.00%) | 1113.08 | 36.75 | 46 | 57 | 4.26 | 3.75 | 7.36 |
| full-redis (Lua + кэш в Redis) | 66640 | 0 (0.00%) | 1140.40 | 35.64 | 46 | 57 | 4.31 | 3.83 | 7.70 |


#### Пропускная способность (Throughput, RPS)
```mermaid
xychart-beta
    title "Throughput (RPS)"
    x-axis ["memory (RAM)", "full-redis", "redis-calc", "cache"]
    y-axis "Запросов в секунду (RPS)" 1000 --> 1160
    bar [1146.08, 1140.40, 1124.94, 1113.08]
```

#### Средняя задержка серверной части (Avg), мс
```mermaid
xychart-beta
    title "Серверная задержка: Avg (мс)"
    x-axis ["memory (RAM)", "cache", "redis-calc", "full-redis"]
    y-axis "мс" 3.5 --> 4.5
    bar [3.96, 4.26, 4.27, 4.31]
```

#### 95-й перцентиль серверной части (p95), мс
```mermaid
xychart-beta
    title "Серверная задержка: p95 (мс)"
    x-axis ["memory (RAM)", "cache", "redis-calc", "full-redis"]
    y-axis "мс" 6.0 --> 8.0
    bar [6.78, 7.36, 7.48, 7.70]
```

- Locust (60 users, Python): p95 55–57 мс - клиентская latency. curl (2000 запросов): p95 6.78–7.70 мс - серверная latency.
- Разница между режимами 0.5-2.9%. Данное различие дает шум клиентской latency Locust.
- Все виды обработки выдерживают > 1000 RPS, средняя задержка серверной части не превышает 5 мс, а с использовнием Locust - 37 мс; p95 для серверной части < 10 мс, а с Locust 55-57 мс.
- Режим memory быстрее Redis на 0.5–2.9% по RPS (RAM быстрее сети). Redis работает на localhost в Minikube (0.5–1 мс round-trip), а вычисление z-score дёшево (O(1) по sum/sumSq).

![Наличие данных Redis](images/redis.png)



### Нагрузочное тестирование (5 мин)



```
./run_anomaly_detect_test5min.sh
```

Результаты тестирования представлены в папке [test_results/result_anomaly_detect](test_results/result_anomaly_detect).


Нагрузочное тестирование проводилось в режиме memory.


#### Основная статистика

| Type | Name | Request Count | Failure Count | Median Response Time | Average Response Time | Min Response Time | Max Response Time | Average Content Size | Requests/s | Failures/s |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| GET | /analyze/[id] cached | 277346 | 0 | 47 | 48.16 | 1.08 | 487.21 | 491.83 | 925.89 | 0.0 |
| POST | /telemetry | 119121 | 0 | 3 | 4.28 | 0.68 | 436.55 | 0.0 | 397.67 | 0.0 |
| Aggregated | | 396467 | 0 | 45 | 34.98 | 0.68 | 487.21 | 344.06 | 1323.57 | 0.0 |

#### Перцентили времени отклика (мс)

| Type | Name | 50% | 66% | 75% | 80% | 90% | 95% | 98% | 99% | 99.9% | 99.99% | 100% |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| GET | /analyze/[id] cached | 47 | 49 | 50 | 51 | 54 | 56 | 60 | 63 | 76 | 430 | 490 |
| POST | /telemetry | 3 | 4 | 5 | 6 | 9 | 12 | 15 | 18 | 29 | 48 | 440 |
| Aggregated | | 45 | 47 | 49 | 50 | 52 | 55 | 59 | 61 | 73 | 420 | 490 |


#### HPA автоматически увеличил количество подов до 4.

HPA поднял реплики с 2 до 4 при CPU 77% (>70%).


```
NAME                 REFERENCE                   TARGETS        MINPODS   MAXPODS   REPLICAS   AGE
monitoring-app-hpa   Deployment/monitoring-app   cpu: 27%/70%   2         5         2          38m
monitoring-app-hpa   Deployment/monitoring-app   cpu: 13%/70%   2         5         4          38m
monitoring-app-hpa   Deployment/monitoring-app   cpu: 77%/70%   2         5         4          39m
monitoring-app-hpa   Deployment/monitoring-app   cpu: 65%/70%   2         5         4          40m
monitoring-app-hpa   Deployment/monitoring-app   cpu: 67%/70%   2         5         4          42m


```

#### Профилирование

Для анализа накладных расходов под нагрузкой с помощью встроенного эндпоинта net/http/pprof (:6060) были сняты профили процессорного времени (profile?seconds=10) и используемой кучи (heap / inuse_space).

Результаты тестирования представлены в файлах [pprof_heap_top.txt](test_results/result_anomaly_detect/pprof_heap_top.txt) и [pprof_cpu_top.txt](test_results/result_anomaly_detect/pprof_cpu_top.txt).


#### Тюнинг Redis

В конфигурации Helm-чарта установлены лимит оперативной памяти и политика вытеснения наименее востребованных ключей.

```
maxmemory 256mb
maxmemory-policy allkeys-lru
```


#### Дашборды

![Дашборд](images/dashboard.png)
![Дашборд](images/dashboard1.png)


#### Alertmanager

![Alertmanager](images/alert.png)


### Тестирование full-redis

Аналогичное тестирование было проведено в режиме full-redis.

```
./run_anomaly_detect_test5min_redis.sh
```

Результаты тестирования представлены в папке [test_results/result_anomaly_detect_redis](test_results/result_anomaly_detect_redis).

HPA поднял реплики с 2 до 5.

#### Основная статистика

| Type | Name | Request Count | Failure Count | Median Response Time | Average Response Time | Min Response Time | Max Response Time | Average Content Size | Requests/s | Failures/s |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| GET | /analyze/[id] cached | 269580 | 0 | 48 | 49.95 | 0.88 | 862.11 | 474.94 | 898.93 | 0.0 |
| POST | /telemetry | 115890 | 0 | 4 | 5.96 | 0.80 | 824.29 | 0.0 | 386.44 | 0.0 |
| | Aggregated | 385470 | 0 | 46 | 36.72 | 0.80 | 862.11 | 332.15 | 1285.37 | 0.0 |


#### Перцентили времени отклика (мс)

| Type | Name | 50% | 66% | 75% | 80% | 90% | 95% | 98% | 99% | 99.9% | 99.99% | 100% |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| GET | /analyze/[id] cached | 48 | 50 | 52 | 53 | 57 | 62 | 71 | 80 | 110 | 760 | 860 |
| POST | /telemetry | 4 | 6 | 7 | 8 | 12 | 15 | 20 | 24 | 41 | 67 | 820 |
| | Aggregated | 46 | 48 | 50 | 51 | 55 | 59 | 67 | 75 | 100 | 740 | 860 |

Разница с memory ~3%, RAM быстрее сети, вычисление O(1).