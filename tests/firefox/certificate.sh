# Makes an authority that only this machine trusts, and a certificate of it for the web server.
# shellcheck disable=SC2154 # Nix sets the variable.
mkdir "$out"
cd "$out" || exit 1
openssl req -x509 -newkey rsa:2048 -nodes -days 36500 -subj "/CN=Test Authority" -keyout authority.key -out authority.pem \
  -addext "basicConstraints=critical,CA:TRUE" -addext "keyUsage=critical,keyCertSign"
openssl req -x509 -newkey rsa:2048 -nodes -days 365 -subj "/CN=localhost" -keyout server.key -out server.pem \
  -CA authority.pem -CAkey authority.key -addext "basicConstraints=critical,CA:FALSE" \
  -addext "subjectAltName=IP:127.0.0.1" -addext "extendedKeyUsage=serverAuth"
