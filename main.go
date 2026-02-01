package main

import (
	"log"
	"net/http"
	"os"

	"github.com/gorilla/sessions"
	"github.com/joho/godotenv"
)

var store *sessions.CookieStore

func init() {
	godotenv.Load()
	key := os.Getenv("SESSION_KEY")
	if key == "" {
		key = "super-secret-key"
	}
	store = sessions.NewCookieStore([]byte(key))
	store.Options = &sessions.Options{
		Path:     "/",
		MaxAge:   86400 * 30,
		HttpOnly: true,
		Secure:   os.Getenv("IS_PROD") == "true",
		SameSite: http.SameSiteLaxMode,
	}
	if err := initDB(); err != nil {
		log.Fatal(err)
	}

	os.MkdirAll("./uploads", os.ModePerm)
	registerRoutes()
}

func main() {
	if len(os.Args) > 2 && os.Args[1] == "set-admin" {
		email := os.Args[2]
		err := SetAdminByEmail(email)
		if err != nil {
			log.Fatalf("Erreur: %v", err)
		}
		log.Printf("L'utilisateur %s est maintenant administrateur.", email)
		return
	}

	log.Println("Serveur lancé sur http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8989", nil))
}
