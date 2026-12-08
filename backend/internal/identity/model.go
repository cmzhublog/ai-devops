package identity

// User is the public identity; authentication material never enters this type.
type User struct {
	ID           string `json:"id"`
	Username     string `json:"username"`
	DisplayName  string `json:"display_name"`
	DepartmentID string `json:"department_id"`
}

type Session struct {
	User      User
	CSRFToken string
}

type LoginInput struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type CreateUserInput struct {
	Username     string `json:"username"`
	DisplayName  string `json:"display_name"`
	DepartmentID string `json:"department_id"`
	Password     string `json:"password"`
}

type CreateDepartmentInput struct {
	Name     string `json:"name"`
	ParentID string `json:"parent_id"`
}
