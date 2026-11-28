package app

import (
	"fmt"
	"net/http"
	"strings"
)

type Account struct {
	UserID   string `json:"userId"`
	Username string `json:"username"`
	Theme    string `json:"theme"`
}

func (s *Server) account(w http.ResponseWriter, r *http.Request) {
	uid := s.userID(r)
	account := Account{UserID: uid}
	var stored string
	if r.Method == "GET" {
		if err := s.db.QueryRowContext(r.Context(), `SELECT username,theme FROM users WHERE id=?`, uid).Scan(&account.Username, &account.Theme); err != nil {
			fail(w, 500, "account unavailable")
			return
		}
		jsonOut(w, 200, account)
		return
	}
	var input struct {
		Username        *string `json:"username"`
		Theme           *string `json:"theme"`
		CurrentPassword string  `json:"currentPassword"`
		NewPassword     string  `json:"newPassword"`
	}
	if !decode(w, r, &input) {
		return
	}
	if input.Username == nil && input.Theme == nil && input.NewPassword == "" {
		fail(w, 400, "no account changes supplied")
		return
	}
	if len(input.CurrentPassword) > passwordMax {
		fail(w, 400, "current password must be 256 characters or fewer")
		return
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 500, "database error")
		return
	}
	defer tx.Rollback()
	if err = tx.QueryRowContext(r.Context(), `SELECT username,theme,password_hash FROM users WHERE id=?`, uid).Scan(&account.Username, &account.Theme, &stored); err != nil {
		fail(w, 500, "account unavailable")
		return
	}
	if input.Username != nil {
		name := strings.TrimSpace(*input.Username)
		if len(name) < 3 || len(name) > 40 || strings.ContainsAny(name, "\r\n\t") {
			fail(w, 400, "username must be 3–40 characters")
			return
		}
		account.Username = name
	}
	if input.Theme != nil {
		switch *input.Theme {
		case "auto", "light", "dark":
			account.Theme = *input.Theme
		default:
			fail(w, 400, "theme must be auto, light, or dark")
			return
		}
	}
	changePassword := input.NewPassword != ""
	if changePassword && (len(input.NewPassword) < s.passwordMin() || len(input.NewPassword) > passwordMax) {
		fail(w, 400, fmt.Sprintf("new password must be %d–%d characters", s.passwordMin(), passwordMax))
		return
	}
	if input.Username != nil || changePassword {
		key := "account:" + uid
		if !s.authAllowed(key) {
			fail(w, 429, "too many attempts; try again later")
			return
		}
		if !s.beginPasswordWork() {
			fail(w, 429, "authentication is busy; try again shortly")
			return
		}
		defer s.endPasswordWork()
		if !verifyPassword(stored, input.CurrentPassword) {
			s.authFailed(key)
			fail(w, 403, "current password is incorrect")
			return
		}
		s.authClear(key)
	}
	if changePassword {
		stored = passwordHash(input.NewPassword)
	}
	if _, err = tx.ExecContext(r.Context(), `UPDATE users SET username=?,theme=?,password_hash=? WHERE id=?`, account.Username, account.Theme, stored, uid); err == nil && changePassword {
		cookie, cookieErr := r.Cookie("shoal_session")
		if cookieErr == nil {
			_, err = tx.ExecContext(r.Context(), `DELETE FROM sessions WHERE user_id=? AND token_hash<>?`, uid, hash(cookie.Value))
		} else {
			_, err = tx.ExecContext(r.Context(), `DELETE FROM sessions WHERE user_id=?`, uid)
		}
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		fail(w, 500, "could not update account")
		return
	}
	jsonOut(w, 200, account)
}
