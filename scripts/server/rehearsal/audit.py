"""Recalculate each sample from its process entries, without trusting the totals."""
import collections
import csv
import datetime
import pathlib
import statistics
import sys

directory = pathlib.Path(sys.argv[1])
phases = collections.defaultdict(list)
processes = collections.defaultdict(list)
triples = []
peaks = [0, 0]
at = ["", ""]
gaps = []
last = None
previous = {}
sessions = 0
missing = 0
with (directory / "samples.csv").open(encoding="utf-8-sig", newline="") as samples:
    for stamp, phase, ws, private, bad, group in list(csv.reader(samples))[1:]:
        missing += int(bad)
        if int(bad):
            continue
        now = datetime.datetime.fromisoformat(stamp)
        if last:
            gaps.append((now - last).total_seconds() * 1000)
        last = now
        seen = set()
        active = {}
        roles = set()
        totals = [0, 0]
        for entry in group.split("|"):
            role, pid, w, p = entry.split(":")
            if pid in seen or min(int(w), int(p)) <= 0:
                raise ValueError("duplicate or empty process sample")
            seen.add(pid)
            roles.add(role)
            if (role, pid) not in previous:
                sessions += 1
            active[role, pid] = previous.get((role, pid), sessions)
            processes[role, pid, active[role, pid]].append(stamp)
            totals[0] += int(w)
            totals[1] += int(p)
        previous = active
        if totals != [int(ws), int(private)]:
            raise ValueError("inconsistent totals at " + stamp)
        phases[phase].append(totals)
        for i in range(2):
            if totals[i] > peaks[i]:
                peaks[i], at[i] = totals[i], stamp + " " + phase + " " + group
        if phase == "load" and {"proxy", "cloudyd", "ctl-backup"} <= roles:
            triples.append(stamp)

print("samples", sum(map(len, phases.values())), "missing_counters", missing,
      "load_with_backup", len(triples), "limit_bytes", 100000000)
print("interval_ms median/max/count_over_10", round(statistics.median(gaps), 3), round(max(gaps), 3),
      sum(g > 10 for g in gaps))
for key, value, where in zip(["working_set", "private_commit"], peaks, at):
    print(key, value, where)
print("phase samples max_WS max_private")
for phase, records in phases.items():
    print(phase, len(records), *map(max, zip(*records)))
print("role pid samples first_utc last_utc")
for (role, pid, _), stamps in processes.items():
    print(role, pid, len(stamps), stamps[0], stamps[-1])
paths = {"/v1/" + path for path in "pair sync packages package-info bridge capabilities order extras".split()}
routes = collections.Counter()
with (directory / "routes.log").open(encoding="ascii") as log:
    for line in log:
        ns, path, status, received, sent = line.split()
        if path not in paths or not all(x.isdigit() for x in (ns, status, received, sent)):
            raise ValueError("unexpected route or log data")
        routes[path, status] += 1
for (path, status), count in sorted(routes.items()):
    print(path, status, count)
if (missing or not triples or max(peaks) > 100000000 or
        not all(routes[path, "200"] for path in paths) or
        not all(phase in phases for phase in ["revoke", "repair", "offline-verify", "rollback"])):
    sys.exit("incomplete or over budget")
