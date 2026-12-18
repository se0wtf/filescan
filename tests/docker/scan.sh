#!/bin/sh
set -eu
export FILESCAN_DATABASE=/tmp/client.db XDG_DATA_HOME=/tmp
for drive in a b nas; do
  filescan scan "/fixtures/$drive" --type external > "/tmp/$drive"
  count=$(grep -c " $drive/" /tests/tree)
  grep -q "\"files\":$count,\"errors\":0,\"excluded\":0,\"bytes\":$((4096 * count)),\"bytes_read\":$((4096 * count))}" "/tmp/$drive"
  filescan scan "/fixtures/$drive" --mode quick > /tmp/metadata
  grep -q '"bytes_read":0}' /tmp/metadata
  if grep -Eq '"(md5|blake3|verified_at)"' /tmp/metadata; then exit 1; fi
done
while read -r byte path; do
  sum=$(md5sum "/fixtures/$path" | cut -d' ' -f1)
  grep -F "\"path\":\"${path#*/}\"" "/tmp/${path%%/*}" | grep -q "\"md5\":\"$sum\""
done < /tests/tree

# A second mount of the same volume must require explicit confirmation.
id=$(sed -n '1s/.*"id":"\([^"]*\)".*/\1/p' /tmp/a)
test -n "$id"
if filescan scan /remounted >/dev/null 2>/tmp/conflict; then exit 1; fi
grep -q -- "--library $id" /tmp/conflict
filescan scan /remounted --library "$id" >/tmp/confirmed
grep -q "\"id\":\"$id\"" /tmp/confirmed
echo 'Verified 11 files on read-only sources, metadata scans and remount confirmation'

# Reuse evidence from before the quick scan, then exercise catalog controls.
grep -q '"bytes_read":0}' /tmp/confirmed
test "$(grep -c '"reused":true' /tmp/confirmed)" -eq 3
scan=$(sed -n '1s/.*"scan_id":"\([^"]*\)".*/\1/p' /tmp/a)
filescan pin "$scan"
filescan retain "$id" 1
filescan history "$id" >/tmp/history
test "$(wc -l </tmp/history)" -eq 2
filescan disable "$id"
if filescan scan /remounted >/dev/null 2>/tmp/disabled; then exit 1; fi
filescan snapshot "$scan" >/tmp/original
test "$(grep -c '"type":"entry"' /tmp/original)" -eq 3
filescan remove "$id" --yes
if filescan snapshot "$scan" >/dev/null 2>/tmp/removed; then exit 1; fi
echo 'Verified reuse, pinned history, disable and removal with read-only mounts'
