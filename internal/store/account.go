// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：account.go
// 功能说明：负责账户相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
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

// UpdateAccountProfile 更新账户个人资料，并保持调用方约定的输入、输出和错误边界。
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

// ChangeAccountPassword 执行变更账户密码，并保持调用方约定的输入、输出和错误边界。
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
