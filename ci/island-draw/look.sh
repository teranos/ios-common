#!/usr/bin/env bash
# 「[Opus 5.6] What run.sh drew, printed: this branch only.」
(bash run.sh)
echo "run.sh ended $?"
set +ex
say() { echo "PICTURE $1"; base64 -b 4000 -i "$2" | sed 's/^/B64 /'; echo "END $1"; }
for f in seen/expanded-*.png; do
  n=$(basename "$f" .png)
  sips -c 700 1206 --cropOffset 0 0 "$f" --out "/tmp/p-$n.png" > /dev/null
  say "$n" "/tmp/p-$n.png"
done
for n in shade lock-choice lock-text; do
  sips -c 700 1206 --cropOffset 1800 0 "seen/$n.png" --out "/tmp/p-$n.png" > /dev/null
  say "$n" "/tmp/p-$n.png"
  sips -Z 700 "seen/$n.png" --out "/tmp/w-$n.png" > /dev/null
  say "whole-$n" "/tmp/w-$n.png"
done
grep -E "EXPANDED|error:" seen/expanded.txt | head -30
