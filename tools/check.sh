#!/usr/bin/env bash
# Check the combined Windows build on Linux. No game or personal recordings required.
set -euo pipefail
cd "$(dirname "$0")/.."
for cmd in go ffmpeg ffprobe node npm; do
  command -v "$cmd" >/dev/null || { echo "Missing $cmd" >&2; exit 1; }
done
(
  cd ui
  ./node_modules/.bin/tsc
  node --test test/*.mjs
  npm run build
)
go run ./tools/winres
go vet ./...
go test -count=1 ./...
go test -race ./internal/{analyze,app,recorder,server} -run 'Test(Recovery|RecordingReserve|AutoSetup|Review|Dismissed|ProgressCounters|RecentRate|Timing|GapsOverlapping|Settle|BackToCamp|UpgradeSoundPrompt)'
build=$(mktemp -d)
trap 'rm -rf "$build"' EXIT
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-H windowsgui" -o "$build/HuntRecorder.exe" .
test -s "$build/HuntRecorder.exe"
