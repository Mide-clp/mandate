package main

import (
	"log"
	"net/http"
	"strconv"

	"github.com/mide-clp/longtail-platform/go/fairuse"

	"github.com/mide-clp/mandate/internal/app"
)

// publicHandler is the core's public handler. With MANDATE_TRUST_PROXY=true
// it is wrapped in fairuse.BehindProxy (audit D1): a request from a proxy on
// the same host (a loopback or private address) counts as the visitor its
// X-Forwarded-For names, so each visitor gets their own check-ups, resolves
// and sales a day, not one allowance shared through the proxy. Off by
// default: set it only when the core's port is reachable through that proxy
// alone (bound to 127.0.0.1), since anyone reaching the port directly could
// name any address.
func publicHandler(h http.Handler) http.Handler {
	if on, _ := strconv.ParseBool(env("TRUST_PROXY", "false")); on {
		log.Printf("%s: behind a proxy: each visitor is counted by the address it forwards (MANDATE_TRUST_PROXY)", app.Name)
		return fairuse.BehindProxy(h)
	}
	return h
}
