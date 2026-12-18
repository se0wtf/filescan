#!/bin/sh
# The client has exited. Only metadata and the read-only NAS are available.
set -eu
read -r a
read -r b
test -n "$a" && test -n "$b"
export XDG_DATA_HOME=/tmp/data
base=http://127.0.0.1:8080/api/v1
wget -qO /tmp/drive "$base/snapshots/$a/entries?directory=docs"
grep -q '"path":"docs/toto.txt"' /tmp/drive
wget -qO /tmp/search "$base/search?q=toto"
grep -q '"path":"docs/toto.txt"' /tmp/search
echo "Verified M6 browsing and search after disconnecting both drives"
filescan scan /fixtures/nas --database /state/filescan.db --quiet >/tmp/nas
nas=$(sed -n 's/.*"scan_id":"\([^"]*\)".*/\1/p' /tmp/nas)
test -n "$nas"
api=http://127.0.0.1:8080/api/v1/comparisons
payload=$(printf '{"source":[{"snapshot_id":"%s"},{"snapshot_id":"%s"}],"target":[{"snapshot_id":"%s"}]}' "$a" "$b" "$nas")
wget -qO /tmp/job --header 'Content-Type: application/json' --post-data "$payload" "$api"
id=$(sed -n 's/.*"id":"\([^"]*\)","mode":"content".*/\1/p' /tmp/job)
test -n "$id"
for n in $(seq 1 50); do
  wget -qO /tmp/result "$api/$id"
  if grep -q '"state":"complete"' /tmp/result; then break; fi
  sleep 0.1
done
grep -q '"count_percent":60,"byte_percent":60' /tmp/result
grep -q '"modified":{"count":2,"bytes":8192}' /tmp/result
wget -qO /tmp/files "$api/$id/results"
grep -q '"path":"docs/edit.txt"' /tmp/files
grep -q '"path":"docs/gone.txt"' /tmp/files
if grep -q '"path":"docs/save.txt"' /tmp/files; then exit 1; fi
echo 'Verified A7 from two disconnected drives and a read-only NAS'
