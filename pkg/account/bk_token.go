/*
 * TencentBlueKing is pleased to support the open source community by making
 * 蓝鲸智云 - Go 开发框架 (BlueKing - Go Framework) available.
 * Copyright (C) 2017 THL A29 Limited, a Tencent company. All rights reserved.
 * Licensed under the MIT License (the "License"); you may not use this file except
 * in compliance with the License. You may obtain a copy of the License at
 *
 *	https://opensource.org/licenses/MIT
 *
 * Unless required by applicable law or agreed to in writing, software distributed under
 * the License is distributed on an "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND,
 * either express or implied. See the License for the specific language governing permissions and
 * limitations under the License.
 *
 * We undertake not to change the open source license (MIT license) applicable
 * to the current version of the project delivered to anyone in the future.
 */

package account

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-resty/resty/v2"
	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueapps-go/pkg/config"
	slogresty "github.com/TencentBlueKing/blueapps-go/pkg/logging/slog-resty"
)

// BkTokenAuthBackend 用于社区开源版本的用户登录 & 信息获取
type BkTokenAuthBackend struct{}

// Name 认证后端名称
func (b *BkTokenAuthBackend) Name() string {
	return bkTokenAuthBackendName
}

// GetLoginUrl 获取登录地址
func (b *BkTokenAuthBackend) GetLoginUrl(callbackUrl string) string {
	return fmt.Sprintf("%s/plain/?c_url=%s", config.G.Platform.BkPlatUrl.BkLogin, url.QueryEscape(callbackUrl))
}

// GetUserToken 获取用户凭证
func (b *BkTokenAuthBackend) GetUserToken(c *gin.Context) (string, error) {
	token, err := c.Request.Cookie("bk_token")
	if err != nil {
		return "", err
	}
	return token.Value, nil
}

// GetUserInfo 获取用户信息
func (b *BkTokenAuthBackend) GetUserInfo(c *gin.Context, token string) (*UserInfo, error) {
	endpoint := strings.ReplaceAll(config.G.Platform.ApiUrlTmpl, "{api_name}", "bk-login")
	userInfoURL := strings.TrimRight(endpoint, "/") + "/prod/login/api/v3/open/bk-tokens/userinfo/"
	authorization, _ := json.Marshal(map[string]string{
		"bk_app_code":   config.G.Platform.AppID,
		"bk_app_secret": config.G.Platform.AppSecret,
	})

	client := resty.New().SetLogger(slogresty.New(c.Request.Context())).SetTimeout(10 * time.Second)
	client.SetRedirectPolicy(resty.NoRedirectPolicy())

	var respData struct {
		Data struct {
			UserID      string `json:"bk_username"`
			LoginName   string `json:"login_name"`
			DisplayName string `json:"display_name"`
		} `json:"data"`
	}
	req := client.R().
		SetContext(c.Request.Context()).
		SetHeader("X-Bkapi-Authorization", string(authorization)).
		SetQueryParams(map[string]string{"bk_token": token}).
		ForceContentType("application/json").
		SetResult(&respData)
	if tenantID := config.G.Platform.AppTenantID; tenantID != "" {
		req.SetHeader("X-Bk-Tenant-Id", tenantID)
	}

	resp, err := req.Get(userInfoURL)
	if err != nil {
		// 避免将 URL 中的 bk_token 写入日志。
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}
		return nil, errors.Wrap(err, "bk-login userinfo request failed")
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, errors.Errorf("bk-login userinfo failed, status code: %d", resp.StatusCode())
	}
	user := respData.Data
	if user.UserID == "" {
		return nil, errors.New("bk-login returned empty bk_username")
	}
	return &UserInfo{
		ID:          user.UserID,
		DisplayName: cmp.Or(strings.TrimSpace(user.DisplayName), strings.TrimSpace(user.LoginName)),
		Token:       token,
		AuthSource:  b.Name(),
	}, nil
}

var _ AuthBackend = (*BkTokenAuthBackend)(nil)

// NewBkTokenAuthBackend ...
func NewBkTokenAuthBackend() AuthBackend {
	return &BkTokenAuthBackend{}
}
