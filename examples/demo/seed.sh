#!/bin/sh
# Loads the demo data into Typesense: a books collection behind an alias, with synonyms.
# Runs once from compose.yaml; safe to run again (it skips what already exists).
set -eu
TS=${TYPESENSE_URL:-http://typesense:8108}
KEY=${TYPESENSE_API_KEY:?}

call() { # method path [body file]
	if [ $# -eq 3 ]; then
		curl -fsS -X "$1" "$TS$2" -H "X-TYPESENSE-API-KEY: $KEY" -H 'Content-Type: application/json' --data-binary "@$3"
	else
		curl -fsS -X "$1" "$TS$2" -H "X-TYPESENSE-API-KEY: $KEY"
	fi
}

until curl -fsS "$TS/health" >/dev/null 2>&1; do sleep 1; done

if call GET /collections/books_v1 >/dev/null 2>&1; then
	echo "demo data already loaded"
	exit 0
fi

call PUT /synonym_sets/books /seed/synonyms.json >/dev/null
call POST /collections /seed/schema.json >/dev/null
call POST '/collections/books_v1/documents/import?action=create' /seed/books.jsonl | grep -c '"success":true' | xargs printf 'imported %s books\n'
printf '{"collection_name":"books_v1"}' > /tmp/alias.json
call PUT /aliases/books /tmp/alias.json >/dev/null
echo "demo data loaded: collection books_v1, alias books"
