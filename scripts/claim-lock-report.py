import os
import pathlib
import re
import statistics
import sys

root = pathlib.Path(sys.argv[1])
for mode in "ABCD":
    values = []
    for round in range(1, 5):
        s = (root / f"{round}-{mode}.log").read_text()
        line = next(x for x in s.splitlines() if "AB mode=" in x)
        m = dict(re.findall(r"(\w+)=([^\s]+)", line))
        assert m["performance_valid"] == "true"
        assert m["completed"] == m["success"] == m["n"]
        assert int(m["n"]) == int(os.environ.get("AB_N", "10000")), "unexpected task count"
        assert m["valid_latency_samples"] == m["n"]
        assert m["duplicates"] == m["clock_anomalies"] == "0"
        def ms(v):
            for suffix, factor in [("ms",1),("µs",.001),("ns",.000001),("s",1000)]:
                if v.endswith(suffix):
                    return float(v[:-len(suffix)]) * factor
            raise ValueError(v)
        stats = {(p,k):int(v) for p,k,v in re.findall(r"AB_MYSQL phase=(\w+) (\w+)=(\d+)",s)}
        delta = lambda k: stats["after",k]-stats["after_producer",k]
        values.append([float(m["producer_tps"]),float(m["consumer_tps"]),ms(m["attempt_p99"]),delta("Innodb_row_lock_waits"),delta("Innodb_row_lock_time"),delta("Innodb_rows_read")])
    print(mode)
    for name, series in zip(["producer_tps","consumer_tps","attempt_p99_ms","consumer_waits","consumer_wait_ms","consumer_rows_read"],zip(*values)):
        print(f"  {name}: median={statistics.median(series):.3f} range={min(series):.3f}..{max(series):.3f}")
