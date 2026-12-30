# Tells what an isolated program can do with files of the user that it may only read.

try() {
  local name=$1
  shift
  if "$@" >/dev/null 2>&1; then echo "$name=yes"; else echo "$name=no"; fi
}

echo "name=$(git config --global user.name)"
echo "note=$(cat ~/notes/old 2>/dev/null)"
echo "argument=$(cat "${1:-/nonexistent}" 2>/dev/null)"
try write-argument tee "${1:-/nonexistent}" <<<changed
try configure git config --global user.name evil
try write sh -c 'echo changed >~/notes/old'
try add touch ~/notes/new
try rights chmod 777 ~/notes/old
try beside touch ~/.settings/own
echo "end=yes"
