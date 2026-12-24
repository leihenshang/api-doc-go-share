// Package syncapi 是服务端与桌面客户端之间的**同步线协议**（wire contract）唯一真源。
//
// 为什么单独成包（P2-1）：同步的请求/响应结构与 SyncPayload 原来在两端各写一份
// （服务端 service/sync.go、客户端 syncengine/client.go），字段名/`json` tag/可选性
// 全靠人工同步——一端加了字段、另一端没加，表现是「某个字段同步丢失」且不报错。
// 现在两端都 type alias 到这里，字段不一致在编译期就不可能发生。
//
// 约定：本包只放**能在网络上对得上**的东西（结构 + 常量），不放业务规则、不做 IO。
// 改动这里等于改协议，必须：改 CHANGELOG → 打 tag → 两端升 require，
// 且破坏性改动要同步升 Proto。
package syncapi

import "encoding/json"

// Proto 当前同步协议版本（能力协商用，服务端 /meta 回传，客户端校验下限）。
// v2：请求级变量改走 variable 表（scope=1 + api_uid），移除 extra.vars 通道；
//
//	OpResult 增加 uid（服务端复用已有行时回传规范 ext_uid）。
const Proto = 2

// 条目类型（entity_type / push 的 type 字段取值）。
const (
	TypeGroup    = "group"
	TypeAPI      = "api"
	TypeDoc      = "doc"
	TypeExample  = "example"
	TypeVariable = "variable"
	TypeVarEnv   = "variable_env"
	// TypeFieldMapping 项目级字段字典（field_mapping 表）：field/type/description。
	TypeFieldMapping = "field_mapping"
	// TypeDefaults 集合级公共参数（项目级单例、服务端权威）：不经 change_log 推送，
	// 由服务端在每次增量/快照响应里附带当前值，客户端按 uid 幂等覆盖本地镜像。
	TypeDefaults = "defaults"
)

// 变量作用域（variable 条目的 Payload.Scope）。两级项目变量用 EnvUID 区分：
// EnvUID 为空 = 集合/项目通用（客户端集合级），非空 = 具体环境的变量。
//
//	请求级：APIUID 必填（指向接口），仅对该接口生效
//	项目级：EnvUID 为空=集合级，非空=环境级
//	分组级：GroupUID 必填（指向目录分组），仅对分组及其子分组生效
const (
	VarScopeRequest = 1
	VarScopeProject = 2
	VarScopeFolder  = 3
)

// 操作类型。
const (
	OpUpsert = "upsert"
	OpDelete = "delete"
)

// push 逐条结果的状态取值。
const (
	StatusOK       = "ok"
	StatusConflict = "conflict"
	StatusRejected = "rejected"
)

// Meta 能力协商（GET /meta）。
type Meta struct {
	ServerVersion    string   `json:"server_version"`
	APIVersion       string   `json:"api_version,omitempty"`
	SyncProto        int      `json:"sync_proto"`
	Features         []string `json:"features"`
	MinClientVersion string   `json:"min_client_version,omitempty"`
}

// State 游标探测（GET /sync/state）。
type State struct {
	Cursor          int64 `json:"cursor"`
	OldestAvailable int64 `json:"oldest_available"`
	// GlobalCursor 全局变量（scope=3，project_id=0）的最新变更 id。
	//
	// 为什么要单独一个游标：全局变量不属于任何项目，不推进项目游标。客户端若只看 Cursor
	// 判断「要不要拉」，管理员改了全局变量而项目本身无变更时，就永远拉不到 ——
	// 表现为同一请求在 Web 与客户端跑出不同结果。客户端应把（Cursor 或 GlobalCursor
	// 任一前进）作为「需要拉一次增量」的条件（增量响应里会附带全局变量当前值）。
	GlobalCursor int64 `json:"global_cursor,omitempty"`
}

// Item 增量/快照里的一条。
type Item struct {
	Type    string          `json:"type"`
	UID     string          `json:"uid"`
	Op      string          `json:"op"`
	Payload json.RawMessage `json:"payload,omitempty"`
	ItemRev int64           `json:"item_rev"`
	Deleted bool            `json:"deleted,omitempty"`
}

// Changes 增量响应（GET /sync/changes）。
type Changes struct {
	Cursor  int64  `json:"cursor"`
	Items   []Item `json:"items"`
	HasMore bool   `json:"has_more"`
	Gap     bool   `json:"gap"`
}

// Snapshot 全量响应（GET /sync/snapshot）。
type Snapshot struct {
	Cursor  int64  `json:"cursor"`
	Items   []Item `json:"items"`
	HasMore bool   `json:"has_more"`
	Offset  int    `json:"offset"`
}

