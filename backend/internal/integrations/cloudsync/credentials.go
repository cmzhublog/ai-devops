package cloudsync

import (
	"context"
	"errors"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
	"regexp"
	"strings"

	"github.com/cmzhublog/ai-devops/backend/internal/extension"
	"github.com/jackc/pgx/v5"
)

// ResolveCredentials reads the current pair, so rotations also affect queued jobs.
// An empty pair indicates a legacy file reference; decryption errors never fall back.
func (s *Service) ResolveCredentials(ctx context.Context, scope extension.DiscoveryScope) (extension.CloudCredentials, error) {
	row, err := s.q.FindCloudCredentials(ctx, scope.AccountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return extension.CloudCredentials{}, nil
	}
	if err != nil {
		return extension.CloudCredentials{}, extension.ErrCredentialsUnavailable
	}
	secret, err := s.vault.Open(row.SecretCiphertext, "aliyun:"+scope.AccountID+":"+row.AccessKeyID)
	if err != nil {
		return extension.CloudCredentials{}, extension.ErrCredentialsUnavailable
	}
	return extension.CloudCredentials{ID: row.AccessKeyID, Secret: secret}, nil
}

// prepareCredentials keeps validation and encryption separate from the account transaction.
// Empty ciphertext means the existing pair must remain untouched.
func (s *Service) prepareCredentials(id string, input AccountInput, old dbgen.FindCloudAccountRow) (string, string, error) {
	if input.AccessKeySecret != "" {
		if !regexp.MustCompile(`^[A-Za-z0-9]{16,128}$`).MatchString(input.AccessKeyID) {
			return "", "", apperror.InvalidFields(map[string]string{"access_key_id": "AccessKey ID 须为 16–128 位英文字母或数字"})
		}
		if !regexp.MustCompile(`^[A-Za-z0-9+/=_-]{16,128}$`).MatchString(input.AccessKeySecret) {
			return "", "", apperror.InvalidFields(map[string]string{"access_key_secret": "AccessKey Secret 须为 16–128 位合法字符，不能含空格或换行"})
		}
		if s.vault == nil {
			return "", "", apperror.ProtectedFields(map[string]string{"access_key_secret": "服务器未配置凭据加密主密钥，请联系部署管理员"})
		}
		ciphertext, err := s.vault.Seal(input.AccessKeySecret, "aliyun:"+id+":"+input.AccessKeyID)
		return "", ciphertext, err
	}
	if input.AccessKeyID != "" && input.AccessKeyID != old.AccessKeyID {
		return "", "", apperror.InvalidFields(map[string]string{"access_key_secret": "更换 AccessKey ID 时必须同时填写对应 Secret"})
	}
	if old.HasAccessKey {
		return "", "", nil
	}
	reference := old.CredentialReference
	if old.ID == "" {
		reference = input.CredentialReference
	}
	if reference == "" {
		return "", "", apperror.InvalidFields(map[string]string{"access_key_secret": "请填写阿里云 AccessKey ID 和 AccessKey Secret"})
	}
	if !regexp.MustCompile(`^[a-zA-Z0-9_.-]{3,64}$`).MatchString(reference) || strings.Contains(reference, "..") {
		return "", "", apperror.InvalidFields(map[string]string{"credential_reference": "旧凭据引用格式无效，请改为填写 AK/SK"})
	}
	return reference, "", nil
}
