# Tells which hosts an isolated program reaches. Each argument is one with a web server at port 8080.

try() {
  local name=$1
  shift
  if "$@" >/dev/null 2>&1; then echo "$name=yes"; else echo "$name=no"; fi
}

# Shows the code of the server or the proxy, or 000 if there is no answer. Even addresses of the machine go to the proxy.
fetch() { curl -s -o /dev/null -m 10 --noproxy '' -w "$1" "${@:2}"; }

connects() { timeout 2 "$BASH" -c "exec 3<>/dev/tcp/$1/$2"; }

# Its own network refuses at once. The proxy would answer something.
own_server() {
  curl -s -m 2 http://localhost:9
  [ $? -eq 7 ]
}

echo "proxy=${https_proxy:-}"
for host in "$@"; do
  echo "${host//./-}=$(fetch '%{http_code}' "http://$host:8080/") $(fetch '%{http_connect}' --proxytunnel "http://$host:8080/")"
done
try direct connects 198.51.100.2 8080
try resolves getent hosts listed.example
try own own_server
echo "end=yes"