// Op push 的一条（POST /sync/push 的 ops 元素）。
type Op struct {
	OpID    string          `json:"op_id"`
	Op      string          `json:"op"`
	Type    string          `json:"type"`
	UID     string          `json:"uid"`
	BaseRev int64           `json:"base_rev"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

// PushReq push 请求体。
type PushReq struct {
	ProjectID  uint64 `json:"project_id"`
	DeviceID   string `json:"device_id"`
	DeviceName string `json:"device_name"`
	Ops        []Op   `json:"ops"`
}

// OpResult push 逐条结果。
type OpResult struct {
	OpID    string          `json:"op_id"`
	Status  string          `json:"status"` // ok | conflict | rejected
	ItemRev int64           `json:"item_rev,omitempty"`
	Reason  string          `json:"reason,omitempty"`
	Server  json.RawMessage `json:"server,omitempty"` // conflict 时的服务端版本
	// UID 服务端落库后的规范 ext_uid（ok 时可选返回）：客户端推送的 op.uid 若与服务端
	// 已有同名行（例如 Web 先建的随机 UUID）不同，服务端会复用该行并在这里回传其真实 uid，
	// 客户端据此更新本地身份，后续删除/冲突才能对上同一条。
	UID string `json:"uid,omitempty"`
}

// PushResp push 响应体。
type PushResp struct {
	Results []OpResult `json:"results"`
	Cursor  int64      `json:"cursor"`
}

// Payload 条目序列化载荷（客户端按 Item.Type 解析）。
//
// 字段按条目类型分组，全部 omitempty：一条变更只会带上自己那组字段。
type Payload struct {
	// group
	Title    string `json:"title,omitempty"`
	PID      string `json:"parent_uid,omitempty"`
	Priority int    `json:"priority,omitempty"`
	// api
	Name     string `json:"name,omitempty"`
	Method   string `json:"method,omitempty"`
	URL      string `json:"url,omitempty"`
	GroupUID string `json:"group_uid,omitempty"`
	Extra    string `json:"extra,omitempty"` // 客户端全量原文 JSON（S11）
	// ApiStatus 接口生命周期（1=草稿 2=已发布 3=已废弃）。服务端权威：客户端一般不回推，
	// 键缺失（0）= 不改服务端状态，所以「Web 标废弃、客户端同步」不会把状态抹掉。
	// 键名带 api_ 前缀：上面的 status 是「响应示例的 HTTP 状态码」，两者语义不同。
	ApiStatus int `json:"api_status,omitempty"`
	// Version 业务版本号（可空）；DeprecatedAt 首次废弃时间（RFC3339）。
	Version      string `json:"version,omitempty"`
	DeprecatedAt string `json:"deprecated_at,omitempty"`
	// doc
	Content string `json:"content,omitempty"`
	Icon    string `json:"icon,omitempty"`
	// DocSeq 文档同层排序权重（对应服务端 doc.priority 与客户端 frontmatter 的 seq）。
	// 键名独立于 example 的 seq：两者语义不同，混用会让示例顺序污染文档顺序。
	DocSeq int `json:"doc_seq,omitempty"`
	// example（响应示例）：Name 复用为示例名
	APIUID      string `json:"api_uid,omitempty"`
	Sample      string `json:"sample,omitempty"`
	Status      int    `json:"status,omitempty"`
	ContentType string `json:"content_type,omitempty"`
	Seq         int    `json:"seq,omitempty"`
	// variable / variable_env（S16）：Name 复用为变量名/环境名；secret 变量的 Value
	// 为客户端密文（enc:v1: 前缀）——服务端只存储、不解析。
	EnvUID  string `json:"env_uid,omitempty"`
	Value   string `json:"value,omitempty"`
	Secret  bool   `json:"secret,omitempty"`
	Enabled *bool  `json:"enabled,omitempty"`
	// Defaults 集合级公共请求头/认证（JSON 文本，{"headers":[...],"auth":{...}}）。
	// 项目级单例、服务端权威：客户端只读落地到本地清单，发送时在「请求未覆盖」时套用。
	// 空串 = 未设置（客户端据此可清空本地镜像）。
	Defaults string `json:"defaults,omitempty"`
	// Scope 变量作用域，取值见 VarScope* 常量（1=请求级 2=项目级 3=分组级）。
	// 项目级用 EnvUID 区分集合/环境；APIUID 为请求变量所属接口；GroupUID 为分组变量所属分组。
	Scope int `json:"scope,omitempty"`
	// Redacted 为真表示服务端没有下发明文敏感值（调用方无明文权限，审核 H-11）：
	// 客户端必须保留本地已有值，不得用空值/掩码值覆盖。密文（enc:v1:）始终原样回传。
	Redacted bool `json:"redacted,omitempty"`
	// field_mapping：项目字段字典（Field 为字段路径如 data.list[].id，FieldType 为类型名）。
	Field       string `json:"field,omitempty"`
	FieldType   string `json:"field_type,omitempty"`
	Description string `json:"description,omitempty"`
	// 通用
	Deleted bool `json:"deleted,omitempty"`
}
