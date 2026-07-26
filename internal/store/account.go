package store

import (
	"context"
	"database/sql"
	"errors"

	"golang.org/x/crypto/bcrypt"

	"emis-unified-go/internal/model"
)

var (
	ErrCurrentPasswordIncorrect = errors.New("current password is incorrect")
	ErrPasswordUnchanged        = errors.New("new password matches current password")
)

// UpdateAccountProfile only changes fields owned by the signed-in user. Identity,
// organization, status, and authorization fields remain administrator-managed.
func (s *Store) UpdateAccountProfile(ctx context.Context, userID int64, realName, phone, email string) (model.User, error) {
	if _, err := s.db.ExecContext(ctx, `UPDATE users SET real_name=?, nick_name=?, phonenumber=?, email=? WHERE user_id=?`, realName, realName, phone, email, userID); err != nil {
		return model.User{}, err
	}
	user, err := s.UserByID(ctx, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return model.User{}, ErrNotFound
	}
	return user, err
}

// ChangeAccountPassword serializes changes for the user and keeps the current
// token valid while invalidating every other active session.
func (s *Store) ChangeAccountPassword(ctx context.Context, userID int64, currentPassword, newPassword, currentToken string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var passwordHash string
	if err := tx.QueryRowContext(ctx, `SELECT password_hash FROM users WHERE user_id=? FOR UPDATE`, userID).Scan(&passwordHash); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(currentPassword)) != nil {
		return ErrCurrentPasswordIncorrect
	}
	if bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(newPassword)) == nil {
		return ErrPasswordUnchanged
	}

	newHash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE users SET password_hash=? WHERE user_id=?`, string(newHash), userID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM auth_tokens WHERE user_id=? AND token<>?`, userID, currentToken); err != nil {
		return err
	}
	return tx.Commit()
}
