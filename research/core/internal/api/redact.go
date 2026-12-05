package api

import "github.com/mide-clp/mandate/research/platform/go/clients"

// redactURL replaces any credential value carried in a URL query string
// (api-key, apikey, api_key, key, token, secret, access_token,
// client_secret and a few more; see clients.RedactText) with REDACTED.
// Research stores the exact URL it fetched, and some providers (Helius,
// for one) take the key in the query.
func redactURL(u string) string { return clients.RedactText(u) }

// redactRow scrubs every column of one database row, nested JSON
// included, before it is written to a response. many and one call it, so
// no handler can serve a stored credential by forgetting to.
func redactRow(row map[string]any) { clients.RedactValue(row) }

// redactJSON is the last net under every JSON response body.
func redactJSON(b []byte) []byte { return []byte(clients.RedactText(string(b))) }
