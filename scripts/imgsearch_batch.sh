#!/bin/bash
mkdir -p /tmp/imgsearch
run() {
  local name=$1; shift
  local query=$1; shift
  local gl=${1:-us}
  z-ai image-search -q "$query" --count 4 --gl "$gl" -o "/tmp/imgsearch/$name.json" >/dev/null 2>&1 &
}
run tarisland "Tarisland MMORPG game official square app logo icon" us
run point-blank "Point Blank Zepetto FPS game official logo icon square" us
run hyper-front "Hyper Front NetEase mobile FPS game official logo icon square" us
run eternal-city "Eternal City NetEase mobile game official app logo icon square" us
run city-of-crime "City of Crime Gang Wars mobile game official app logo icon square" us
run lumia-saga "Lumia Saga mobile game official app logo icon square" us
run ys6 "YS6 Ys 6 mobile VNG game official logo icon square" vn
wait
echo DONE
ls -la /tmp/imgsearch/
