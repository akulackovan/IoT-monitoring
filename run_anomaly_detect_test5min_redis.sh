#!/usr/bin/env bash
set -e


cd loadtest
source venv/bin/activate

result_folder="../test_results/result_anomaly_detect_redis/"
hpa_scaling_file="$result_folder/hpa_scaling.log"
result_file="$result_folder/locust_anomaly_detect.log"
prometheus_file="$result_folder/prometheus_metrics.log"
sample_sensor_state_file="$result_folder/sample_sensor_state.json"
k8s_final_status_file="$result_folder/k8s_final_status.log"
metrics_status_file="$result_folder/metrics.log"
pprof_cpu_file="$result_folder/pprof_cpu_top.txt"
pprof_heap_file="$result_folder/pprof_heap_top.txt"

mkdir -p "$result_folder"

echo "=== Состояние кластера ==="


echo "=== Нагрузочное тестирование: на 5 мин, монитор авто-масштабирования, latency < 50 мс ==="
kubectl patch hpa monitoring-app-hpa -n monitoring -p '{"spec":{"minReplicas":2,"maxReplicas":5}}'
kubectl scale deployment monitoring-app --replicas=2 -n monitoring
sleep 5
kubectl get pods,hpa,ingress -n monitoring

kubectl port-forward --address 0.0.0.0 svc/grafana 3000:80 -n monitoring >/tmp/pf-grafana.log 2>&1 &
kubectl port-forward svc/monitoring-app 8080:8080 -n monitoring >/tmp/pf-app.log 2>&1 &
sleep 2
echo "=== 2. Запускаем фоновую запись масштабирования HPA ==="
kubectl get hpa -n monitoring -w > "$hpa_scaling_file" &
HPA_PID=$!

echo "=== 3. Основной 5-минутный нагрузочный тест (500+ RPS) ==="
curl -s -X POST "http://localhost:8080/reset"
curl -s -X POST http://localhost:8080/mode/full-redis


locust -f locustfile.py --headless --processes 4 \
  --users 75 --spawn-rate 15 --run-time 5m --only-summary \
  --host http://localhost:8080 \
  --csv="$result_folder/main_5min" \
  --logfile="$result_file" &
LOCUST_PID=$!

sleep 30
echo "=== 4. Снимаем CPU и Heap профиль Go (pprof) под нагрузкой ==="
POD=$(kubectl get pod -l app=monitoring-app -n monitoring -o jsonpath='{.items[0].metadata.name}')
kubectl port-forward pod/$POD 6060:6060 -n monitoring >/dev/null 2>&1 &
PF6060_PID=$!
sleep 2
go tool pprof -top http://localhost:6060/debug/pprof/profile?seconds=10 | tee "$pprof_cpu_file"
go tool pprof -top http://localhost:6060/debug/pprof/heap | tee "$pprof_heap_file"

kill $PF6060_PID 2>/dev/null || true

wait $LOCUST_PID

kill $HPA_PID 2>/dev/null || true

curl -s http://localhost:8080/metrics | grep -E "anomalies_|http_requests_total" > "$prometheus_file"
curl -s http://localhost:8080/analyze/sensor-0 > "$sample_sensor_state_file"
kubectl get pods,hpa -n monitoring > "$k8s_final_status_file"
curl -s "http://localhost:8080/metrics" > "$metrics_status_file"
curl -s -X POST "http://localhost:8080/reset"

echo "=== Тестирование выполнено ==="
kubectl get pods,hpa,ingress -n monitoring
