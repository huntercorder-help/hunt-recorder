#!/bin/bash
# Builds out/HuntRecorder.zip: the program, its guides, the licences and the
# complete source.
set -euo pipefail
cd "$(dirname "$0")/.."
rm -rf out && mkdir -p out/HuntRecorder/source
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-H windowsgui" -o out/HuntRecorder/HuntRecorder.exe .
sed 's/\r$//; s/$/\r/' tools/readme.txt > "out/HuntRecorder/Read me.txt"
cp LICENSES.txt docs/*.pdf out/HuntRecorder/
cp LICENSE out/HuntRecorder/LICENSE.txt
tar --exclude=./out --exclude=node_modules --exclude=.vercel --exclude='.env*' --exclude=./.git --exclude='*.exe' --exclude=./docs -cf - . | tar -C out/HuntRecorder/source -xf -
cd out && zip -qr HuntRecorder.zip HuntRecorder
