package cloudsync

import "time"

type AccountInput struct {
	Code                string `json:"code"`
	Name                string `json:"name"`
	CredentialReference string `json:"credential_reference,omitempty"`
	AccessKeyID         string `json:"access_key_id,omitempty"`
	AccessKeySecret     string `json:"access_key_secret,omitempty"`
	DepartmentID        string `json:"department_id"`
	ProjectID           string `json:"project_id"`
	Region              string `json:"region"`
	Environment         string `json:"environment"`
	Enabled             bool   `json:"enabled"`
	Version             int32  `json:"version"`
}

// Account deliberately excludes secret input fields from every public response and job snapshot.
type Account struct {
	ID                  string `json:"id"`
	HasAccessKey        bool   `json:"has_access_key"`
	Code                string `json:"code"`
	Name                string `json:"name"`
	CredentialReference string `json:"credential_reference,omitempty"`
	AccessKeyID         string `json:"access_key_id,omitempty"`
	DepartmentID        string `json:"department_id"`
	ProjectID           string `json:"project_id"`
	Region              string `json:"region"`
	Environment         string `json:"environment"`
	Enabled             bool   `json:"enabled"`
	Version             int32  `json:"version"`
}
type Job struct {
	ScheduleName string     `json:"schedule_name"`
	ID           string     `json:"id"`
	AccountID    string     `json:"account_id"`
	Name         string     `json:"name"`
	TypeCode     string     `json:"type_code"`
	Status       string     `json:"status"`
	Page         int32      `json:"page"`
	Attempts     int32      `json:"attempts"`
	ErrorCode    string     `json:"error_code"`
	Version      int32      `json:"version"`
	CreatedAt    time.Time  `json:"created_at"`
	FinishedAt   *time.Time `json:"finished_at"`
}
type Diff struct {
	ID              string         `json:"id"`
	ExternalID      string         `json:"external_id"`
	AssetID         string         `json:"asset_id"`
	ExpectedVersion int32          `json:"expected_version"`
	Name            string         `json:"name"`
	Attributes      map[string]any `json:"attributes"`
	Action          string         `json:"action"`
	State           string         `json:"state"`
}
type Missing struct {
	AssetID       string    `json:"asset_id"`
	Name          string    `json:"name"`
	ExternalID    string    `json:"external_id"`
	TypeCode      string    `json:"type_code"`
	MissingRounds int32     `json:"missing_rounds"`
	LastSeenAt    time.Time `json:"last_seen_at"`
}
type Preview struct {
	Items   []Diff    `json:"items"`
	Pending int64     `json:"pending"`
	Missing []Missing `json:"missing"`
}
