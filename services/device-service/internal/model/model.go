// Package model device-service 领域模型与 API DTO 定义
//
// 对齐：docs/ §3.5（错误码分段/统一响应体）/ §4.3（devices/device_bindings/install_records/baselines）/ §4.6（状态机）
//
//	docs/ / bindDevice / saveBaseline / getProvisionKey）
//	PRD §8.1（设备状态机）· §7C（技师安装流程）
package model

import (
	"encoding/hex"
	"fmt"
	"math"
	"regexp"
	"time"

	"github.com/bracesync/bracesync/services/units"
)

// PointCount 校准基线点位数（对齐 baselines.offset_values CHECK 长度=20）
const PointCount = 20

// DefaultModel 默认设备型号（devices.model DEFAULT）
const DefaultModel = "PRS-ML05-RC"

// DefaultContactAreaCm2 压力点有效受压面积的注册默认值（Boss 标称 0.8cm×0.8cm 单点 = 0.64 cm²）。
//
// 🔴 这一条是对 T508 口径的反裁：000034 曾刻意「默认值不落库、不作读侧兜底」，代价是每台新注册
// 设备的 contact_area_cm2 都是 NULL，患者端/admin 端 kPa 档整片 fail-closed 显示 --。
// Boss 2026-10-17 真机数据链实证后下令注册面自带默认（TAPD 1133005753001000501 / T715）。
// 换算口径不动（kPa = N / area(cm²) × 10，见 PRD §7A.2.1），本常量只保证分母非空。
const DefaultContactAreaCm2 = 0.64

// DefaultContactArea 注册默认面积的指针形（字段是 *float64，const 不可取址）。
// 每次调用返回独立地址，避免调用方改写把同包其余默认值一起改掉。
func DefaultContactArea() *float64 {
	area := DefaultContactAreaCm2
	return &area
}

// ─────────────────────────────────────────────────────────────
// 设备状态机（架构 §4.6 + PRD §8.1）
// ─────────────────────────────────────────────────────────────

// 设备状态枚举（devices.status CHECK 约束一致）
const (
	StatusOnline   = "online"
	StatusOffline  = "offline"
	StatusAbnormal = "abnormal"
	StatusUnbound  = "unbound"
)

// ReportEvent 上报/补传事件（状态机推导输入）
type ReportEvent struct {
	Ts        time.Time // 帧采集时刻（单调推进 last_report_at 的依据）
	FaultCode int       // 故障码，0=正常
}

// NextStatusOnReport 上报事件的状态推导：故障帧 → abnormal，正常帧 → online（故障解除自动恢复）。
// abnormal > offline 优先级（PRD §8.1）由"最新帧口径"天然满足：本函数只依据最新帧判定。
func NextStatusOnReport(ev ReportEvent) string {
	if ev.FaultCode > 0 {
		return StatusAbnormal
	}
	return StatusOnline
}

// NextStatusOnBind 绑定后的状态推导：unbound → offline（已绑定未上报），其余状态保持（换绑不清空在线态）
func NextStatusOnBind(current string) string {
	if current == StatusUnbound {
		return StatusOffline
	}
	return current
}

