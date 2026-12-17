#!/bin/sh
set -eu
export FILESCAN_DATABASE=/tmp/client.db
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
