package testdata

import (
	"errors"
	"strings"
)

type RegistrationRequest struct {
	Email    string
	Password string
	Name     string
	Age      int
	Country  string
}

type RegistrationResult struct {
	UserID  string
	Status  string
	Message string
}

func emailExists(email string) (bool, error)                           { return false, nil }
func hashPassword(pwd string) (string, error)                          { return "", nil }
func createUser(email, hashedPwd, name, country string) (string, error) { return "", nil }
func sendWelcomeEmail(email, name string) error                        { return nil }

func RegisterUser(req RegistrationRequest) (*RegistrationResult, error) {
	if req.Email == "" {
		return nil, errors.New("email is required")
	}
	if !strings.Contains(req.Email, "@") {
		return nil, errors.New("invalid email format")
	}
	if len(req.Password) < 8 {
		return nil, errors.New("password must be at least 8 characters")
	}
	if req.Name == "" {
		return nil, errors.New("name is required")
	}
	if req.Age < 13 {
		return nil, errors.New("must be at least 13 years old")
	}
	if req.Age > 150 {
		return nil, errors.New("invalid age")
	}

	exists, err := emailExists(req.Email)
	if err != nil {
		return nil, errors.New("unable to verify email")
	}
	if exists {
		return nil, errors.New("email already registered")
	}

	hashedPwd, err := hashPassword(req.Password)
	if err != nil {
		return nil, errors.New("internal error")
	}

	userID, err := createUser(req.Email, hashedPwd, req.Name, req.Country)
	if err != nil {
		return nil, errors.New("unable to create account")
	}

	err = sendWelcomeEmail(req.Email, req.Name)
	if err != nil {
		return &RegistrationResult{
			UserID:  userID,
			Status:  "created_no_email",
			Message: "account created but welcome email failed",
		}, nil
	}

	return &RegistrationResult{
		UserID:  userID,
		Status:  "created",
		Message: "registration successful",
	}, nil
}
