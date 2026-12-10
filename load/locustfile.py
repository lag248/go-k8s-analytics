import itertools
from datetime import datetime, timezone

from locust import HttpUser, constant_throughput, task

_counter = itertools.count()

class IngestUser(HttpUser):
    # 10 tasks/second per virtual user is a target, not a guarantee.
    wait_time = constant_throughput(10)

    @task
    def send_metric(self):
        index = next(_counter)
        rps = 100.0 + ((index % 11) - 5) * 0.5
        if index % 97 == 0:
            rps += 25.0
        payload = {
            "timestamp": datetime.now(timezone.utc).isoformat(),
            "cpu_percent": 35.0 + (index % 30),
            "rps": rps,
        }
        self.client.post("/ingest", json=payload, name="POST /ingest")
