package cmdb

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/cmzhublog/ai-devops/backend/internal/platform/access"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

var codePattern = regexp.MustCompile(`^[a-zA-Z0-9_.-]{3,64}$`)

func nameValid(name string) bool {
	return strings.TrimSpace(name) != "" && utf8.RuneCountInString(name) <= 80
}
func EnvironmentValid(value string) bool {
	return slices.Contains([]string{"development", "testing", "staging", "production"}, value)
}

type blockedLoader struct{}

func (blockedLoader) Load(string) (any, error) {
	return nil, access.Invalid("external schemas are disabled")
}

// Models use a bounded JSON Schema subset. References, executable extensions,
// unbounded arrays and arbitrary object properties are deliberately rejected.
func compileSchema(raw json.RawMessage) (*jsonschema.Schema, error) {
	if len(raw) > 12000 {
		return nil, access.Invalid("schema too large")
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, access.Invalid("invalid schema")
	}
	count := 0
	if err := checkSchema(doc, 0, &count); err != nil {
		return nil, err
	}
	if doc["type"] != "object" {
		return nil, access.Invalid("root must be object")
	}
	c := jsonschema.NewCompiler()
	c.DefaultDraft(jsonschema.Draft2020)
	c.AssertFormat()
	c.UseLoader(blockedLoader{})
	if err := c.AddResource("https://schemas.invalid/asset.json", doc); err != nil {
		return nil, access.Invalid("invalid schema resource")
	}
	schema, err := c.Compile("https://schemas.invalid/asset.json")
	if err != nil {
		return nil, access.Invalid("invalid schema definition")
	}
	return schema, nil
}
func checkSchema(doc map[string]any, depth int, count *int) error {
	*count++
	if depth > 6 || *count > 100 {
		return access.Invalid("schema complexity limit")
	}
	allowed := []string{"type", "title", "description", "properties", "required", "additionalProperties", "items", "enum", "minimum", "maximum", "minLength", "maxLength", "minItems", "maxItems", "format", "pattern", "x-unique"}
	for key := range doc {
		if !slices.Contains(allowed, key) {
			return access.Invalid("unsupported schema keyword")
		}
	}
	if unique, ok := doc["x-unique"]; ok {
		if unique != true && unique != false {
			return access.Invalid("invalid uniqueness flag")
		}
		if unique == true && !scalarType(doc["type"]) {
			return access.Invalid("unique fields must be scalar")
		}
		if depth != 1 {
			return access.Invalid("only top-level fields support unique keys")
		}
	}
	switch doc["type"] {
	case "object":
		if doc["additionalProperties"] != false {
			return access.Invalid("additional properties must be false")
		}
		properties, ok := doc["properties"].(map[string]any)
		if !ok {
			return access.Invalid("missing properties")
		}
		for key, value := range properties {
			if !regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`).MatchString(key) || slices.Contains([]string{"password", "secret", "access_key", "private_key", "token"}, key) {
				return access.Invalid("invalid or secret field")
			}
			field, ok := value.(map[string]any)
			if !ok {
				return access.Invalid("invalid field schema")
			}
			if err := checkSchema(field, depth+1, count); err != nil {
				return err
			}
		}
	case "array":
		maximum, ok := doc["maxItems"].(float64)
		if !ok || maximum < 1 || maximum > 100 {
			return access.Invalid("arrays require bounded maxItems")
		}
		items, ok := doc["items"].(map[string]any)
		if !ok {
			return access.Invalid("array items schema missing")
		}
		if err := checkSchema(items, depth+1, count); err != nil {
			return err
		}
	case "string":
		maximum, ok := doc["maxLength"].(float64)
		if !ok || maximum < 1 || maximum > 4096 {
			return access.Invalid("strings require bounded maxLength")
		}
	case "integer", "number", "boolean":
	default:
		return access.Invalid("unsupported field type")
	}
	return nil
}
func validateAttributes(schema json.RawMessage, attributes map[string]any) error {
	if attributes == nil {
		return access.Invalid("attributes must be an object")
	}
	compiled, err := compileSchema(schema)
	if err != nil {
		return err
	}
	if err := compiled.Validate(attributes); err != nil {
		return access.Invalid("asset attributes do not match model")
	}
	return nil
}

// Metadata holds common operations fields; secrets are references, never values.
func validateMetadata(input map[string]any) error {
	allowed := []string{"alias", "business_service", "business_owner", "operations_owner", "support_group", "criticality", "data_classification", "tags", "billing_mode", "currency", "cost_center", "contract_reference", "purchase_date", "expiry_date", "maintenance_window", "sla", "runbook_reference", "monitoring_reference", "backup_policy_reference", "secret_reference"}
	for key, value := range input {
		if !slices.Contains(allowed, key) {
			return access.Invalid("unsupported metadata field")
		}
		if key == "tags" {
			values, ok := value.([]any)
			if !ok || len(values) > 30 {
				return access.Invalid("invalid tags")
			}
			for _, item := range values {
				if text, ok := item.(string); !ok || len(text) > 80 {
					return access.Invalid("invalid tag")
				}
			}
			continue
		}
		text, ok := value.(string)
		if !ok || len(text) > 1000 {
			return access.Invalid("invalid metadata value")
		}
	}
	return nil
}

func uniqueFields(raw []byte) map[string]string {
	var schema struct {
		Properties map[string]struct {
			Unique bool   `json:"x-unique"`
			Type   string `json:"type"`
		}
	}
	_ = json.Unmarshal(raw, &schema)
	result := map[string]string{}
	for name, field := range schema.Properties {
		if field.Unique {
			result[name] = field.Type
		}
	}
	return result
}

func scalarType(value any) bool {
	name, ok := value.(string)
	return ok && slices.Contains([]string{"string", "integer", "number", "boolean"}, name)
}
