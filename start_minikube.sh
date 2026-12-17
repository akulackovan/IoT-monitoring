#!/usr/bin/env bash
set -e

echo "=== 1. Запуск Minikube ==="
minikube start --cpus=2 --memory=4g
minikube status

echo "=== 2. Включение аддонов (HPA и Ingress) ==="
minikube addons enable metrics-server
minikube addons enable ingress

echo "=== 3. Подготовка пространств имён (namespaces) ==="
kubectl delete namespace monitoring --ignore-not-found=true
kubectl create namespace monitoring

echo "=== 4. Сборка и загрузка Docker-образа ==="
docker build -t monitoring-app:latest .
minikube image load monitoring-app:latest

echo "=== 5. Применение секретов и конфигов приложения ==="
kubectl apply -f deploy/k8s/secret.yaml
kubectl apply -f deploy/k8s/configmap.yaml

echo "=== 6. Установка Redis и стека мониторинга через Helm ==="
helm repo add bitnami https://charts.bitnami.com/bitnami
helm repo add prometheus-community https://prometheus-community.github.io/helm-charts
helm repo add grafana-community https://grafana-community.github.io/helm-charts
helm repo update

helm upgrade --install monitoring bitnami/redis --namespace monitoring -f deploy/helm/redis-values.yaml
helm upgrade --install prometheus prometheus-community/prometheus --namespace monitoring -f deploy/helm/prometheus-values.yaml

kubectl create configmap grafana-dashboard \
  --from-file=dashboard.json=deploy/grafana/dashboard.json \
  --from-file=dashboard-system.json=deploy/grafana/dashboard-system.json \
  --namespace monitoring \
  --dry-run=client -o yaml | kubectl apply -f -


helm upgrade --install grafana grafana-community/grafana \
  --namespace monitoring \
  -f deploy/helm/grafana-values.yaml

echo "=== 7. Ожидание готовности Redis перед запуском приложения ==="
kubectl wait --for=condition=ready pod -l app.kubernetes.io/name=redis -n monitoring --timeout=180s

echo "=== 8. Применение манифестов приложения (Deployment, Service, HPA, Ingress) ==="
kubectl apply -f deploy/k8s/

echo "=== 9. Ожидание запуска подов ==="
kubectl rollout status deployment/monitoring-app -n monitoring --timeout=300s
kubectl rollout status deployment/grafana -n monitoring --timeout=300s
kubectl wait --for=condition=ready pod -l app.kubernetes.io/name=grafana -n monitoring --timeout=60s
kubectl get all,ingress -n monitoring

echo "=== 10. Перебрасывание портов Grafana и Monitoring ==="
pkill -f "kubectl port-forward" || true
kubectl port-forward --address 0.0.0.0 svc/grafana 3000:80 -n monitoring >/tmp/pf-grafana.log 2>&1 &
kubectl port-forward svc/monitoring-app 8080:8080 -n monitoring >/tmp/pf-app.log 2>&1 &
sleep 2