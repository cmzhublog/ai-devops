// Package aliyun uses the official signing SDK for bounded, read-only ECS/RDS discovery.
package aliyun

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/client"
	"github.com/alibabacloud-go/tea/dara"
	"github.com/cmzhublog/ai-devops/backend/internal/extension"
)

var ErrCredentials = extension.ErrCredentialsUnavailable

type credential struct {
	ID     string `json:"access_key_id"`
	Secret string `json:"access_key_secret"`
	Token  string `json:"security_token"`
}
type Connector struct {
	Resolve    extension.CredentialResolver
	Root       string
	service    string
	version    string
	action     string
	collection string
	item       string
	idField    string
	nameField  string
	fields     map[string]string
}

func Registry(root string) extension.CloudRegistry {
	return extension.CloudRegistry{
		"ecs": &Connector{Root: root, service: "ecs", version: "2014-05-26", action: "DescribeInstances", collection: "Instances", item: "Instance", idField: "InstanceId", nameField: "InstanceName", fields: map[string]string{"InstanceId": "instance_id", "RegionId": "region", "ZoneId": "zone", "InstanceType": "instance_type", "Cpu": "cpu", "Memory": "memory_mb", "GPUAmount": "gpu", "OSType": "os", "ImageId": "image_id", "HostName": "hostname", "Status": "runtime_status", "InternetMaxBandwidthOut": "bandwidth_mbps", "InstanceChargeType": "billing_mode", "CreationTime": "created_time", "ExpiredTime": "expiry_time"}},
		"rds": &Connector{Root: root, service: "rds", version: "2014-08-15", action: "DescribeDBInstances", collection: "Items", item: "DBInstance", idField: "DBInstanceId", nameField: "DBInstanceDescription", fields: map[string]string{"DBInstanceId": "instance_id", "RegionId": "region", "ZoneId": "zone", "Engine": "engine", "EngineVersion": "engine_version", "DBInstanceClass": "instance_class", "DBInstanceCPU": "cpu", "DBInstanceMemory": "memory_mb", "DBInstanceStorage": "storage_gb", "DBInstanceStorageType": "storage_type", "ConnectionString": "endpoint", "Port": "port", "VpcId": "vpc_id", "PayType": "billing_mode", "ExpireTime": "expiry_time"}},
	}
}
func RegistryWithCredentials(root string, resolve extension.CredentialResolver) extension.CloudRegistry {
	registry := Registry(root)
	for _, connector := range registry {
		connector.(*Connector).Resolve = resolve
	}
	return registry
}
func (c *Connector) credentials(reference string) (credential, error) {
	if c.Root == "" || !regexp.MustCompile(`^[a-zA-Z0-9_.-]{3,64}$`).MatchString(reference) || strings.Contains(reference, "..") {
		return credential{}, ErrCredentials
	}
	// Operator-controlled directory only. Browser inputs never become arbitrary paths.
	file, err := os.Open(filepath.Join(c.Root, reference+".json"))
	if err != nil {
		return credential{}, ErrCredentials
	}
	defer func() { _ = file.Close() }()
	var value credential
	decoder := json.NewDecoder(io.LimitReader(file, 16<<10))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&value) != nil || value.ID == "" || value.Secret == "" {
		return credential{}, ErrCredentials
	}
	return value, nil
}

type scopedHTTP struct {
	ctx      context.Context
	endpoint string
	client   *http.Client
}

