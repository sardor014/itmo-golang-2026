package domain

import (
	"errors"
	"strings"
)

var ErrUserNotFound = errors.New("user not found")

type User struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Age  int    `json:"age"`
}

type CreateUser struct {
	Name string
	Age  int
}

type UserInput struct {
	Name *string `json:"name"`
	Age  *int    `json:"age"`
}

func (in UserInput) Validate() (CreateUser, error) {
	var problems []string

	if in.Name == nil || strings.TrimSpace(*in.Name) == "" {
		problems = append(problems, "name is required")
	}
	if in.Age == nil {
		problems = append(problems, "age is required")
	}

	if len(problems) > 0 {
		return CreateUser{}, errors.New(strings.Join(problems, "; "))
	}

	return CreateUser{Name: strings.TrimSpace(*in.Name), Age: *in.Age}, nil
}
