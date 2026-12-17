#!/usr/bin/env bash
set -e

MODES=("memory" "cache" "redis-calc" "full-redis")

kubectl port-forward --address 0.0.0.0 svc/grafana 3000:80 -n monitoring >/tmp/pf-grafana.log 2>&1 &
kubectl port-forward svc/monitoring-app 8080:8080 -n monitoring >/tmp/pf-app.log 2>&1 &
sleep 2

kubectl patch hpa monitoring-app-hpa -n monitoring -p '{"spec":{"minReplicas":1,"maxReplicas":1}}'
kubectl scale deployment monitoring-app --replicas=1 -n monitoring
kubectl rollout status deployment monitoring-app -n monitoring --timeout=60s

echo "=== Состояние кластера ==="
kubectl get pods,hpa,ingress -n monitoring

cd loadtest
source venv/bin/activate
mkdir -p ../test_results/comparison

for mode in "${MODES[@]}"; do
  echo "=== Тестируем режим: $mode ==="

  mkdir -p "../test_results/comparison/${mode}"

  # --- 1. Locust (клиентская latency + RPS) ---
  echo "--- Locust: 70 users, 1 мин ---"
  curl -s -X POST "http://localhost:8080/reset"
  curl -s -X POST "http://localhost:8080/mode/$mode"

  locust -f locustfile.py --headless --processes 8 \
    --users 70 --spawn-rate 20 --run-time 1m --only-summary \
    --host http://localhost:8080 \
    --csv="../test_results/comparison/${mode}/${mode}" \
    --logfile="../test_results/comparison/${mode}/${mode}.log"

  curl -fS "http://localhost:8080/metrics" > "../test_results/comparison/${mode}/metrics.txt"

  echo "--- curl: серверная latency (2000 запросов) ---"
  curl -s -X POST "http://localhost:8080/reset"
  curl -s -X POST "http://localhost:8080/mode/$mode"
  sleep 2

  for i in $(seq 1 60); do
    curl -s -X POST http://localhost:8080/telemetry \
      -H "Content-Type: application/json" \
      -d "{\"device\":\"sensor-0\",\"timestamp\":\"$(date -u +%Y-%m-%dT%H:%M:%SZ)\",\"CPU\":25,\"RPS\":300,\"CPU_anomaly\":false,\"RPS_anomaly\":false}" \
      -o /dev/null
  done
  sleep 2

  for i in $(seq 1 100); do
    curl -s -o /dev/null http://localhost:8080/analyze/sensor-0
  done

  for i in $(seq 1 2000); do
    curl -s -o /dev/null -w "%{time_total}\n" http://localhost:8080/analyze/sensor-0
  done > "../test_results/comparison/${mode}/curl_results.txt"

  awk '{sum+=$1; n++} END {printf "curl avg=%.2f ms (n=%d)\n", sum/n*1000, n}' \
    "../test_results/comparison/${mode}/curl_results.txt" \
    > "../test_results/comparison/${mode}/curl_summary.txt"

  awk '{print $1}' "../test_results/comparison/${mode}/curl_results.txt" | sort -n | \
    awk '{a[NR]=$1} END {printf "curl p50=%.2f ms\ncurl p95=%.2f ms\ncurl p99=%.2f ms\n", a[int(NR*0.50)]*1000, a[int(NR*0.95)]*1000, a[int(NR*0.99)]*1000}' \
    >> "../test_results/comparison/${mode}/curl_summary.txt"

  cat "../test_results/comparison/${mode}/curl_summary.txt"

  curl -s -X POST "http://localhost:8080/reset"
  sleep 2

done

kubectl patch hpa monitoring-app-hpa -n monitoring -p '{"spec":{"minReplicas":2,"maxReplicas":5}}'
kubectl scale deployment monitoring-app --replicas=2 -n monitoring