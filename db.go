package main

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/smtp"
	"os"

	_ "github.com/mattn/go-sqlite3"
	"golang.org/x/crypto/bcrypt"
)

var db *sql.DB

type User struct {
	ID         int
	Email      string
	Password   string
	FirstName  string
	LastName   string
	IsAdmin    bool
	Verified   bool
	Specialite string
	StartYear  int
	UserType   string
}

type Question struct {
	ID           int
	Title        string
	Content      string
	UserID       int
	UserFullName string
	IsAnonymous  bool
	CreatedAt    string
	AnswerCount  int
}

type Answer struct {
	ID           int
	QuestionID   int
	UserID       int
	UserFullName string
	Content      string
	CreatedAt    string
}

type Submission struct {
	ID           int
	Title        string
	Description  string
	UserID       int
	UserFullName string
	CreatedAt    string
	Files        []SubmissionFile
	Links        []SubmissionLink
}

type SubmissionFile struct {
	ID           int
	SubmissionID int
	FilePath     string
	FileName     string
}

type SubmissionLink struct {
	ID           int
	SubmissionID int
	URL          string
}

func initDB() error {
	var err error
	db, err = sql.Open("sqlite3", "./college.db")
	if err != nil {
		return err
	}

	schema := `
	CREATE TABLE IF NOT EXISTS users (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		first_name TEXT NOT NULL,
		last_name TEXT NOT NULL,
		email TEXT UNIQUE NOT NULL,
		start_year INTEGER NOT NULL,
		password_hash TEXT NOT NULL,
		user_type TEXT NOT NULL,
		specialite TEXT NOT NULL,
		is_admin BOOLEAN DEFAULT 0,
		verified BOOLEAN DEFAULT 0,
		verification_token TEXT,
		password_reset_token TEXT
	);
	CREATE TABLE IF NOT EXISTS questions (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		title TEXT NOT NULL,
		content TEXT NOT NULL,
		user_id INTEGER,
		is_anonymous BOOLEAN DEFAULT 0,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY(user_id) REFERENCES users(id)
	);
	CREATE TABLE IF NOT EXISTS answers (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		question_id INTEGER,
		user_id INTEGER,
		content TEXT NOT NULL,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY(question_id) REFERENCES questions(id),
		FOREIGN KEY(user_id) REFERENCES users(id)
	);
	CREATE TABLE IF NOT EXISTS submissions (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		title TEXT NOT NULL,
		description TEXT,
		user_id INTEGER,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY(user_id) REFERENCES users(id)
	);
	CREATE TABLE IF NOT EXISTS submission_files (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		submission_id INTEGER,
		file_path TEXT NOT NULL,
		file_name TEXT NOT NULL,
		FOREIGN KEY(submission_id) REFERENCES submissions(id)
	);
	CREATE TABLE IF NOT EXISTS submission_links (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		submission_id INTEGER,
		url TEXT NOT NULL,
		FOREIGN KEY(submission_id) REFERENCES submissions(id)
	);`
	_, err = db.Exec(schema)
	return err
}

func CreateUser(u User) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(u.Password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	token, _ := GenerateToken()
	stmt := `INSERT INTO users(email, password_hash, start_year, specialite, first_name, last_name, user_type, verification_token, verified)
             VALUES(?, ?, ?, ?, ?, ?, ?, ?, 0)`
	_, err = db.Exec(stmt, u.Email, string(hash), u.StartYear, u.Specialite, u.FirstName, u.LastName, u.UserType, token)
	return token, err
}

func GetUserByEmail(email string) (*User, error) {
	u := &User{}
	err := db.QueryRow("SELECT id, first_name, last_name, email, password_hash, is_admin, verified FROM users WHERE email = ?", email).
		Scan(&u.ID, &u.FirstName, &u.LastName, &u.Email, &u.Password, &u.IsAdmin, &u.Verified)
	return u, err
}

func VerifyUserToken(token string) error {
	res, err := db.Exec("UPDATE users SET verified = 1, verification_token = NULL WHERE verification_token = ?", token)
	if err != nil {
		return err
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return errors.New("token invalide")
	}
	return nil
}

func SetResetToken(email string) (string, error) {
	token, _ := GenerateToken()
	res, err := db.Exec("UPDATE users SET password_reset_token = ? WHERE email = ?", token, email)
	if err != nil {
		return "", err
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return "", errors.New("email non trouvé")
	}
	return token, nil
}

func ResetPasswordByToken(token, newPassword string) error {
	hash, _ := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	res, err := db.Exec("UPDATE users SET password_hash = ?, password_reset_token = NULL WHERE password_reset_token = ?", string(hash), token)
	if err != nil {
		return err
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return errors.New("token expiré")
	}
	return nil
}

func GenerateToken() (string, error) {
	bytes := make([]byte, 16)
	rand.Read(bytes)
	return hex.EncodeToString(bytes), nil
}

func CreateQuestion(q Question) error {
	_, err := db.Exec("INSERT INTO questions (title, content, user_id, is_anonymous) VALUES (?, ?, ?, ?)",
		q.Title, q.Content, q.UserID, q.IsAnonymous)
	return err
}

