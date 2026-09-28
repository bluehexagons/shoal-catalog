package app

import (
	"net/http"
	"strings"
)

type Account struct {
	Username string `json:"username"`
	Theme    string `json:"theme"`
}

func (s *Server) account(w http.ResponseWriter, r *http.Request) {
	uid := s.userID(r)
	var account Account
	var stored string
	if err := s.db.QueryRowContext(r.Context(), `SELECT username,theme,password_hash FROM users WHERE id=?`, uid).Scan(&account.Username, &account.Theme, &stored); err != nil {
		fail(w, 500, "account unavailable")
		return
	}
	if r.Method == "GET" {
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
	if changePassword && (len(input.NewPassword) < 12 || len(input.NewPassword) > 256) {
		fail(w, 400, "new password must be 12–256 characters")
		return
	}
	if input.Username != nil || changePassword {
		key := "account:" + uid
		if !s.authAllowed(key) {
			fail(w, 429, "too many attempts; try again later")
			return
		}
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
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 500, "database error")
		return
	}
	defer tx.Rollback()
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
