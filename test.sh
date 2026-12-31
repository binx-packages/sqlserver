#!/bin/sh
# Runs the package's tests, with coverage: ./test.sh [binx test arguments]
#
# They need no SQL Server: tests/pretend.bx is one that only pretends. To try a real one
# too, name it: SQLSERVER_TEST="Server=localhost,1433;User ID=sa;Password=...;Certificate=ca.pem" ./test.sh
set -eu
cd "$(dirname "$0")"

binx test tests --coverage --min 100 --timeout 60 "$@"
