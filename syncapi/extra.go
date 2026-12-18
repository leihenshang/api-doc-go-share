package syncapi

// 接口同步载荷 payload.extra 的键名与行结构（线协议第二层）。
//
// 为什么要收进共享库：extra 是一个 JSON 文本串，键名与各行结构此前在
// 服务端 sync_payload（出站/入站各写一遍）、客户端 sync_fields 各写一份，
// 键名或行字段一改就静默丢数据，且编译期抓不到。现在三处共用本文件的
// 常量与结构；改动这里的键名/字段等于改协议，需同步升 Proto 与两端 require。

// extra 对象的键名（服务端与客户端共同遵守的唯一真源）。
const (
	// 基础字段（HTTP 与 gRPC 通用，再细分为请求/响应两块）。
	ExtraKeyDesc    = "desc"    // 接口说明（Markdown）
	ExtraKeySummary = "summary" // API 概述（纯文本）

	// 请求侧。
	ExtraKeyHeaders = "headers" // []HeaderRow 的 JSON 文本
	ExtraKeyParams  = "params"  // []ParamRow 的 JSON 文本（仅 URL 查询参数）

	// 请求体（按 bodyType 决定哪几个键有效）。
	ExtraKeyBodyType   = "bodyType"   // none | json | text | form | multipart
	ExtraKeyBody       = "body"       // json/text 原文
	ExtraKeyBodyForm   = "bodyForm"   // []FormRow 的 JSON 文本（form/multipart）
	ExtraKeyBodyDescs  = "bodyDescs"  // {"a.b":"备注"} 的 JSON 文本（字段备注）
	ExtraKeyBodyFields = "bodyFields" // []BodyFieldRow 的 JSON 文本（请求体字段表格）

	// 认证 / 请求设置 / 脚本 / 脚本变量 / 断言。
	ExtraKeyAuth     = "auth"     // AuthRow 的 JSON 文本
	ExtraKeySettings = "settings" // SettingsRow 的 JSON 文本
	ExtraKeyScript   = "script"   // ScriptRow 的 JSON 文本
	ExtraKeyVars     = "vars"     // []ScriptVar 的 JSON 文本
	ExtraKeyAsserts  = "asserts"  // []AssertRow 的 JSON 文本

	// 响应侧文档。
	ExtraKeyRetType        = "retType"        // 响应 JSON 根类型（object/array 等）
	ExtraKeyRetParams      = "retParams"      // []RespParamRow 的 JSON 文本
	ExtraKeyRetSample      = "retSample"      // 响应样例原文
	ExtraKeyRetContentType = "retContentType" // json | text | xml | html | binary

	// ExtraKeyProtocol 接口协议（http / grpc）。
	ExtraKeyProtocol = "protocol"
)

// ExtraKeys 全部 extra 键（顺序固定，供两端做整份校验与测试断言）。
var ExtraKeys = []string{
	ExtraKeyDesc, ExtraKeySummary, ExtraKeyHeaders, ExtraKeyParams,
	ExtraKeyBodyType, ExtraKeyBody, ExtraKeyBodyForm, ExtraKeyBodyDescs, ExtraKeyBodyFields,
	ExtraKeyAuth, ExtraKeySettings, ExtraKeyScript, ExtraKeyVars, ExtraKeyAsserts,
	ExtraKeyRetType, ExtraKeyRetParams, ExtraKeyRetSample, ExtraKeyRetContentType,
	ExtraKeyProtocol,
}

// HeaderRow 请求头行（键名对齐 Web ApiHeader / 客户端 collection.KV 的同步形态）。
// Enabled 为 nil 表示启用，只有显式 false 才停用（不写 true，保证老数据字节稳定）。
type HeaderRow struct {
	Name        string `json:"name"`
	Value       string `json:"value"`
	Description string `json:"description"`
	Enabled     *bool  `json:"enabled,omitempty"`
}

// ParamRow URL 查询参数行（键名对齐 Web ApiParam / 客户端同步参数表）。
// Deprecated 的「查询 + JSON 请求体展平混一张表」已拆开：请求体字段走 BodyFieldRow。
type ParamRow struct {
	FieldName   string `json:"fieldName"`
	Type        string `json:"type"`
	Required    bool   `json:"required"`
	Description string `json:"description"`
	Example     string `json:"example"`
	Enabled     *bool  `json:"enabled,omitempty"`
}

// FormRow 请求体表单行（form / multipart）。
type FormRow struct {
	Name        string `json:"name"`
	Value       string `json:"value,omitempty"`
	Enabled     bool   `json:"enabled"`
	Description string `json:"description,omitempty"`
	Type        string `json:"type,omitempty"`
}

// BodyFieldRow 请求体字段表格行（对齐 collection.BodyField 的 JSON 形态）。
type BodyFieldRow struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Required    bool   `json:"required"`
	Example     string `json:"example,omitempty"`
	Description string `json:"description,omitempty"`
}

// RespParamRow 响应字段行（对齐 Web ApiParam；五个键始终显式输出）。
type RespParamRow struct {
	FieldName   string `json:"fieldName"`
	Type        string `json:"type"`
	Required    bool   `json:"required"`
	Description string `json:"description"`
	Example     string `json:"example"`
}

// AuthRow 认证配置（对齐 collection.Auth 的 JSON 形态）。
type AuthRow struct {
	Type     string `json:"type,omitempty"`
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
	Token    string `json:"token,omitempty"`
	Key      string `json:"key,omitempty"`
	Value    string `json:"value,omitempty"`
	In       string `json:"in,omitempty"`
}

// SettingsRow 请求设置行：布尔用三态整数（1 是 / 0 否 / -1 未设置）。
// 用整数而不是 *bool：缺键与 undefined 在部分序列化实现里会丢失「未设置」这一档。
type SettingsRow struct {
	Timeout         int   `json:"timeout,omitempty"`
	FollowRedirects int8  `json:"followRedirects"`
	MaxRedirects    int   `json:"maxRedirects,omitempty"`
	InsecureSSL     int8  `json:"insecureSsl"`
	EncodeURL       *bool `json:"encodeUrl,omitempty"`
}

// ScriptRow 脚本段（前置 / 后置）。
type ScriptRow struct {
	PreRequest   string `json:"preRequest,omitempty"`
	PostResponse string `json:"postResponse,omitempty"`
}

// ScriptVar 脚本变量行。
type ScriptVar struct {
	Name    string `json:"name"`
	Value   string `json:"value"`
	Enabled bool   `json:"enabled"`
}

// AssertRow 断言行。
type AssertRow struct {
	Name string `json:"name,omitempty"`
	Expr string `json:"expr"`
}
