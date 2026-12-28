#!/bin/sh
# The same work in BinX (default, and tuned with --unchecked), Go and Rust, in
# turns: bench/run.sh [turns]
set -eu
cd "$(dirname "$0")/.."
out=$(mktemp -d)
binx build bench/speed.bx -o "$out/binx" > /dev/null 2>&1
binx build --unchecked bench/speed.bx -o "$out/tuned" > /dev/null 2>&1
(cd bench/go && go build -o "$out/go" .)
(cd bench/rust && cargo build --release --quiet)
for turn in $(seq "${1:-3}"); do
  uptime
  for name in binx tuned go; do
    echo "== $name"
    nice "$out/$name"
  done
  echo "== rust"
  nice bench/rust/target/release/speed
done
