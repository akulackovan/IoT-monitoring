#!/usr/bin/env bash
set -e

mkdir -p test_results/accuracy

kubectl scale deployment monitoring-app --replicas=1 -n monitoring
kubectl patch hpa monitoring-app-hpa -n monitoring -p '{"spec":{"minReplicas":1,"maxReplicas":1}}'
kubectl rollout status deployment monitoring-app -n monitoring --timeout=60s

kubectl port-forward --address 0.0.0.0 svc/grafana 3000:80 -n monitoring >/tmp/pf-grafana.log 2>&1 &
kubectl port-forward svc/monitoring-app 8080:8080 -n monitoring >/tmp/pf-app.log 2>&1 &
sleep 2

echo "=== 1. Режим memory (чистый Go) ==="
curl -s -X POST http://localhost:8080/reset
curl -s -X POST http://localhost:8080/mode/memory
go run ./cmd/generator
curl -s http://localhost:8080/analyze/sensor-0 | python3 -m json.tool | tee test_results/accuracy/memory_sensor0_accuracy.json
curl -s "http://localhost:8080/metrics" > "test_results/accuracy/memory_metrics.txt"

echo "=== 2. Режим full-redis (Lua-скрипт Redis) ==="
curl -s -X POST http://localhost:8080/reset
curl -s -X POST http://localhost:8080/mode/full-redis
go run ./cmd/generator
curl -s http://localhost:8080/analyze/sensor-0 | python3 -m json.tool | tee test_results/accuracy/full_redis_sensor0_accuracy.json
curl -s "http://localhost:8080/metrics" | grep anomalies  > "test_results/accuracy/full_redis_metrics.txt"

sleep 20

kubectl scale deployment monitoring-app --replicas=2 -n monitoring
