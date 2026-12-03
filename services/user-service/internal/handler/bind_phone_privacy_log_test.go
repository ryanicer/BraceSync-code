// Package handler 2026-12 平台「违规收集手机号」代码侧整改回归闸。
//
// 缺陷原貌：bind-phone 的 10602 失败分支曾把微信返回的明文手机号
// 以 pure_from_wechat 字段写进 Info 日志。
// 整改后只允许输出 phone.Mask 脱敏值，且整条日志流中不得出现明文号码。
package handler

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bracesync/bracesync/services/user-service/internal/model"
	"github.com/bracesync/bracesync/services/user-service/internal/wechat"
)

// privacyPhoneClient 返回固定明文手机号。
// 不用 testhelper.MockWechatClient：其 purePhoneNumber 零值恒为空串，
// 掩码后固定为 "***"，测不出 138****8000 的真实形状。
type privacyPhoneClient struct{}

func (privacyPhoneClient) DoCode2Session(_ context.Context, _ string) (*wechat.Code2SessionResult, error) {
	return &wechat.Code2SessionResult{OpenID: "openid_privacy"}, nil
}

func (privacyPhoneClient) GetPhoneNumber(_ context.Context, _ string) (string, string, error) {
	return "13800138000", "86", nil
}

// TestBindPhone10602LogMasksPhoneNumber 10602 分支日志只允许出现脱敏手机号。
func TestBindPhone10602LogMasksPhoneNumber(t *testing.T) {
	e := newBindPhoneEnv(t)
	e.store.patientLogin = nil // 触发 10602：无匹配
	e.h.SetWXClient(privacyPhoneClient{})
	t464Capture.Clear()

	_, resp := e.doBindPhone("wechat_code_privacy", "", e.createBindToken("openid_privacy"))

	require.Equal(t, model.CodePatientNotFound, resp.Code, "无匹配应回 10602")

	var hit map[string]interface{}
	for _, entry := range t464Capture.Entries() {
		if msg, _ := entry["message"].(string); msg == "bind-phone: patient not found or inactive (10602)" {
			hit = entry
			break
		}
	}
	require.NotNil(t, hit, "10602 分支须留 Info 日志（反查 10602 的唯一通道）")

	assert.Equal(t, "138****8000", hit["phone_masked"], "日志里的手机号必须是 phone.Mask 脱敏值")

	raw, err := json.Marshal(t464Capture.Entries())
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "13800138000", "任何日志条目不得出现明文手机号")
}
