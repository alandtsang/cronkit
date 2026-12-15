import csv
import re
import statistics
import sys

groups = {m: [] for m in "ABC"}
with open(sys.argv[1]) as f:
    for row in csv.DictReader(f, delimiter="\t"):
        if row["status"] == "valid":
            groups[row["mode"]].append(dict(re.findall(r"(\w+)=([^\s]+)", row["metrics"])))
for m, rows in groups.items():
    print(f"{m}: {len(rows)} valid runs")
def duration(v):
    units = {"ns": 1e-6, "us": .001, "µs": .001, "ms": 1, "s": 1000}
    return sum(float(n)*units[u] for n,u in re.findall(r"([0-9.]+)(ns|us|µs|ms|s)", v))
for key in ("producer_tps", "consumer_tps", "consumer_observed_tps", "producer_p99", "attempt_p99"):
    med = {}
    for m, rows in groups.items():
        vals = [duration(r[key]) if key.endswith("p99") else float(r[key]) for r in rows]
        if vals:
            med[m] = statistics.median(vals)
            print(f"{key} {m}: median={med[m]:.3f} range={min(vals):.3f}..{max(vals):.3f}")
    for m in "BC":
        if "A" in med and m in med and med["A"]:
            print(f"{key} {m}/A change={(med[m]/med['A']-1)*100:+.2f}%")
print("Diagnostic only; require >=3 matched valid rounds and review drops/environment before gate.")
