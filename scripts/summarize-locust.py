#!/usr/bin/env python3
"""Print a compact Markdown summary from one or more Locust *_stats.csv files."""

from __future__ import annotations

import csv
import sys
from pathlib import Path


def number(row: dict[str, str], *names: str) -> float:
    for name in names:
        value = row.get(name, "")
        if value not in (None, ""):
            try:
                return float(value)
            except ValueError:
                pass
    return 0.0


def load_stats(path: Path) -> dict[str, str]:
    with path.open("r", encoding="utf-8-sig", newline="") as handle:
        rows = list(csv.DictReader(handle))
    if not rows:
        raise ValueError(f"CSV пустой: {path}")
    aggregated = next((row for row in rows if row.get("Name", "").lower() == "aggregated"), rows[-1])
    return aggregated


def main() -> int:
    if len(sys.argv) < 2:
        print(f"Использование: {Path(sys.argv[0]).name} <locust_stats.csv> [ещё CSV ...]", file=sys.stderr)
        return 2

    print("| Прогон | Запросы | Ошибки | Успешно, % | Средняя, мс | p95, мс | RPS |")
    print("|---|---:|---:|---:|---:|---:|---:|")
    for raw_path in sys.argv[1:]:
        path = Path(raw_path)
        try:
            row = load_stats(path)
        except (OSError, ValueError) as exc:
            print(f"Ошибка: {exc}", file=sys.stderr)
            return 1

        requests = int(number(row, "Request Count"))
        failures = int(number(row, "Failure Count"))
        success = (requests - failures) / requests * 100 if requests else 0.0
        average = number(row, "Average Response Time")
        p95 = number(row, "95%", "95.0%")
        rps = number(row, "Requests/s")
        print(
            f"| {path.stem.removesuffix('_stats')} | {requests} | {failures} | "
            f"{success:.2f} | {average:.2f} | {p95:.2f} | {rps:.2f} |"
        )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
