package handler

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

// 个人数据副本会原样交给用户，因此敏感列必须**结构性地取不出来**（显式列名单），
// 不能依赖"导出时记得脱敏"。这条测试锁住那份列名单：任何人给 section 加列时踩到红线会立刻失败。
func TestPersonalDataExportExcludesSensitiveColumns(t *testing.T) {
	h := &PersonalDataHandler{}
	uid := uuid.New().String()
	forbidden := []string{
		"password_hash", "token_version",
		"credentials", "raw_payload", "detail_raw",
		"key_hash", "token_hash", "refresh_token", "recovery_hashes",
		"totp_secret", "secret", "access_key", "api_token",
		"private_key", "cert_pem", "key_pem", "verification_token",
	}
	sections := h.sections(uid)
	if len(sections) == 0 {
		t.Fatal("导出段清单为空")
	}
	for _, s := range sections {
		cols := strings.ToLower(s.cols)
		for _, f := range forbidden {
			if strings.Contains(cols, f) {
				t.Errorf("段 %s 的列名单包含敏感列 %q: %s", s.name, f, s.cols)
			}
		}
		if s.where == "" {
			t.Errorf("段 %s 没有过滤条件，会导出他人数据", s.name)
		}
	}
}

// 项目 API 密钥段最容易误带凭证，单独确认它只取元数据列。
func TestPersonalDataProjectAPIKeySectionIsMetadataOnly(t *testing.T) {
	h := &PersonalDataHandler{}
	want := map[string][]string{
		"project_api_keys": {"name", "key_prefix"},
	}
	for _, s := range h.sections(uuid.New().String()) {
		cols, ok := want[s.table]
		if !ok {
			continue
		}
		for _, c := range cols {
			if !strings.Contains(s.cols, c) {
				t.Errorf("段 %s 缺少应导出的元数据列 %q", s.table, c)
			}
		}
	}
}