func (c scopedHTTP) Call(req *http.Request, _ *http.Transport) (*http.Response, error) {
	if req.URL.Scheme != "https" || req.URL.Host != c.endpoint {
		return nil, errors.New("unexpected cloud endpoint")
	}
	response, err := c.client.Do(req.WithContext(c.ctx))
	if err != nil {
		return nil, err
	}
	response.Body = http.MaxBytesReader(nil, response.Body, 8<<20)
	return response, nil
}
func (c *Connector) Discover(ctx context.Context, scope extension.DiscoveryScope, page int32) (extension.DiscoveryPage, error) {
	if page < 1 || page > 50 || !regexp.MustCompile(`^[a-z][a-z0-9-]{2,40}$`).MatchString(scope.Region) {
		return extension.DiscoveryPage{}, errors.New("invalid cloud scope")
	}
	var keys credential
	var err error
	if c.Resolve != nil {
		var resolved extension.CloudCredentials
		resolved, err = c.Resolve(ctx, scope)
		keys = credential{ID: resolved.ID, Secret: resolved.Secret, Token: resolved.Token}
	}
	if err == nil && keys.ID == "" {
		keys, err = c.credentials(scope.CredentialReference)
	}
	if err != nil {
		return extension.DiscoveryPage{}, err
	}
	endpoint := c.service + "." + scope.Region + ".aliyuncs.com"
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	defer transport.CloseIdleConnections()
	httpClient := &http.Client{Transport: transport, Timeout: 25 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	sdk, err := openapi.NewClient(&openapi.Config{AccessKeyId: dara.String(keys.ID), AccessKeySecret: dara.String(keys.Secret), SecurityToken: dara.String(keys.Token), Endpoint: dara.String(endpoint), Protocol: dara.String("HTTPS"), RegionId: dara.String(scope.Region), HttpClient: scopedHTTP{ctx: ctx, endpoint: endpoint, client: httpClient}})
	if err != nil {
		return extension.DiscoveryPage{}, errors.New("cloud client configuration failed")
	}
	query := map[string]*string{"RegionId": dara.String(scope.Region), "PageNumber": dara.String(strconv.Itoa(int(page))), "PageSize": dara.String("100")}
	if c.service == "ecs" {
		query["AdditionalAttributes.1"] = dara.String("NETWORK_PRIMARY_ENI_IP")
	}
	result, err := sdk.CallApi(&openapi.Params{Action: dara.String(c.action), Version: dara.String(c.version), Protocol: dara.String("HTTPS"), Pathname: dara.String("/"), Method: dara.String("POST"), AuthType: dara.String("AK"), BodyType: dara.String("json"), ReqBodyType: dara.String("formData"), Style: dara.String("RPC")}, &openapi.OpenApiRequest{Query: query}, &dara.RuntimeOptions{Autoretry: dara.Bool(false), ReadTimeout: dara.Int(25000), ConnectTimeout: dara.Int(5000)})
	if err != nil {
		return extension.DiscoveryPage{}, errors.New("provider request failed")
	}
	body, ok := result["body"].(map[string]any)
	if !ok {
		return extension.DiscoveryPage{}, errors.New("invalid provider body")
	}
	return c.normalize(body, scope.Region, page)
}
func (c *Connector) normalize(body map[string]any, region string, page int32) (extension.DiscoveryPage, error) {
	total, ok := number(body["TotalCount"])
	if !ok || total < 0 || total > 5000 {
		return extension.DiscoveryPage{}, errors.New("invalid or excessive provider total")
	}
	collection, ok := body[c.collection].(map[string]any)
	if !ok {
		return extension.DiscoveryPage{}, errors.New("provider collection missing")
	}
	rawItems, ok := collection[c.item].([]any)
	if !ok || len(rawItems) > 100 {
		return extension.DiscoveryPage{}, errors.New("invalid provider page")
	}
	resources := []extension.DiscoveredResource{}
	for _, item := range rawItems {
		raw, ok := item.(map[string]any)
		if !ok {
			return extension.DiscoveryPage{}, errors.New("invalid provider resource")
		}
		id, ok := raw[c.idField].(string)
		if !ok || id == "" || len(id) > 200 {
			return extension.DiscoveryPage{}, errors.New("resource identity missing")
		}
		name, _ := raw[c.nameField].(string)
		if name == "" {
			name = id
		}
		if len([]rune(name)) > 80 {
			name = string([]rune(name)[:80])
		}
		attributes := map[string]any{"region": region}
		for provider, field := range c.fields {
			if value, exists := raw[provider]; exists && value != nil {
				switch field {
				case "cpu", "memory_mb", "gpu", "bandwidth_mbps", "storage_gb", "port":
					if n, valid := number(value); valid {
						attributes[field] = float64(n)
					}
				default:
					if text, ok := value.(string); ok && text != "" && len(text) <= 256 {
						attributes[field] = text
					}
				}
			}
		}
		// Nested ECS VPC data is copied by an explicit field mapping.
		if c.service == "ecs" {
			addresses, err := ecsAddresses(raw)
			if err != nil {
				return extension.DiscoveryPage{}, err
			}
			for key, value := range addresses {
				attributes[key] = value
			}
			if vpc, ok := raw["VpcAttributes"].(map[string]any); ok {
				for from, to := range map[string]string{"VpcId": "vpc_id", "VSwitchId": "vswitch_id"} {
					if value, ok := vpc[from].(string); ok && len(value) <= 256 {
						attributes[to] = value
					}
				}
			}
		}
		resources = append(resources, extension.DiscoveredResource{ExternalID: id, Name: name, Attributes: attributes})
	}
	more := int64(page)*100 < total
	if more && len(resources) != 100 {
		return extension.DiscoveryPage{}, errors.New("incomplete provider pagination")
	}
	if !more && int64((page-1)*100+int32(len(resources))) != total {
		return extension.DiscoveryPage{}, errors.New("unstable provider pagination")
	}
	return extension.DiscoveryPage{Resources: resources, More: more}, nil
}
func number(value any) (int64, bool) {
	switch v := value.(type) {
	case json.Number:
		n, err := v.Int64()
		return n, err == nil
	case float64:
		return int64(v), v == float64(int64(v))
	case int:
		return int64(v), true
	case int32:
		return int64(v), true
	case int64:
		return v, true
	case string:
		n, err := strconv.ParseInt(v, 10, 64)
		return n, err == nil
	}
	return 0, false
}
