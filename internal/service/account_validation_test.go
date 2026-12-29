package service

import (
	"strings"
	"testing"
	"time"
)

func TestRegistrationValidatesEveryRequestedField(t *testing.T) {
	now := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
	good := RegistrationInput{Name: "  김스쿠  ", Email: " Test+SKU@Example.com ", Password: "Abcd1234", BirthDate: "2004-02-29", Code: "00123456"}
	if got := good.Validate(now); len(got) != 0 || good.Name != "김스쿠" || good.Email != "test+sku@example.com" {
		t.Fatalf("valid input rejected or not normalized: %+v", got)
	}
	for _, tc := range []struct {
		password string
		valid    bool
	}{
		{"Abcd123!", true}, {"Abcd1234", true}, {"abcdef1!", true}, {"ABCD1234", false}, {"abcdefg!", false}, {"Abc12!", false},
		{strings.Repeat("한", 24) + "A1!", false},
	} {
		input := good
		input.Password = tc.password
		fields := input.Validate(now)
		if (fields["password"] == "") != tc.valid {
			t.Errorf("password %q validity = %v", tc.password, fields)
		}
	}
	for _, name := range []string{"   ", strings.Repeat("한", 16)} {
		input := RegistrationInput{Name: name, Email: "a..b@example.com", Password: "Weak", BirthDate: "2026-02-29",
			Department: strings.Repeat("한", 81), StudentNumber: strings.Repeat("1", 31), Code: "ab"}
		fields := input.Validate(now)
		for _, field := range []string{"name", "email", "password", "birth_date", "department", "student_number", "code"} {
			if fields[field] == "" {
				t.Errorf("missing %s error", field)
			}
		}
	}
	future := good
	future.BirthDate = "2026-11-27"
	if future.Validate(now)["birth_date"] == "" {
		t.Fatal("future date accepted")
	}
}
