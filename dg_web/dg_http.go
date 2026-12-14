package dg_web

import (
	"net/http"
	"net/url"
	"time"

	"github.com/0xdevelop/dsh_go/dg_api/dg_api_common"
	"github.com/0xdevelop/dsh_go/dg_api/dg_api_jsonRPC/dg_api_jsonRPC_handler"
)

func handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /{$}", browserRPC)
	mux.HandleFunc("GET /robots.txt", dg_api_common.RobotsHandler)
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			dg_api_common.HomeHandler(w, r)
			return
		}
		for _, name := range []string{"dg_access_token", "dg_runtime_id"} {
			if _, err := r.Cookie(name); err == nil {
				http.SetCookie(w, &http.Cookie{Name: name, Path: "/", MaxAge: -1, Expires: time.Unix(1, 0), HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode})
			}
		}
		dgWebHandler().ServeHTTP(w, r)
	}))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Frame-Options", "DENY")
		mux.ServeHTTP(w, r)
	})
}

func browserRPC(w http.ResponseWriter, r *http.Request) {
	if origin := r.Header.Get("Origin"); origin != "" {
		u, err := url.Parse(origin)
		if err != nil || u.Host != r.Host {
			dg_api_common.HomeHandler(w, r)
			return
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	dg_api_jsonRPC_handler.APIJsonRPCHandler(w, r)
}
