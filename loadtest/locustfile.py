import os
import random
import urllib.request
from datetime import datetime, timezone
from locust import FastHttpUser, between, events, task


class TelemetryConfig:
    CPU_MIN = float(os.getenv("CPU_MIN", 10))
    CPU_MAX = float(os.getenv("CPU_MAX", 80))
    CPU_BASE_VALUE = float(os.getenv("CPU_BASE_VALUE", 25))
    CPU_MAX_STEP = float(os.getenv("CPU_MAX_STEP", 2))
    CPU_ANOMALY_PROB = float(os.getenv("CPU_ANOMALY_PROB", 0.025))
    CPU_ANOMALY_MULTIPLIER = float(os.getenv("CPU_ANOMALY_MULTIPLIER", 3))

    RPS_MIN = float(os.getenv("RPS_MIN", 50))
    RPS_MAX = float(os.getenv("RPS_MAX", 500))
    RPS_BASE_VALUE = float(os.getenv("RPS_BASE_VALUE", 300))
    RPS_MAX_STEP = float(os.getenv("RPS_MAX_STEP", 30))
    RPS_ANOMALY_PROB = float(os.getenv("RPS_ANOMALY_PROB", 0.025))
    RPS_ANOMALY_MULTIPLIER = float(os.getenv("RPS_ANOMALY_MULTIPLIER", 3))


@events.init_command_line_parser.add_listener
def _(parser):
    parser.add_argument("--seed", type=int, default=42, help="Базовый seed для воспроизводимости")
    parser.add_argument("--sensors", type=int, default=50, help="Количество симулируемых датчиков")
    parser.add_argument(
        "--anomaly-prob",
        type=float,
        default=None,
        help="Переопределить вероятность аномалии для CPU и RPS",
    )

    
def generate_value(
    rng: random.Random,
    base_value: float,
    max_step: float,
    min_val: float,
    max_val: float,
    anomaly_prob: float,
    anomaly_multiplier: float,
) -> tuple[float, bool]:
    delta = (rng.random() * 2.0 - 1.0) * max_step
    value = base_value + delta

    if value < min_val:
        value = min_val
    if value > max_val:
        value = max_val

    is_anomaly = False
    if rng.random() < anomaly_prob:
        value *= anomaly_multiplier
        is_anomaly = True

    return value, is_anomaly



class IoTDeviceUser(FastHttpUser):
    wait_time = between(0.01, 0.03)
    _counter = 0

    def on_start(self):
        opts = self.environment.parsed_options
        IoTDeviceUser._counter += 1
        pid = os.getpid()
        self.device_id = f"sensor-{pid}-{IoTDeviceUser._counter}"
        self.rng = random.Random(opts.seed + pid + IoTDeviceUser._counter)

    @task(3)
    def send_telemetry(self):
        opts = self.environment.parsed_options
        cfg = TelemetryConfig

        cpu_prob = opts.anomaly_prob if opts.anomaly_prob is not None else cfg.CPU_ANOMALY_PROB
        rps_prob = opts.anomaly_prob if opts.anomaly_prob is not None else cfg.RPS_ANOMALY_PROB

        cpu_val, cpu_anomaly = generate_value(
            self.rng,
            cfg.CPU_BASE_VALUE,
            cfg.CPU_MAX_STEP,
            cfg.CPU_MIN,
            cfg.CPU_MAX,
            cpu_prob,
            cfg.CPU_ANOMALY_MULTIPLIER,
        )
        rps_val, rps_anomaly = generate_value(
            self.rng,
            cfg.RPS_BASE_VALUE,
            cfg.RPS_MAX_STEP,
            cfg.RPS_MIN,
            cfg.RPS_MAX,
            rps_prob,
            cfg.RPS_ANOMALY_MULTIPLIER,
        )

        payload = {
            "device": self.device_id,
            "timestamp": datetime.now(timezone.utc).isoformat(),
            "CPU": round(cpu_val, 2),
            "RPS": round(rps_val, 2),
            "CPU_anomaly": cpu_anomaly,
            "RPS_anomaly": rps_anomaly,
        }

        self.client.post("/telemetry", json=payload, name="/telemetry")

    @task(7)
    def get_analysis(self):
        self.client.get(f"/analyze/{self.device_id}", name="/analyze/[id] cached")
