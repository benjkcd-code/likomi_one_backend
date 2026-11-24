package identite

import "fmt"

type Role string

const (
	RoleStudent Role = "student"
	RoleTeacher Role = "teacher"
	RoleParent  Role = "parent"
	RoleSolo    Role = "solo"
)

func ParseRole(value string) (Role, error) {
	role := Role(value)
	switch role {
	case RoleStudent, RoleTeacher, RoleParent, RoleSolo:
		return role, nil
	default:
		return "", fmt.Errorf("rôle inconnu %q", value)
	}
}

func (r Role) String() string {
	return string(r)
}