func GetQuestions(search string) ([]Question, error) {
	query := `
		SELECT q.id, q.title, q.content, q.is_anonymous, q.created_at,
               (u.first_name || ' ' || u.last_name) as full_name,
		       (SELECT COUNT(*) FROM answers WHERE question_id = q.id) as answer_count
		FROM questions q
		LEFT JOIN users u ON q.user_id = u.id
		WHERE q.title LIKE ? OR q.content LIKE ?
		ORDER BY q.created_at DESC`

	rows, err := db.Query(query, "%"+search+"%", "%"+search+"%")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var questions []Question
	for rows.Next() {
		var q Question
		var fullName sql.NullString
		rows.Scan(&q.ID, &q.Title, &q.Content, &q.IsAnonymous, &q.CreatedAt, &fullName, &q.AnswerCount)
		if q.IsAnonymous {
			q.UserFullName = "Anonyme"
		} else {
			q.UserFullName = fullName.String
		}
		questions = append(questions, q)
	}
	return questions, nil
}

func GetQuestionByID(id string) (*Question, []Answer, error) {
	q := &Question{}
	err := db.QueryRow(`
		SELECT q.id, q.title, q.content, q.is_anonymous, q.created_at,
               (u.first_name || ' ' || u.last_name)
		FROM questions q
		LEFT JOIN users u ON q.user_id = u.id
		WHERE q.id = ?`, id).Scan(&q.ID, &q.Title, &q.Content, &q.IsAnonymous, &q.CreatedAt, &q.UserFullName)
	if err != nil {
		return nil, nil, err
	}
	if q.IsAnonymous {
		q.UserFullName = "Anonyme"
	}

	rows, err := db.Query(`
		SELECT a.id, a.content, a.created_at, (u.first_name || ' ' || u.last_name)
		FROM answers a
		JOIN users u ON a.user_id = u.id
		WHERE a.question_id = ? ORDER BY a.created_at ASC`, id)

	var answers []Answer
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var a Answer
			rows.Scan(&a.ID, &a.Content, &a.CreatedAt, &a.UserFullName)
			answers = append(answers, a)
		}
	}
	return q, answers, nil
}

func CreateAnswer(a Answer) error {
	_, err := db.Exec("INSERT INTO answers (question_id, user_id, content) VALUES (?, ?, ?)",
		a.QuestionID, a.UserID, a.Content)
	return err
}

func SendEmail(to, subject, body string) error {
	from := os.Getenv("username")
	password := os.Getenv("password")
	host := os.Getenv("host")
	port := os.Getenv("port")
	if from == "" || password == "" {
		return nil
	}
	msg := []byte("Subject: " + subject + "\r\n\r\n" + body)
	auth := smtp.PlainAuth("", from, password, host)
	return smtp.SendMail(host+":"+port, auth, from, []string{to}, msg)
}

func CreateSubmission(s Submission, filePaths []string, fileNames []string, links []string) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}

	res, err := tx.Exec("INSERT INTO submissions (title, description, user_id) VALUES (?, ?, ?)", s.Title, s.Description, s.UserID)
	if err != nil {
		tx.Rollback()
		return err
	}
	subID, _ := res.LastInsertId()

	for i, path := range filePaths {
		_, err = tx.Exec("INSERT INTO submission_files (submission_id, file_path, file_name) VALUES (?, ?, ?)", subID, path, fileNames[i])
		if err != nil {
			tx.Rollback()
			return err
		}
	}

	for _, link := range links {
		if link == "" {
			continue
		}
		_, err = tx.Exec("INSERT INTO submission_links (submission_id, url) VALUES (?, ?)", subID, link)
		if err != nil {
			tx.Rollback()
			return err
		}
	}

	return tx.Commit()
}

func GetAllSubmissions() ([]Submission, error) {
	query := `
		SELECT s.id, s.title, s.description, s.created_at, (u.first_name || ' ' || u.last_name)
		FROM submissions s
		JOIN users u ON s.user_id = u.id
		ORDER BY s.created_at DESC`

	rows, err := db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var subs []Submission
	for rows.Next() {
		var s Submission
		rows.Scan(&s.ID, &s.Title, &s.Description, &s.CreatedAt, &s.UserFullName)

		// Fetch files
		fRows, _ := db.Query("SELECT file_path, file_name FROM submission_files WHERE submission_id = ?", s.ID)
		for fRows.Next() {
			var f SubmissionFile
			fRows.Scan(&f.FilePath, &f.FileName)
			s.Files = append(s.Files, f)
		}
		fRows.Close()

		// Fetch links
		lRows, _ := db.Query("SELECT url FROM submission_links WHERE submission_id = ?", s.ID)
		for lRows.Next() {
			var l SubmissionLink
			lRows.Scan(&l.URL)
			s.Links = append(s.Links, l)
		}
		lRows.Close()

		subs = append(subs, s)
	}
	return subs, nil
}

func SetAdminByEmail(email string) error {
	res, err := db.Exec("UPDATE users SET is_admin = 1 WHERE email = ?", email)
	if err != nil {
		return err
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return errors.New("utilisateur non trouvé")
	}
	return nil
}
