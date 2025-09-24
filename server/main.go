package main

import (
	"github.com/joho/godotenv"
	"log"
	"net/http"
	"os"
	"strings"
	"web-app-notifications/handler"
)

func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Adjust for your front-end origin in prod.
		w.Header().Set("Access-Control-Allow-Origin", r.Header.Get("Origin"))
		w.Header().Set("Vary", "Origin")
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		w.Header().Set("Access-Control-Allow-Methods", "GET,POST,OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func main() {
	_ = godotenv.Load()
	vapidPublic := os.Getenv("VAPID_PUBLIC_KEY")
	vapidPrivate := os.Getenv("VAPID_PRIVATE_KEY")
	vapidSubject := os.Getenv("VAPID_SUBJECT")
	if vapidPublic == "" || vapidPrivate == "" || vapidSubject == "" {
		log.Fatal("Missing VAPID envs. Check .env")
	}

	mux := http.NewServeMux()
	hdl := handler.NewHandler(handler.VapidOptions{
		PrivateKey: vapidPrivate,
		PublicKey:  vapidPublic,
		Subject:    vapidSubject,
		TTL:        30,
	})

	mux.HandleFunc("GET /api/public-key", hdl.HandlePublicKey)
	mux.HandleFunc("POST /api/subscribe", hdl.HandleSubscribe)
	mux.HandleFunc("POST /api/notify", hdl.HandleNotify)
	mux.HandleFunc("GET /api/subscriptions", hdl.HandleList)

	if _, err := os.Stat("../web/index.html"); err == nil {
		fs := http.FileServer(http.Dir("../web"))
		mux.Handle("/", fs) // http://localhost:8080/
	} else {
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("Web Push server running"))
		})
	}

	addr := ":" + firstNonEmpty(os.Getenv("PORT"), "8080")
	log.Printf("listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, cors(mux)))
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
