# Tells what an isolated program knows about its terminal, and then uses it.

try() {
  local name=$1
  shift
  if "$@" >/dev/null 2>&1; then echo "$name=yes"; else echo "$name=no"; fi
}

# The function above would replace what is asked about.
streams=
for number in 0 1 2; do
  if [ -t "$number" ]; then streams+="$number"; fi
done
if [ "${1:-}" = read ]; then
  echo "read=$(cat)"
  echo "streams=$streams"
  exit 4
fi
echo "streams=$streams"
echo "name=$(tty)"
echo "terminals=$(cd /dev/pts && echo *)"
try own test -O "$(tty)"
try controlling sh -c ': </dev/tty'
echo "size=$(stty size 2>/dev/null)"
try described ls "${TERMINFO_DIRS:-/nonexistent}/x/xterm"
if ! [ -t 0 ]; then
  echo "typed=$(cat)"
  echo "end=yes"
  exit
fi
trap 'echo "resized=$(stty size)"' WINCH
# The terminal shows ^C at the start of the line.
trap 'echo; echo "interrupted=yes"; echo "end=yes"; exit 3' INT
echo "ready=yes"
read -r word
echo "typed=$word"
echo "stopping=yes"
kill -STOP $$
echo "continued=yes"
while :; do sleep 0.1; done
