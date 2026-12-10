import os
from locust import HttpUser, constant_throughput, task

CACHE_MODE = os.getenv("CACHE_MODE", "true").lower()

class AnalyzeUser(HttpUser):
    wait_time = constant_throughput(10)

    @task
    def analyze(self):
        self.client.get(f"/analyze?cache={CACHE_MODE}", name=f"GET /analyze cache={CACHE_MODE}")
