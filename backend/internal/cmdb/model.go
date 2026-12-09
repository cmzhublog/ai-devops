package cmdb

import (
	"encoding/json"
	"time"
)

type AssetType struct {
	ID        string          `json:"id"`
	Code      string          `json:"code"`
	Name      string          `json:"name"`
	Active    bool            `json:"active"`
	VersionID string          `json:"version_id"`
	Version   int32           `json:"version"`
	Schema    json.RawMessage `json:"schema"`
}
type TypeInput struct {
	Code    string          `json:"code"`
	Name    string          `json:"name"`
	Schema  json.RawMessage `json:"schema"`
	Version int32           `json:"version"`
}
type AssetInput struct {
	Code          string         `json:"code"`
	Name          string         `json:"name"`
	TypeVersionID string         `json:"type_version_id"`
	DepartmentID  string         `json:"department_id"`
	ProjectID     string         `json:"project_id"`
	Environment   string         `json:"environment"`
	Status        string         `json:"status"`
	Description   string         `json:"description"`
	Metadata      map[string]any `json:"metadata"`
	Attributes    map[string]any `json:"attributes"`
	Version       int32          `json:"version"`
	Reason        string         `json:"reason"`
}
type Asset struct {
	OwnerID          string `json:"owner_id"`
	CloudAccountName string `json:"cloud_account_name"`
	CloudAccountCode string `json:"cloud_account_code"`
	ID               string `json:"id"`
	AssetInput
	TypeCode  string     `json:"type_code"`
	TypeName  string     `json:"type_name"`
	Source    string     `json:"source"`
	DeletedAt *time.Time `json:"deleted_at"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	UpdatedBy string     `json:"updated_by"`
}
type Filter struct {
	DepartmentID string
	ProjectID    string
	Environment  string
	Delivery     bool
	Page         int32
	PageSize     int32
	Search       string
	TypeID       string
	Deleted      bool
}
type AssetPage struct {
	Items    []Asset `json:"items"`
	Total    int64   `json:"total"`
	Page     int32   `json:"page"`
	PageSize int32   `json:"page_size"`
}
type Revision struct {
	Version   int32           `json:"version"`
	Snapshot  json.RawMessage `json:"snapshot"`
	Reason    string          `json:"reason"`
	ActorID   string          `json:"actor_id"`
	CreatedAt time.Time       `json:"created_at"`
}
type GroupInput struct {
	Code         string   `json:"code"`
	Name         string   `json:"name"`
	DepartmentID string   `json:"department_id"`
	MemberIDs    []string `json:"member_ids"`
	Version      int32    `json:"version"`
}
type Group struct {
	ID string `json:"id"`
	GroupInput
}
type RelationType struct {
	ID           string `json:"id"`
	Code         string `json:"code"`
	Name         string `json:"name"`
	SourceTypeID string `json:"source_type_id"`
	TargetTypeID string `json:"target_type_id"`
	Cardinality  string `json:"cardinality"`
}
type RelationInput struct {
	TypeID   string `json:"type_id"`
	SourceID string `json:"source_id"`
	TargetID string `json:"target_id"`
}
type Relation struct {
	ID string `json:"id"`
	RelationInput
	Name       string `json:"name"`
	SourceName string `json:"source_name"`
	TargetName string `json:"target_name"`
}
type IPInput struct {
	NetworkSpace string `json:"network_space"`
	Address      string `json:"address"`
	DepartmentID string `json:"department_id"`
	AssetID      string `json:"asset_id"`
	Purpose      string `json:"purpose"`
	Version      int32  `json:"version"`
}
type IPAddress struct {
	ID string `json:"id"`
	IPInput
}
