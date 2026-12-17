"""Check actual instrumented Go statement counts, including examples and load driver."""
from collections import defaultdict
from pathlib import Path
import sys


def check(profile):
    counts = defaultdict(lambda: [0, 0])
    for row in Path(profile).read_text().splitlines()[1:]:
        span, statements, hits = row.split()
        name = span.split(":")[0]
        for key in (name, name.rsplit("/",1)[0], "total"):
            counts[key][1] += int(statements)
            if int(hits):
                counts[key][0] += int(statements)
    for name,(hit,total) in sorted(counts.items()):
        print(f"{name:<38} {hit:4}/{total:4} {100*hit/total:6.2f}%")
    for package in ["agentbox","agentbox/examples","agentbox/benchmarks/scripts","total"]:
        hit,total = counts[package]
        if total==0 or hit*100 <= 80*total:
            raise SystemExit(package+" must exceed 80% statement coverage")


if __name__=="__main__":
    check(sys.argv[1] if len(sys.argv)>1 else ".tools/profile")
