// Console stands in front of Zitadel, which serves nothing at "/", and sends
// visitors of the bare address to the console. Everything else passes through.
package main

import (
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"time"
)

func main() {
	zitadel, err := url.Parse(os.Getenv("ZITADEL_URL"))
	if err != nil || zitadel.Host == "" {
		log.Fatalf("bad ZITADEL_URL %q", os.Getenv("ZITADEL_URL"))
	}
	mux := http.NewServeMux()
	mux.Handle("GET /{$}", http.RedirectHandler("/ui/console/", http.StatusFound))
	mux.Handle("/", httputil.NewSingleHostReverseProxy(zitadel))
	server := &http.Server{Addr: ":8080", Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(server.ListenAndServe())
}
