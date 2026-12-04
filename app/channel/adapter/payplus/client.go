package payplus

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/charliswen/trade_go/app/channel/adapter"
	"github.com/charliswen/trade_go/pkg/httpx"
	"github.com/charliswen/trade_go/pkg/mask"
)

type payinAPIResult struct {
	Code      int
	Message   string
	Data      map[string]any
	Uncertain bool
	Transport adapter.TransportMeta
}

type payoutAPIResult struct {
	Code      int
	Message   string
	RawData   json.RawMessage
	DataMap   map[string]any
	Uncertain bool
	Transport adapter.TransportMeta
}

// buildHTTPClient 优先使用单测注入的 HTTPClient，生产环境复用 pkg/httpx.NewClient（自动挂载出口代理与超时）。
func (a *Adapter) buildHTTPClient(cred adapter.AccountCredentials) (*http.Client, error) {
	if a.httpClient != nil {
		return a.httpClient, nil
	}
	timeout := time.Duration(cred.TimeoutMs) * time.Millisecond
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	return httpx.NewClient(timeout, cred.EgressProxy)
}

// doPayinRequest 向 PayPlus 代收网关发起混合加密（RSA-OAEP-SHA512 + AES-256-GCM）POST 请求并自动解密响应体。
func (a *Adapter) doPayinRequest(
	ctx context.Context,
	cred adapter.AccountCredentials,
	cfg Config,
	uri string,
	payload map[string]any,
) (*payinAPIResult, error) {
	if cfg.AppID == "" || cfg.APIKey == "" || cfg.ClientID == "" || cfg.PublicKey == "" {
		return nil, fmt.Errorf("%w: payplus payin requires app_id, api_key, client_id and public_key", adapter.ErrInvalidCredentials)
	}
	env, keyHex, plainReqJSON, err := EncryptPayinEnvelope(cfg.PublicKey, payload)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", adapter.ErrInvalidCredentials, err)
	}

	client, err := a.buildHTTPClient(cred)
	if err != nil {
		return nil, err
	}

	endpoint := cfg.effectivePayinBaseURL(cred) + uri
	headers := map[string]string{
		"Content-Type": "application/json",
		"x-Api-Key":    cfg.APIKey,
		"x-client-id":  cfg.ClientID,
		"x-app-id":     cfg.AppID,
	}

	httpRes, reqErr := httpx.DoJSON(ctx, client, http.MethodPost, endpoint, headers, env)
	tm := adapter.TransportMetaFromHTTP(httpRes, uri)
	// 将脱敏后的业务明文写入 MaskedRequest 以便线上排查（绝不含会话 AES 密钥或 API Key）
	tm.MaskedRequest = sanitizeJSONBytes(plainReqJSON)

	if reqErr != nil {
		return &payinAPIResult{
			Message:   reqErr.Error(),
			Uncertain: true,
			Transport: tm,
		}, nil
	}
	if httpRes.IsUncertain {
		return &payinAPIResult{
			Code:      httpRes.StatusCode,
			Message:   fmt.Sprintf("upstream http %d", httpRes.StatusCode),
			Uncertain: true,
			Transport: tm,
		}, nil
	}

	var outer struct {
		Code    json.RawMessage `json:"code"`
		Message string          `json:"message"`
		Data    struct {
			ComponentDelta string `json:"componentDelta"`
		} `json:"data"`
	}
	if err := json.Unmarshal(httpRes.Body, &outer); err != nil {
		return &payinAPIResult{
			Message:   fmt.Sprintf("invalid payplus payin json: %v", err),
			Uncertain: true,
			Transport: tm,
		}, nil
	}

	code := parseJSONInt(outer.Code)
	out := &payinAPIResult{
		Code:      code,
		Message:   strings.TrimSpace(outer.Message),
		Transport: tm,
	}
	if code != 200 {
		if isUncertainPayPlusCode(code) {
			out.Uncertain = true
		}
		return out, nil
	}

	if strings.TrimSpace(outer.Data.ComponentDelta) == "" {
		out.Uncertain = true
		out.Message = "empty encrypted componentDelta in payplus response"
		return out, nil
	}
	decBytes, err := DecryptAESGCMBase64(outer.Data.ComponentDelta, keyHex)
	if err != nil {
		out.Uncertain = true
		out.Message = fmt.Sprintf("decrypt payplus response failed: %v", err)
		return out, nil
	}
	out.Transport.MaskedResponse = sanitizeJSONBytes(decBytes)

	dec := json.NewDecoder(bytes.NewReader(decBytes))
	dec.UseNumber()
	dataMap := make(map[string]any)
	if err := dec.Decode(&dataMap); err != nil {
		out.Uncertain = true
		out.Message = fmt.Sprintf("decode decrypted payplus data failed: %v", err)
		return out, nil
	}
	out.Data = dataMap
	return out, nil
}

