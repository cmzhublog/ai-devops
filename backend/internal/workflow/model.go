package workflow

import (
	"encoding/json"
	"time"
)

type Node struct {
	Name         string `json:"name"`
	Kind         string `json:"kind"`
	Mode         string `json:"mode"`
	GroupID      string `json:"group_id"`
	TimeoutHours int32  `json:"timeout_hours"`
}
type Definition struct {
	Nodes []Node `json:"nodes"`
}
type TemplateInput struct {
	ApplicationScope string     `json:"application_scope"`
	Code             string     `json:"code"`
	Name             string     `json:"name"`
	Kind             string     `json:"kind"`
	DepartmentID     string     `json:"department_id"`
	ProjectID        string     `json:"project_id"`
	Environment      string     `json:"environment"`
	Priority         int32      `json:"priority"`
	Definition       Definition `json:"definition"`
	Version          int32      `json:"version"`
}
type Template struct {
	ID        string `json:"id"`
	VersionID string `json:"version_id"`
	Enabled   bool   `json:"enabled"`
	TemplateInput
}
type Form struct {
	Background         string `json:"background"`
	AssetType          string `json:"asset_type"`
	Quantity           int32  `json:"quantity"`
	Specification      string `json:"specification"`
	Network            string `json:"network"`
	CostCenter         string `json:"cost_center"`
	ExpiresAt          string `json:"expires_at"`
	AcceptanceCriteria string `json:"acceptance_criteria"`
	RollbackPlan       string `json:"rollback_plan"`
}
type Draft struct {
	ApplicationScope  string `json:"application_scope"`
	TargetEnvironment string `json:"environment,omitempty"`
	Title             string `json:"title"`
	Kind              string `json:"kind"`
	ProjectID         string `json:"project_id"`
	Form              Form   `json:"form"`
	Version           int32  `json:"version"`
}
type Request struct {
	ID   string `json:"id"`
	Code string `json:"code"`
	Draft
	DepartmentID string    `json:"department_id"`
	ApplicantID  string    `json:"applicant_id"`
	Environment  string    `json:"environment"`
	Status       string    `json:"status"`
	Revision     int32     `json:"revision"`
	InstanceID   string    `json:"instance_id"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}
type Task struct {
	ID           string    `json:"id"`
	AssigneeID   string    `json:"assignee_id"`
	AssigneeName string    `json:"assignee_name"`
	State        string    `json:"state"`
	Decision     string    `json:"decision"`
	Comment      string    `json:"comment"`
	Version      int32     `json:"version"`
	Reassigned   bool      `json:"reassigned"`
	NodeID       string    `json:"node_id"`
	Name         string    `json:"name"`
	Kind         string    `json:"kind"`
	Mode         string    `json:"mode"`
	NodeState    string    `json:"node_state"`
	Activation   int32     `json:"activation"`
	NodeIndex    int32     `json:"node_index"`
	DueAt        time.Time `json:"due_at"`
	InstanceID   string    `json:"instance_id"`
	Revision     int32     `json:"revision"`
}
type BlockedNode struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	InstanceID string `json:"instance_id"`
	Revision   int32  `json:"revision"`
}
type Manifest struct {
	AssetIDs       []string `json:"asset_ids"`
	Summary        string   `json:"summary"`
	Runbook        string   `json:"runbook"`
	Monitoring     string   `json:"monitoring"`
	Backup         string   `json:"backup"`
	KnownIssues    string   `json:"known_issues"`
	Responsibility string   `json:"responsibility"`
}
type Delivery struct {
	ID         string    `json:"id"`
	ExecutorID string    `json:"executor_id"`
	Manifest   Manifest  `json:"manifest"`
	Version    int32     `json:"version"`
	CreatedAt  time.Time `json:"created_at"`
}
type Event struct {
	ID                 string    `json:"id"`
	ActorID            string    `json:"actor_id"`
	Operation          string    `json:"operation"`
	Comment            string    `json:"comment"`
	Decision           string    `json:"decision"`
	TaskID             string    `json:"task_id"`
	PreviousAssigneeID string    `json:"previous_assignee_id"`
	NewAssigneeID      string    `json:"new_assignee_id"`
	CreatedAt          time.Time `json:"created_at"`
}
type Detail struct {
	Events     []Event       `json:"events"`
	Request    Request       `json:"request"`
	Tasks      []Task        `json:"tasks"`
	Blocked    []BlockedNode `json:"blocked_nodes"`
	Deliveries []Delivery    `json:"deliveries"`
}
type Command struct {
	Version     int32    `json:"version"`
	TaskID      string   `json:"task_id"`
	TaskVersion int32    `json:"task_version"`
	Decision    string   `json:"decision"`
	Comment     string   `json:"comment"`
	Manifest    Manifest `json:"manifest"`
	AssigneeID  string   `json:"assignee_id"`
	Key         string   `json:"idempotency_key"`
}
type CommandResult struct {
	Version  int32 `json:"version"`
	Replayed bool  `json:"replayed"`
}
type Page struct {
	Items    []Request `json:"items"`
	Total    int64     `json:"total"`
	Page     int32     `json:"page"`
	PageSize int32     `json:"page_size"`
}
type instanceSnapshot struct {
	ApplicationScope string     `json:"application_scope"`
	Definition       Definition `json:"definition"`
	Form             Form       `json:"form"`
	Title            string     `json:"title"`
	DepartmentID     string     `json:"department_id"`
	ProjectID        string     `json:"project_id"`
	Environment      string     `json:"environment"`
}
type Notification struct {
	ID        string     `json:"id"`
	ObjectID  string     `json:"object_id"`
	EventType string     `json:"event_type"`
	Message   string     `json:"message"`
	ReadAt    *time.Time `json:"read_at"`
	CreatedAt time.Time  `json:"created_at"`
}

// Keep JSON decoding at storage boundaries explicit.
func decode[T any](raw []byte) (T, error) {
	var result T
	err := json.Unmarshal(raw, &result)
	return result, err
}