// deviceIDPattern device_id 格式：字母数字开头，允许 -/_，长度 4–48（VARCHAR(48)）
var deviceIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{3,47}$`)

// ValidDeviceID 校验 device_id 格式
func ValidDeviceID(id string) bool { return deviceIDPattern.MatchString(id) }

// ValidDeviceSecret 校验 device_secret 格式：必须为 64 字符 hex 字符串。
// 固件约定（docs/design/hardware/BLE配网协议确认-小顾-2026-09-05.md §3）：
// HKDF 的 ikm 取 device_secret 的 64 字符 hex ASCII 字节（64B），而非 hex 解码后的 32B。
// 注册/派生两端均须保证 secret 为 64-hex，否则与固件静默派生出不同密钥。
func ValidDeviceSecret(s string) bool {
	if len(s) != 64 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

// ─────────────────────────────────────────────────────────────
// 错误码（架构 §3.5：2xxxx 设备域；1xxxx 用户域；9xxxx 系统级）
// ─────────────────────────────────────────────────────────────

const (
	CodeOK              = 0
	CodeInvalidParam    = 20400 // 参数非法（device_id 格式 / offset_values 长度 / installId 解析）
	CodeNotFound        = 20404 // 设备域资源不存在（device / install_record）
	CodeForbidden       = 20403 // 越权访问（T193 水平越权：非本人绑定设备）
	CodeConflict        = 20409 // 状态冲突（设备已被他患者占用而拒绝 / 一患者一设备 T299 / 基线已存在 / 安装与绑定不一致）
	CodeTooMany         = 20429 // 请求过频（T091 配网密钥重发间隔内重复领取）
	CodeUserResNotFound = 10404 // 用户域资源不存在（patient / technician，owner: user-service）
	CodeInternal        = 90001 // 系统内部错误
)

// ReasonDeviceSecretUnusable 「这台设备的密钥材料不可用」（行在、密文不成立）的机器可读判据。
//
// T573：这一支与「device-service 没答上」不是一种故障——前者按设备、永久、复跑不变，
// 后者全站、临时。但两者在响应面上都只剩 code=90001，网关无从分辨，于是单点数据问题
// 在告警链上长成网关不可用（502）。这里在错误的结构化附带数据（AppError.Data，T299 那条腿）
// 上留一个 reason，让网关能把分开的两支各自归位；码表不动，客户端契约不动。
const ReasonDeviceSecretUnusable = "device_secret_unusable"

// ReasonKey AppError.Data 里放 reason 的那个键名（与网关侧解析处同名）
const ReasonKey = "reason"

// AppError 业务错误：携带统一响应 code 与建议 HTTP 状态
type AppError struct {
	Code       int    `json:"code"`
	Message    string `json:"message"`
	HTTPStatus int    `json:"-"`
	// Data 错误的结构化附带数据（T299：409 携带占用中的设备号，供前端填提示，不让它解析文案）；
	// 由 handler 放进统一响应体的 data 字段，本身不参与序列化。
	Data any `json:"-"`
}

func (e *AppError) Error() string { return fmt.Sprintf("code=%d: %s", e.Code, e.Message) }

func newAppError(code, httpStatus int, format string, args ...any) *AppError {
	return &AppError{Code: code, HTTPStatus: httpStatus, Message: fmt.Sprintf(format, args...)}
}

func ErrInvalidParam(format string, args ...any) *AppError {
	return newAppError(CodeInvalidParam, 400, format, args...)
}

func ErrNotFound(format string, args ...any) *AppError {
	return newAppError(CodeNotFound, 404, format, args...)
}

// ErrForbidden T193：水平越权（患者领非本人绑定设备的配网密钥）→ HTTP 403
func ErrForbidden(format string, args ...any) *AppError {
	return newAppError(CodeForbidden, 403, format, args...)
}

func ErrConflict(format string, args ...any) *AppError {
	return newAppError(CodeConflict, 409, format, args...)
}

// ErrTooMany T091：配网密钥重发间隔内重复领取 → HTTP 429
func ErrTooMany(format string, args ...any) *AppError {
	return newAppError(CodeTooMany, 429, format, args...)
}

func ErrUserResNotFound(format string, args ...any) *AppError {
	return newAppError(CodeUserResNotFound, 404, format, args...)
}

func ErrInternal(format string, args ...any) *AppError {
	return newAppError(CodeInternal, 500, format, args...)
}

// ─────────────────────────────────────────────────────────────
// 领域实体（对齐 database-design / 000001+000002 migration）
// ─────────────────────────────────────────────────────────────

// Device devices 表行（device_secret_enc 密文不出 service 层）
type Device struct {
	DeviceID        string
	Model           string
	FirmwareVersion string
	DeviceSecretEnc []byte // AES-GCM 密文（nonce||ciphertext），禁止对外返回
	SecretVersion   int
	PatientID       *string // NULL=未绑定
	WifiSSID        *string
	// ContactAreaCm2 压力点有效受压面积（cm2，T508 / PRD §7A.2.1）。
	// T715 起注册即写 DefaultContactAreaCm2 ⇒ 新设备恒非空；NULL 只余两类：迁移 000040 之前的
	// 存量未回填行、以及绕过注册端点直接建行的夹具。读侧仍不得用常量补位——库里 NULL 就回 null，
	// 让 kPa 档 fail-closed 显示 --，这是「这台设备的面积真的没人配过」的唯一可辨态。
	ContactAreaCm2 *float64
	BindTime       *time.Time
	Status         string
	LastReportAt   *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// Binding device_bindings 表行（当前绑定权威源，架构 §4.3）
type Binding struct {
	BindingID  int64
	DeviceID   string
	PatientID  string
	BindAt     time.Time
	UnbindAt   *time.Time // NULL=当前有效
	Reason     *string    // install / rebind / unbind
	OperatorID *string
}

// 绑定变更原因（device_bindings.reason 取值）
const (
	ReasonInstall = "install" // 首次绑定（安装流程）
	ReasonRebind  = "rebind"  // 换绑
	ReasonUnbind  = "unbind"  // 解绑
)

// install_records.wifi_status 全量取值（T447，Boss 2026-09-28 裁定②甲：2 值扩 4 值）。
// 与迁移 scripts/db/migrations/000031_t447_wifi_status_four_values_winner.up.sql 的 CHECK 是同一集合，
// 两侧由 wifi_status_t447_test.go 比对字面值钉住（改一侧不改另一侧 = 用例判红）；
// packages/shared-types 的 wifiStatus 联合类型是第三侧，同由该用例的正向集合覆盖。
const (
	WifiStatusConnected    = "connected"    // 配网成功。唯一写侧 = repo.SetWifiSSID（BLE 配网回写）
	WifiStatusUnconfigured = "unconfigured" // 从未配网。列默认值（000001:129）
	WifiStatusFailed       = "failed"       // 已配上 WiFi 但云端不可达（T447 新增）
	WifiStatusSkipped      = "skipped"      // 技师主动跳过配网（T447 新增）
)

// ValidWifiStatus wifi_status 合法性校验（T447）。
// 大小写敏感：'CONNECTED' 之类不在集合内 —— 与库侧 CHECK 同一口径，
// 目的是让脏值在 service 层回 400，而不是穿过校验后由 CHECK 报 23514、被 handler 兜成 500。
func ValidWifiStatus(v string) bool {
	switch v {
	case WifiStatusConnected, WifiStatusUnconfigured, WifiStatusFailed, WifiStatusSkipped:
		return true
	}
	return false
}

// InstallRecord install_records 表行
type InstallRecord struct {
	InstallID     int64
	DeviceID      string
	PatientID     string
	TechID        string
	CalibrateTime time.Time
	BaselineID    *int64 // 校准完成后回填（P0-3 UNIQUE，1:1）
	// OffsetValues 基线 20 点偏移值（T248 9.1）。仅 GetInstall LEFT JOIN baselines 填充；
	// 未校准 / 列表投影为 nil。
	OffsetValues []float32
	Notes        *string
	SignatureURL *string
	WifiStatus   string // 四值见上方常量块（T447）
	CreatedAt    time.Time
	// T418 详情展示列：仅 GetInstall 的 LEFT JOIN patients/technicians/devices 填充
	// （列表投影走 InstallListItem，不经这些字段；写侧不填 ⇒ nil）。
	// nil = 关联行缺失（患者/技师被删、设备未注册），详情接口回 null 而不是伪造空串。
	PatientName *string
	TechName    *string
	DeviceModel *string
}

// Baseline baselines 表行
type Baseline struct {
	BaselineID   int64
	InstallID    int64
	DeviceID     string
	OffsetValues []float32 // 定长 20（CHECK 约束兜底）
	CalibratorID string
	CreatedAt    time.Time
}

// ─────────────────────────────────────────────────────────────
// 校准状态（T248 9.3 · 设计稿 安装记录.html:106,173「校准」列）
// ─────────────────────────────────────────────────────────────

// 校准状态枚举（install_records 读侧派生，不落库）
const (
	CalibStatusUncalibrated = "uncalibrated" // 无基线（baseline_id IS NULL）
	CalibStatusNormal       = "normal"       // 20 点偏移均在阈值内 → 设计稿「校准正常」
	CalibStatusAbnormal     = "abnormal"     // 存在越界点 → 设计稿「校准异常」
)

// CalibStatus 由基线偏移值派生校准状态。offsets 为存储空间 mN（T733 方案A），thresholdN 为展示空间 N，
// 比较前经 units.MnToN 归一（唯一换算真源，不得另写字面量）；thresholdN <= 0 时不判定越界
// （阈值未配置 ⇒ 只区分已/未校准，避免以占位值冒充业务口径）；越界按偏移绝对值比较（偏移可为负）。
func CalibStatus(baselineID *int64, offsets []float32, thresholdN float32) string {
	if baselineID == nil {
		return CalibStatusUncalibrated
	}
	if thresholdN <= 0 {
		return CalibStatusNormal
	}
	for _, v := range offsets {
		if float32(math.Abs(units.MnToN(float64(v)))) > thresholdN {
			return CalibStatusAbnormal
		}
	}
	return CalibStatusNormal
}

// ─────────────────────────────────────────────────────────────
// API DTO（camelCase，对齐 shared-types Device / api-contracts.ts）
// ─────────────────────────────────────────────────────────────

// DeviceDTO 对齐 shared-types Device（不含任何密钥材料）
type DeviceDTO struct {
	DeviceID        string  `json:"deviceId"`
	Model           string  `json:"model"`
	FirmwareVersion string  `json:"firmwareVersion"`
	PatientID       *string `json:"patientId"`
	WifiSsid        *string `json:"wifiSsid"`
	// ContactAreaCm2 T508：null = 未配置（前端 kPa 档显示 --），0 也是非法值不会出现。
	// T715 起注册自带 0.64 ⇒ 新设备这格是数值；无 omitempty，null 也必须把键序列化出来。
	ContactAreaCm2 *float64 `json:"contactAreaCm2"`
	BindTime       *string  `json:"bindTime"`
	Status         string   `json:"status"`
	LastReportAt   *string  `json:"lastReportAt"`
}

func fmtTs(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}

// ToDTO 领域实体 → 前端 DTO（ISO 8601 UTC，架构 §3.5）
func (d *Device) ToDTO() DeviceDTO {
	return DeviceDTO{
		DeviceID:        d.DeviceID,
		Model:           d.Model,
		FirmwareVersion: d.FirmwareVersion,
		PatientID:       d.PatientID,
		WifiSsid:        d.WifiSSID,
		ContactAreaCm2:  d.ContactAreaCm2,
		BindTime:        fmtTs(d.BindTime),
		Status:          d.Status,
		LastReportAt:    fmtTs(d.LastReportAt),
	}
}

// BindingDTO 绑定历史条目（运营后台追溯用）
type BindingDTO struct {
	BindingID  string  `json:"bindingId"`
	DeviceID   string  `json:"deviceId"`
	PatientID  string  `json:"patientId"`
	BindAt     string  `json:"bindAt"`
	UnbindAt   *string `json:"unbindAt"`
	Reason     *string `json:"reason"`
	OperatorID *string `json:"operatorId"`
}

// ToDTO Binding → DTO
func (b *Binding) ToDTO() BindingDTO {
	return BindingDTO{
		BindingID:  fmt.Sprintf("%d", b.BindingID),
		DeviceID:   b.DeviceID,
		PatientID:  b.PatientID,
		BindAt:     b.BindAt.UTC().Format(time.RFC3339),
		UnbindAt:   fmtTs(b.UnbindAt),
		Reason:     b.Reason,
		OperatorID: b.OperatorID,
	}
}
