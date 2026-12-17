#!/bin/sh
# Exercise every Go module, including the fork's database tests. Never
# implicitly use a host application's PB_DB_DSN for destructive tests.
set -eu
cd "$(dirname "$0")/.."
if [ -n "${PB_TEST_DB_DSN:-}" ]; then
    PB_DB_DSN=$PB_TEST_DB_DSN
else
    for tool in initdb pg_ctl; do
        command -v "$tool" >/dev/null || {
            echo 'Install PostgreSQL tools or set PB_TEST_DB_DSN to a disposable database.' >&2
            exit 1
        }
    done
    dir=$(mktemp -d /tmp/pbmcp-test.XXXXXXXX)
    cleanup() {
        if [ -f "$dir/data/postmaster.pid" ]; then
            pg_ctl -D "$dir/data" -m fast -w stop || return
        fi
        rm -rf "$dir"
    }
    trap cleanup EXIT
    trap 'exit 1' INT TERM
    initdb -D "$dir/data" -U postgres -A trust --locale=C -E UTF8 >/dev/null
    pg_ctl -D "$dir/data" -l "$dir/postgres.log" -o "-k $dir -h ''" -w start
    PB_DB_DSN="host=$dir user=postgres dbname=postgres sslmode=disable"
fi
export PB_DB_DSN
go test -count=1 "$@" ./... ./auth/stockoauth/... ./adapters/pocketbase/... ./adapters/pbpostgress/... ./examples/stock/... ./examples/fork/...
