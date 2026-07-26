package httpapi

import (
	"errors"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"emis-unified-go/internal/model"
	"emis-unified-go/internal/store"
)

const (
	accountNameMaxRunes  = 100
	accountPhoneMaxRunes = 32
	accountEmailMaxRunes = 128
	accountPasswordMax   = 72
)

type accountProfileInput struct {
	RealName string
	Phone    string
	Email    string
}

type accountPasswordInput struct {
	CurrentPassword string
	NewPassword     string
}

func (s *Server) apiAccountProfile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodPut {
		s.writeMessage(w, http.StatusMethodNotAllowed, "请求方法不允许")
		return
	}
	user, ok := s.currentUser(r)
	if !ok {
		s.writeMessage(w, http.StatusUnauthorized, "登录已失效")
		return
	}
	payload, err := parsePayload(r)
	if err != nil {
		s.writeMessage(w, http.StatusBadRequest, "请求参数格式错误")
		return
	}
	input, err := validateAccountProfile(payload)
	if err != nil {
		s.writeMessage(w, http.StatusBadRequest, err.Error())
		return
	}
	updated, err := s.store.UpdateAccountProfile(r.Context(), user.ID, input.RealName, input.Phone, input.Email)
	if err != nil {
		s.writeMessage(w, http.StatusInternalServerError, "个人信息保存失败，请稍后重试")
		return
	}
	s.audit(r, user, "account", "update_profile", "更新个人信息")
	s.writeJSON(w, http.StatusOK, map[string]any{
		"code": 200, "message": "个人信息已更新", "data": accountProfileResponse(updated),
	})
}

func (s *Server) apiAccountPassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodPut {
		s.writeMessage(w, http.StatusMethodNotAllowed, "请求方法不允许")
		return
	}
	user, ok := s.currentUser(r)
	if !ok {
		s.writeMessage(w, http.StatusUnauthorized, "登录已失效")
		return
	}
	payload, err := parsePayload(r)
	if err != nil {
		s.writeMessage(w, http.StatusBadRequest, "请求参数格式错误")
		return
	}
	input, err := validateAccountPassword(payload)
	if err != nil {
		s.writeMessage(w, http.StatusBadRequest, err.Error())
		return
	}
	err = s.store.ChangeAccountPassword(r.Context(), user.ID, input.CurrentPassword, input.NewPassword, bearerToken(r))
	switch {
	case errors.Is(err, store.ErrCurrentPasswordIncorrect):
		s.writeAPIError(w, http.StatusUnauthorized, "CURRENT_PASSWORD_INCORRECT", "原密码不正确")
		return
	case errors.Is(err, store.ErrPasswordUnchanged):
		s.writeAPIError(w, http.StatusConflict, "PASSWORD_UNCHANGED", "新密码不能与原密码相同")
		return
	case err != nil:
		s.writeMessage(w, http.StatusInternalServerError, "密码修改失败，请稍后重试")
		return
	}
	s.audit(r, user, "account", "change_password", "修改登录密码")
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "密码已修改，其他登录会话已退出"})
}

func validateAccountProfile(payload url.Values) (accountProfileInput, error) {
	input := accountProfileInput{
		RealName: strings.TrimSpace(payload.Get("realName")),
		Phone:    strings.TrimSpace(payload.Get("phonenumber")),
		Email:    strings.TrimSpace(payload.Get("email")),
	}
	if input.RealName == "" {
		return accountProfileInput{}, errors.New("姓名不能为空")
	}
	if utf8.RuneCountInString(input.RealName) > accountNameMaxRunes {
		return accountProfileInput{}, errors.New("姓名不能超过100个字符")
	}
	if utf8.RuneCountInString(input.Phone) > accountPhoneMaxRunes || !validAccountPhone(input.Phone) {
		return accountProfileInput{}, errors.New("手机号格式不正确")
	}
	if utf8.RuneCountInString(input.Email) > accountEmailMaxRunes || !validAccountEmail(input.Email) {
		return accountProfileInput{}, errors.New("邮箱格式不正确")
	}
	return input, nil
}

func validateAccountPassword(payload url.Values) (accountPasswordInput, error) {
	input := accountPasswordInput{
		CurrentPassword: payload.Get("currentPassword"),
		NewPassword:     payload.Get("newPassword"),
	}
	if input.CurrentPassword == "" {
		return accountPasswordInput{}, errors.New("请输入原密码")
	}
	if utf8.RuneCountInString(input.NewPassword) < 8 {
		return accountPasswordInput{}, errors.New("新密码至少需要8个字符")
	}
	if len([]byte(input.CurrentPassword)) > accountPasswordMax || len([]byte(input.NewPassword)) > accountPasswordMax {
		return accountPasswordInput{}, errors.New("密码不能超过72个字节")
	}
	if input.NewPassword != payload.Get("confirmPassword") {
		return accountPasswordInput{}, errors.New("两次输入的新密码不一致")
	}
	if input.NewPassword == input.CurrentPassword {
		return accountPasswordInput{}, errors.New("新密码不能与原密码相同")
	}
	return input, nil
}

func validAccountPhone(value string) bool {
	if value == "" {
		return true
	}
	digits := 0
	for _, char := range value {
		if unicode.IsDigit(char) {
			digits++
			continue
		}
		if strings.ContainsRune("+ -()", char) {
			continue
		}
		return false
	}
	return digits > 0
}

func validAccountEmail(value string) bool {
	if value == "" {
		return true
	}
	address, err := mail.ParseAddress(value)
	return err == nil && address.Address == value
}

func accountProfileResponse(user model.User) map[string]any {
	return map[string]any{
		"userId": user.ID, "employeeNo": user.EmployeeNo, "empName": user.RealName,
		"deptName": user.DeptName, "phonenumber": user.Phone, "email": user.Email,
		"initial": userInitial(user),
	}
}
