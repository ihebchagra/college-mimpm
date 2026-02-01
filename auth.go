package main

import (
	"net/http"
	"strconv"

	"golang.org/x/crypto/bcrypt"
)

func handleSignup(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		render(w, r, "signup.html", PageData{Title: "S'inscrire"})
		return
	}

	pwd := r.FormValue("password")
	if pwd != r.FormValue("confirm_password") {
		render(w, r, "signup.html", PageData{Title: "S'inscrire", ErrorMsg: "Mots de passe différents."})
		return
	}

	startYear, _ := strconv.Atoi(r.FormValue("start_year"))
	user := User{
		FirstName:  r.FormValue("firstname"),
		LastName:   r.FormValue("lastname"),
		Email:      r.FormValue("email"),
		Specialite: r.FormValue("specialite"),
		UserType:   r.FormValue("user_type"),
		StartYear:  startYear,
		Password:   pwd,
	}

	token, err := CreateUser(user)
	if err != nil {
		render(w, r, "signup.html", PageData{Title: "S'inscrire", ErrorMsg: "Email déjà utilisé."})
		return
	}

	link := "http://" + r.Host + "/verify?token=" + token
	go SendEmail(user.Email, "Vérification", "Lien : "+link)

	render(w, r, "login.html", PageData{Title: "Connexion", SuccessMsg: "Compte créé ! Vérifiez vos emails."})
}

func handleLogin(w http.ResponseWriter, r *http.Request) {
	email := r.FormValue("email")
	password := r.FormValue("password")

	user, err := GetUserByEmail(email)
	if err != nil || !user.Verified {
		render(w, r, "login.html", PageData{Title: "Se Connecter", ErrorMsg: "Identifiants incorrects ou compte non vérifié."})
		return
	}

	err = bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password))
	if err != nil {
		render(w, r, "login.html", PageData{Title: "Se Connecter", ErrorMsg: "Mot de passe incorrect."})
		return
	}

	session, _ := store.Get(r, "session-name")
	session.Values["user_id"] = user.ID
	session.Values["full_name"] = user.FirstName + " " + user.LastName
	session.Values["is_admin"] = user.IsAdmin
	session.Save(r, w)

	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func handleLogout(w http.ResponseWriter, r *http.Request) {
	session, _ := store.Get(r, "session-name")
	session.Options.MaxAge = -1
	session.Save(r, w)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func handleVerify(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	if VerifyUserToken(token) != nil {
		render(w, r, "login.html", PageData{ErrorMsg: "Lien invalide."})
		return
	}
	render(w, r, "login.html", PageData{SuccessMsg: "Compte vérifié."})
}

func handleRequestReset(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		email := r.FormValue("email")
		token, err := SetResetToken(email)
		if err == nil {
			link := "http://" + r.Host + "/reset-password?token=" + token
			go SendEmail(email, "Reset", "Lien : "+link)
		}
		render(w, r, "login.html", PageData{SuccessMsg: "Si le compte existe, un mail a été envoyé."})
		return
	}
	render(w, r, "request-reset.html", PageData{Title: "Reset"})
}

func handlePasswordReset(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		token := r.FormValue("token")
		pwd := r.FormValue("password")
		if ResetPasswordByToken(token, pwd) != nil {
			render(w, r, "login.html", PageData{ErrorMsg: "Lien expiré."})
			return
		}
		render(w, r, "login.html", PageData{SuccessMsg: "Mot de passe changé."})
		return
	}
	token := r.URL.Query().Get("token")
	render(w, r, "reset-password.html", PageData{Token: token})
}
