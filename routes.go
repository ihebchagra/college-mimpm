package main

import (
	"fmt"
	"html/template"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

type PageData struct {
	Title        string
	IsLoggedIn   bool
	UserFullName string
	IsAdmin      bool
	ErrorMsg     string
	SuccessMsg   string
	Token        string
	Questions    []Question
	Question     *Question
	Answers      []Answer
	Search       string
	Submissions  []Submission
}

func registerRoutes() {
	http.HandleFunc("/", homeRoute)
	http.HandleFunc("/login", loginRoute)
	http.HandleFunc("/signup", signupRoute)
	http.HandleFunc("/logout", handleLogout)
	http.HandleFunc("/verify", handleVerify)
	http.HandleFunc("/reset", handleRequestReset)
	http.HandleFunc("/reset-password", handlePasswordReset)

	// Forum
	http.HandleFunc("/questions-reponses", qrRoute)
	http.HandleFunc("/ask", requireAuth(handleAskQuestion))
	http.HandleFunc("/question/view", viewQuestionRoute)
	http.HandleFunc("/answer", requireAuth(handleAnswer))

	// Library & Submissions
	http.HandleFunc("/bibliotheque", biblioRoute)
	http.HandleFunc("/bibliotheque/bibliographie", biblioCategoryRoute)
	http.HandleFunc("/bibliotheque/veille-sanitaire", veilleCategoryRoute)
	http.HandleFunc("/bibliotheque/creq", creqRoute)
	http.HandleFunc("/submit", requireAuth(submitRoute))

	// Groups & Production
	http.HandleFunc("/groupes", groupsRoute)

	http.HandleFunc("/evenements", eventsRoute)

	// Admin
	http.HandleFunc("/admin/dashboard", requireAdmin(adminDashboardRoute))

	http.Handle("/uploads/", http.StripPrefix("/uploads/", http.FileServer(http.Dir("./uploads"))))
	http.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir("./static"))))
}

func requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		session, _ := store.Get(r, "session-name")
		if auth := session.Values["user_id"]; auth == nil {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		next(w, r)
	}
}

func requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		isLogged, _, isAdmin, _ := getSessionData(r)
		if !isLogged || !isAdmin {
			http.Error(w, "Accès refusé", http.StatusForbidden)
			return
		}
		next(w, r)
	}
}

func getSessionData(r *http.Request) (bool, string, bool, int) {
	session, _ := store.Get(r, "session-name")
	userID, ok := session.Values["user_id"].(int)
	fullName, _ := session.Values["full_name"].(string)
	isAdmin, _ := session.Values["is_admin"].(bool)
	return ok, fullName, isAdmin, userID
}

func render(w http.ResponseWriter, r *http.Request, filename string, data PageData) {
	isLoggedIn, fullName, isAdmin, _ := getSessionData(r)
	data.IsLoggedIn = isLoggedIn
	data.UserFullName = fullName
	data.IsAdmin = isAdmin

	tmpl := template.Must(template.ParseFiles("templates/base.html", "templates/header.html", "templates/footer.html", "templates/"+filename))
	tmpl.ExecuteTemplate(w, "base.html", data)
}

func homeRoute(w http.ResponseWriter, r *http.Request) {
	render(w, r, "home.html", PageData{Title: "Accueil"})
}

func groupsRoute(w http.ResponseWriter, r *http.Request) {
	render(w, r, "groups.html", PageData{Title: "Groupes"})
}

func biblioRoute(w http.ResponseWriter, r *http.Request) {
	render(w, r, "biblio.html", PageData{Title: "Bibliothèque"})
}

func eventsRoute(w http.ResponseWriter, r *http.Request) {
	render(w, r, "events.html", PageData{Title: "Évènements"})
}

func loginRoute(w http.ResponseWriter, r *http.Request) {
	if logged, _, _, _ := getSessionData(r); logged {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	if r.Method == http.MethodPost {
		handleLogin(w, r)
		return
	}
	render(w, r, "login.html", PageData{Title: "Connexion"})
}

func signupRoute(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		handleSignup(w, r)
		return
	}
	render(w, r, "signup.html", PageData{Title: "Inscription"})
}

func qrRoute(w http.ResponseWriter, r *http.Request) {
	search := r.URL.Query().Get("search")
	questions, _ := GetQuestions(search)
	render(w, r, "qr.html", PageData{Title: "Q&R", Questions: questions, Search: search})
}

func handleAskQuestion(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		_, _, _, userID := getSessionData(r)
		isAnon := r.FormValue("anonymous") == "on"
		q := Question{
			Title:       r.FormValue("title"),
			Content:     r.FormValue("content"),
			UserID:      userID,
			IsAnonymous: isAnon,
		}
		CreateQuestion(q)
	}
	http.Redirect(w, r, "/questions-reponses", http.StatusSeeOther)
}

func handleAnswer(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		_, _, _, userID := getSessionData(r)
		qID, _ := strconv.Atoi(r.FormValue("question_id"))
		a := Answer{
			QuestionID: qID,
			UserID:     userID,
			Content:    r.FormValue("content"),
		}
		CreateAnswer(a)
		http.Redirect(w, r, "/question/view?id="+r.FormValue("question_id"), http.StatusSeeOther)
	}
}

func viewQuestionRoute(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	q, answers, err := GetQuestionByID(id)
	if err != nil {
		http.Redirect(w, r, "/questions-reponses", http.StatusSeeOther)
		return
	}
	render(w, r, "qr_detail.html", PageData{Title: q.Title, Question: q, Answers: answers})
}

func submitRoute(w http.ResponseWriter, r *http.Request) {
	_, _, _, userID := getSessionData(r)

	if r.Method == http.MethodPost {
		// Limit to 20MB
		r.ParseMultipartForm(20 << 20)

		title := r.FormValue("title")
		desc := r.FormValue("description")
		links := r.Form["links"]

		var filePaths []string
		var fileNames []string

		files := r.MultipartForm.File["files"]
		for _, fileHeader := range files {
			file, _ := fileHeader.Open()
			defer file.Close()

			// Create unique name
			newFileName := fmt.Sprintf("%d-%s", time.Now().UnixNano(), fileHeader.Filename)
			dstPath := filepath.Join("uploads", newFileName)
			dst, _ := os.Create(dstPath)
			defer dst.Close()

			io.Copy(dst, file)
			filePaths = append(filePaths, "/uploads/"+newFileName)
			fileNames = append(fileNames, fileHeader.Filename)
		}

		sub := Submission{Title: title, Description: desc, UserID: userID}
		CreateSubmission(sub, filePaths, fileNames, links)

		http.Redirect(w, r, "/bibliotheque", http.StatusSeeOther)
		return
	}

	render(w, r, "submit.html", PageData{Title: "Déposer une présentation"})
}

func adminDashboardRoute(w http.ResponseWriter, r *http.Request) {
	subs, _ := GetAllSubmissions()
	render(w, r, "admin.html", PageData{Title: "Administration", Submissions: subs})
}

func biblioCategoryRoute(w http.ResponseWriter, r *http.Request) {
	render(w, r, "category_list.html", PageData{Title: "Séances Bibliographie"})
}

func veilleCategoryRoute(w http.ResponseWriter, r *http.Request) {
	render(w, r, "category_list.html", PageData{Title: "Veille Sanitaire"})
}

func creqRoute(w http.ResponseWriter, r *http.Request) {
	render(w, r, "category_list.html", PageData{Title: "Production CReQ"})
}
