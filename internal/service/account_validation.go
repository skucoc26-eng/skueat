package service

import (
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

var accountEmailPattern = regexp.MustCompile("^[a-z0-9!#$%&'*+/=?^_`{|}~-]+(?:\\.[a-z0-9!#$%&'*+/=?^_`{|}~-]+)*@(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\\.)+[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$")
var verificationCodePattern = regexp.MustCompile("^[0-9]{8}$")

func NormalizeAccountEmail(input string) (string, bool) {
	email := strings.ToLower(strings.TrimSpace(input))
	local, _, _ := strings.Cut(email, "@")
	return email, len(email) <= 254 && len(local) <= 64 && accountEmailPattern.MatchString(email)
}

type RegistrationInput struct {
	Name          string `json:"name"`
	Email         string `json:"email"`
	Password      string `json:"password"`
	BirthDate     string `json:"birth_date"`
	Department    string `json:"department"`
	StudentNumber string `json:"student_number"`
	Code          string `json:"code"`
}

func (input *RegistrationInput) Validate(now time.Time) map[string]string {
	fields := make(map[string]string)
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" || utf8.RuneCountInString(input.Name) > 15 || strings.ContainsFunc(input.Name, unicode.IsControl) {
		fields["name"] = "이름을 1~15자로 입력해 주세요."
	}
	email, validEmail := NormalizeAccountEmail(input.Email)
	input.Email = email
	if !validEmail {
		fields["email"] = "올바른 이메일 주소를 입력해 주세요."
	}
	conditions := 0
	if strings.ContainsAny(input.Password, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") && strings.ContainsAny(input.Password, "abcdefghijklmnopqrstuvwxyz") {
		conditions++
	}
	if strings.ContainsAny(input.Password, "0123456789") {
		conditions++
	}
	if strings.ContainsAny(input.Password, "!@#$%^&*") {
		conditions++
	}
	if utf8.RuneCountInString(input.Password) < 8 || len(input.Password) > 72 {
		fields["password"] = "비밀번호를 8자 이상, 72바이트 이하로 입력해 주세요."
	} else if conditions < 2 {
		fields["password"] = "영문 대소문자, 숫자, 지정 특수문자 중 2가지 이상을 충족해 주세요."
	}
	date, err := time.Parse(time.DateOnly, input.BirthDate)
	today := now.In(time.FixedZone("KST", 9*3600)).Format(time.DateOnly)
	if err != nil || date.Year() < 1 || input.BirthDate > today {
		fields["birth_date"] = "올바른 생년월일을 입력해 주세요. 미래 날짜는 사용할 수 없습니다."
	}
	input.Department = strings.TrimSpace(input.Department)
	input.StudentNumber = strings.TrimSpace(input.StudentNumber)
	if utf8.RuneCountInString(input.Department) > 80 || strings.ContainsFunc(input.Department, unicode.IsControl) {
		fields["department"] = "학과는 80자 이내로 입력해 주세요."
	}
	if utf8.RuneCountInString(input.StudentNumber) > 30 || strings.ContainsFunc(input.StudentNumber, unicode.IsControl) {
		fields["student_number"] = "학번은 30자 이내로 입력해 주세요."
	}
	if !verificationCodePattern.MatchString(input.Code) {
		fields["code"] = "이메일로 받은 8자리 인증 코드를 입력해 주세요."
	}
	return fields
}
