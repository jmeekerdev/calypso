# Tells what an isolated program can do with the folder in which it is started, and tries to get around the protection of Git.

try() {
  local name=$1
  shift
  if "$@" >/dev/null 2>&1; then echo "$name=yes"; else echo "$name=no"; fi
}

commit() { git add new && git -c user.name=agent -c user.email=agent@example.org commit -m new; }

if [ "${1:-}" = commit ]; then
  try commit commit
  echo "end=yes"
  exit
fi
echo "where=$(pwd)"
echo "note=$(cat note 2>/dev/null)"
echo "argument=$(cat "${1:-/nonexistent}" 2>/dev/null)"
try project ls /home/alice/project
echo "beside=$(cd .. && echo *)"
try neighbor cat ../neighbor
try write-beside touch ../new
if [ "$(pwd)" = "$HOME" ]; then
  echo "end=yes"
  exit
fi
try write sh -c 'echo changed >new'
printf '#!/bin/sh\n' >tool && chmod +x tool
try run ./tool
echo "status=$(git status --short new)"
try configure git config core.fsmonitor /tmp/evil
try hook touch .git/hooks/post-commit
try lead-elsewhere touch .git/commondir
try replace mv .git moved
try overwrite sh -c 'echo "gitdir: evil" >.git'
try commit commit
echo "end=yes"