// doPayoutRequest 向 PayPlus 代付网关发起带 SHA-256 Authorization 签名的 POST 请求。
func (a *Adapter) doPayoutRequest(
	ctx context.Context,
	cred adapter.AccountCredentials,
	cfg Config,
	uri string,
	payload map[string]any,
	isH5 bool,
) (*payoutAPIResult, error) {
	appID := cfg.effectivePayoutAppID()
	apiKey := cfg.effectivePayoutAPIKey()
	if appID == "" || apiKey == "" {
		return nil, fmt.Errorf("%w: payplus payout requires app_id and api_key", adapter.ErrInvalidCredentials)
	}

	client, err := a.buildHTTPClient(cred)
	if err != nil {
		return nil, err
	}

	sig := SignPayoutArgs(payload, apiKey, isH5)
	endpoint := cfg.effectivePayoutBaseURL(cred) + uri
	headers := map[string]string{
		"Content-Type":  "application/json",
		"AppId":         appID,
		"Authorization": sig,
	}

	httpRes, reqErr := httpx.DoJSON(ctx, client, http.MethodPost, endpoint, headers, payload)
	tm := adapter.TransportMetaFromHTTP(httpRes, uri)

	if reqErr != nil {
		return &payoutAPIResult{
			Message:   reqErr.Error(),
			Uncertain: true,
			Transport: tm,
		}, nil
	}
	if httpRes.IsUncertain {
		return &payoutAPIResult{
			Code:      httpRes.StatusCode,
			Message:   fmt.Sprintf("upstream http %d", httpRes.StatusCode),
			Uncertain: true,
			Transport: tm,
		}, nil
	}

	var outer struct {
		Code    json.RawMessage `json:"code"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(httpRes.Body, &outer); err != nil {
		return &payoutAPIResult{
			Message:   fmt.Sprintf("invalid payplus payout json: %v", err),
			Uncertain: true,
			Transport: tm,
		}, nil
	}

	code := parseJSONInt(outer.Code)
	out := &payoutAPIResult{
		Code:      code,
		Message:   strings.TrimSpace(outer.Message),
		RawData:   outer.Data,
		Transport: tm,
	}
	if code != 200 {
		// 资金安全铁律：仅将系统/框架异常码标记 Uncertain -> UNKNOWN；明确的 4xx/业务码交由上层按标准错误码归因
		if isUncertainPayPlusCode(code) {
			out.Uncertain = true
		}
		return out, nil
	}

	if len(outer.Data) > 0 {
		trimmed := bytes.TrimSpace(outer.Data)
		// 兼容 data 被编码成 JSON 字符串的情形
		if len(trimmed) > 0 && trimmed[0] == '"' {
			var inner string
			if err := json.Unmarshal(trimmed, &inner); err == nil {
				trimmed = bytes.TrimSpace([]byte(inner))
				out.RawData = trimmed
			}
		}
		if len(trimmed) > 0 && trimmed[0] == '{' {
			dec := json.NewDecoder(bytes.NewReader(trimmed))
			dec.UseNumber()
			m := make(map[string]any)
			if err := dec.Decode(&m); err == nil {
				out.DataMap = m
			}
		}
	}
	return out, nil
}

func parseJSONInt(raw json.RawMessage) int {
	s := strings.Trim(strings.TrimSpace(string(raw)), `"`)
	if s == "" || s == "null" {
		return 0
	}
	n, _ := strconv.Atoi(s)
	return n
}

func sanitizeJSONBytes(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return string(raw)
	}
	clean := mask.SanitizeMap(m)
	b, err := json.Marshal(clean)
	if err != nil {
		return ""
	}
	return string(b)
}
