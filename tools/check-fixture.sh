#!/usr/bin/env bash
# Usage: tools/check-fixture.sh <bundle.tar.gz> <file-of-forbidden-strings>
#
# Greps a fixture bundle, every file name and every file body, for each string
# in the list, ignoring case, and fails if any is found. The list holds the
# real names, domains, IP addresses, user names and account IDs the bundle must
# not contain, one per line; blank lines and lines starting with # are ignored.
#
# Exit 0: none found. Exit 1: at least one found (each is printed with the
# file it is in). Exit 2: the check could not run, including an empty list,
# because an empty list would pass any bundle.
#
# The list must hold every distinct word of the cluster's and the account's names, not only the
# full names. A string is looked for as written: the list "example-cluster" does not find
# "example-dpa", and a committed fixture bundle held exactly that. For each name, list the name
# whole and each of its words ("example-cluster", "example", "prod", "eude"); likewise the
# infrastructure name, the IBM Cloud account name and ID, the API host's labels, and the user name's
# parts. For a listed name with a word that is not itself listed, the script prints a note on stderr
# (it cannot add the words, because a list also holds addresses and e-mail addresses).
set -u

if [ "$#" -ne 2 ]; then
  echo "usage: $0 <bundle.tar.gz> <file-of-forbidden-strings>" >&2
  exit 2
fi
bundle=$1
list=$2
[ -f "$bundle" ] || { echo "check-fixture: no bundle at $bundle" >&2; exit 2; }
[ -f "$list" ] || { echo "check-fixture: no list of strings at $list" >&2; exit 2; }

patterns=$(mktemp) || exit 2
dir=$(mktemp -d) || exit 2
trap 'rm -rf "$patterns" "$dir"' EXIT

tr -d '\r' < "$list" | grep -v -e '^[[:space:]]*#' -e '^[[:space:]]*$' > "$patterns"
if [ ! -s "$patterns" ]; then
  echo "check-fixture: $list holds no strings, so nothing would be checked" >&2
  exit 2
fi

# A string in the list is looked for as written. A bundle that holds a word of a listed name (the
# DataProtectionApplication "zorblat-dpa" in a bundle whose list held "zorblat-prod-eude") passes. Say
# which words of a listed name are not themselves in the list; the exit status is not changed.
while IFS= read -r s; do
  echo "$s" | tr -c 'A-Za-z0-9\n' '\n' | while IFS= read -r word; do
    [ "${#word}" -ge 4 ] && echo "$word" | grep -q '[A-Za-z]' && [ "$word" != "$s" ] || continue
    grep -q -F -x -i -e "$word" "$patterns" ||
      echo "check-fixture: note: the list holds \"$s\" but does not hold the word \"$word\"; a bundle that holds only that word passes" >&2
  done
done < "$patterns"
tar -xzf "$bundle" -C "$dir" || { echo "check-fixture: cannot unpack $bundle" >&2; exit 2; }

found=0
# File names: the paths inside the bundle.
if names=$(cd "$dir" && find . -type f | sed 's|^\./||' | grep -F -i -f "$patterns"); then
  echo "found in file names:" >&2
  echo "$names" >&2
  found=1
fi
# File bodies: print each match, with the file, once per string.
while IFS= read -r s; do
  if hits=$(cd "$dir" && grep -r -F -i -l -e "$s" . 2>/dev/null); then
    echo "found \"$s\" in: $(echo "$hits" | sed 's|^\./||' | tr '\n' ' ')" >&2
    found=1
  fi
done < "$patterns"

if [ "$found" -ne 0 ]; then
  exit 1
fi
echo "check-fixture: checked $(wc -l < "$patterns" | tr -d ' ') strings against $(cd "$dir" && find . -type f | wc -l | tr -d ' ') files in $bundle: none found"
