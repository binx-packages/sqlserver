#!/bin/sh
# The certificates of the tests, made again: tests/data/make.sh. They're for these tests
# only, and their keys are public.
set -eu
cd "$(dirname "$0")"
days=9000

ec() { openssl ecparam -name prime256v1 -genkey -noout | openssl pkcs8 -topk8 -nocrypt; }

authority() {
  ec > "$1.key"
  openssl req -x509 -new -key "$1.key" -sha256 -days $days -subj "/CN=$2" \
    -addext "basicConstraints=critical,CA:TRUE" -addext "keyUsage=critical,keyCertSign" -out "$1.pem"
}

server() {
  ec > "$1.key"
  openssl req -new -key "$1.key" -subj "/CN=$3" | openssl x509 -req -sha256 -days $days \
    -CA "$2.pem" -CAkey "$2.key" -set_serial "$5" -extfile /dev/fd/3 -out "$1.pem" 3<<END
subjectAltName=$4
basicConstraints=critical,CA:FALSE
extendedKeyUsage=serverAuth
END
}

authority ca "Pretend authority"
authority other-ca "Another authority"
server server ca "localhost" "DNS:localhost,DNS:db.example.com,IP:127.0.0.1" 11
server replica ca "replica.example.com" "DNS:replica.example.com" 12
server stranger other-ca "localhost" "DNS:localhost,IP:127.0.0.1" 13

# One that signed itself, as SQL Server makes when it has none.
ec > self.key
openssl req -x509 -new -key self.key -sha256 -days $days -subj "/CN=SSL_Self_Signed_Fallback" \
  -addext "subjectAltName=DNS:localhost,IP:127.0.0.1" -out self.pem
rm -f ca.key other-ca.key
