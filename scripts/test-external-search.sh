#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
db=$(docker run -d --rm -p 127.0.0.1::3306 -e MYSQL_RANDOM_ROOT_PASSWORD=yes -e MYSQL_DATABASE=qa -e MYSQL_USER=qa -e MYSQL_PASSWORD=fixture mysql:8.4)
trap 'docker stop "$db" >/dev/null' EXIT
for ((i=0;i<90;i++)); do
  if docker exec "$db" mysql -h127.0.0.1 -uqa -pfixture qa -e 'SELECT 1' >/dev/null 2>&1; then break; fi
  sleep 1
done
address=$(docker port "$db" 3306/tcp)
export EXTERNAL_SEARCH_TEST_MYSQL_DSN="qa:fixture@tcp($address)/qa?parseTime=true"
go test -tags dev -count=1 ./internal/pkg/externalsearch
go test -tags dev -count=1 -run '^TestExternalSearch(HTTPAnswer|AdminHTTPPostGetIsolation)$' ./internal/bootstrap
go test -tags dev -count=1 -run '^TestExternalSearchMySQLConcurrentAnswers$' ./internal/services
