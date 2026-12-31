#!/bin/sh
# The same work with this package, Go's driver and Rust's tiberius, against the pretend
# server of the tests (there is no TLS, and no database behind it): the time is that of
# the client, of the pretend server, and of the way between them. Seven turns, one program
# after the other; the best and the middle of each. Needs Go, Rust and python3.
# TURNS=3 is a shorter run, BINX=another-binx builds with another compiler.
set -eu
cd "$(dirname "$0")"

binx=${BINX:-binx}
dir=$(mktemp -d)
target=${CARGO_TARGET_DIR:-$dir/target}

(cd .. && $binx build bench/server.bx -o "$dir/server" && $binx build bench/speed.bx -o "$dir/speed" && $binx build --unchecked bench/speed.bx -o "$dir/tuned") >/dev/null
(cd go && nice go build -o "$dir/go" .)
(cd rust && nice cargo build -j2 --release --quiet --target-dir "$target")

(cd .. && exec "$dir/server") &
server=$!
trap 'kill $server 2>/dev/null || true; rm -rf "$dir"' EXIT
sleep 1

uptime
turn=0
while [ $turn -lt "${TURNS:-7}" ]; do
  "$dir/speed" >> "$dir/all.txt"
  TUNED=1 "$dir/tuned" | sed 's/|sqlserver|/|sqlserver (tuned)|/' >> "$dir/all.txt"
  "$target/release/sqlserverbench" >> "$dir/all.txt"
  "$dir/go" >> "$dir/all.txt"
  turn=$((turn + 1))
done
uptime

python3 - "$dir/all.txt" <<'P'
import statistics, sys
times, answers = {}, {}
for line in open(sys.argv[1]):
    what, who, ns, answer = line.strip().split("|")
    times.setdefault((what, who), []).append(int(ns))
    answers.setdefault(what, set()).add(answer)
names = ["sqlserver", "sqlserver (tuned)", "Rust", "Go"]
print("| ns for one, best / middle | " + " | ".join(names) + " |")
print("|---" * (len(names) + 1) + "|")
for what in dict.fromkeys(w for w, _ in times):
    cells = [f"{min(times[what, n]):,} / {statistics.median(times[what, n]):,.0f}" for n in names]
    print(f"| {what} | " + " | ".join(cells) + " |")
    if len(answers[what]) > 1:
        print(f"!! {what}: not the same answers: {answers[what]}")
P
