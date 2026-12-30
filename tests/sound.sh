# Plays and records in the ways of PipeWire and PulseAudio, and tells what has worked. Each line is a name and a value.

format=(--raw --format s16 --rate 48000 --channels 1)

# Recording never ends by itself. What counts is whether anything arrives, even silence.
records() {
  local name=$1 file
  shift
  file=$(mktemp)
  timeout 4 "$@" >"$file" 2>/dev/null
  if [ -s "$file" ]; then echo "$name=yes"; else echo "$name=no"; fi
}

try() {
  local name=$1
  shift
  if "$@" >/dev/null 2>&1; then echo "$name=yes"; else echo "$name=no"; fi
}

tone() { yes "$(printf '\100\100\100\100\300\300\300\300')" | tr -d '\n' | head -c "$1"; }

case $1 in
play)
  tone 192000 >"$HOME/tone"
  try native timeout 10 pw-cat --playback "${format[@]}" "$HOME/tone"
  try alsa timeout 10 aplay --file-type raw --format S16_LE --rate 48000 --channels 1 "$HOME/tone"
  try pulse timeout 10 pacat --playback --raw --format=s16le --rate=48000 --channels=1 "$HOME/tone"
  ;;
record)
  # Both ways at the same time lead to a single question.
  records native pw-cat --record "${format[@]}" - &
  records pulse pacat --record --raw --format=s16le --rate=48000 --channels=1 &
  wait
  ;;
spy)
  # What the speaker plays belongs to other programs.
  records speaker pw-cat --record "${format[@]}" -P '{ stream.capture.sink=true }' -
  records monitor pacat --record --raw --device=speaker.monitor
  try questions sh -c "pw-metadata -n calypso | grep -q Found"
  echo "nodes=$(pw-cli ls Node 2>/dev/null | grep -o 'node.name = .*' | cut -d'"' -f2 | sort | tr '\n' ' ')"
  ;;
esac
echo "end=yes"
