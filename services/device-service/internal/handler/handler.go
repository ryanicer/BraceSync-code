// Package handler device-service HTTP 接入层（Gin）
//
// 路由：
//
//	POST /api/v1/devices                          设备注册（幂等）
//	GET  /api/v1/devices                          设备分页列表（T030：patientName join）
//	GET  /api/v1/devices/:deviceId                设备详情
//	GET  /api/v1/devices/:deviceId/bindings       绑定历史（追溯）
//	POST /api/v1/devices/:deviceId/bind           绑定（同设备已被他患者绑定 → 自动换绑；目标患者已有其它设备 → 未带 confirmSwap 则 409，带则确认换绑，T299）
//	POST /api/v1/devices/:deviceId/rebind         换绑（旧绑定历史可追溯）
//	POST /api/v1/devices/:deviceId/unbind         解绑（幂等）
//	POST /api/v1/devices/:deviceId/wifi           WiFi 配置状态（wifi_ssid 维护）
//	PUT  /api/v1/devices/:deviceId/contact-area   有效受压面积配置（T508：kPa 档换算除数）
//	POST /api/v1/devices/:deviceId/provision-key  配网密钥派生（T067，HKDF-SHA256 16B→32hex）
//	POST /api/v1/install-records                  新建安装记录（技师安装流程）
//	GET  /api/v1/install-records/:id              单条安装记录详情（T122）
//	PUT  /api/v1/install-records/:id              回填安装元数据 notes/signatureUrl（T122）
//	GET  /api/v1/install-records                  安装记录分页列表（T030：姓名 join）
//	POST /api/v1/baselines                        校准基线落库（契约 saveBaseline）
//	GET  /api/v1/devices/:deviceId/baseline       设备当前生效基线只读（T407：avg_pressure 复算入参）
//	GET  /api/v1/admin/devices/:deviceId/secret-file    设备验签密钥文件下载（T728，仅 admin，每次留痕）
//	POST /api/v1/admin/device-secrets/export    批量导出勾选设备的密钥 zip（T728，仅 admin，≤50/次）
//	POST /api/v1/admin/devices/:deviceId/secret-regenerate  重新生成密钥（T728，仅 admin，旧值作废）
//	POST /internal/devices/:deviceId/report       上报/补传状态校正（服务间，不经网关）
//	GET  /internal/devices/:deviceId/secret       验签密钥查询（T032，仅 gateway 验签用，不经网关）
//	GET  /healthz                                 存活探针
//
// 统一响应体（架构 §3.5）：{ "code": 0, "message": "success", "data": {...} }
// 鉴权归 gateway（JWT / 设备验签）；操作人取网关注入的 X-User-Id（§5.2 内部信任链）。
//
// T387：设备域写端点（bind/rebind/unbind/wifi、安装记录创建与回填、基线保存）在服务层
// 按身份收口为技师 + 运营管理员 —— 网关 staffOnlyPatterns 对医护/客服放行，服务层不再跟随。
// 判定见 write_scope_t387.go。
package handler

import (
	"net/http"
	"os"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/bracesync/bracesync/services/device-service/internal/model"
	"github.com/bracesync/bracesync/services/device-service/internal/repo"
	"github.com/bracesync/bracesync/services/device-service/internal/service"
	"github.com/bracesync/bracesync/services/units"
)

// headerUserID gateway 鉴权通过后注入的操作人身份头（架构 §5.2）
const headerUserID = "X-User-Id"

// headerRole gateway 鉴权通过后注入的角色头（先剥离外部伪造值再按 JWT claims 注入）
const headerRole = "X-Role"

// 角色字面量（与 gateway cmd/server/rbac.go 同源约定，跨模块不直接依赖）
const (
	roleAdmin   = "ROLE_ADMIN"
	roleTech    = "technician"
	rolePatient = "patient"
)

// Handler HTTP 处理器
type Handler struct {
	svc     *service.DeviceService
	list    repo.ListStore     // T030 管理端列表查询（SetListStore 注入；nil 时列表端点 500）
	limiter *vendorRateLimiter // T706 厂商 key 面 QPS/日限（进程内）
}

// New 创建 Handler
func New(svc *service.DeviceService) *Handler {
	return &Handler{svc: svc, limiter: newVendorRateLimiter()}
}

// Router 组装路由（可测试）
func (h *Handler) Router() *gin.Engine {
	r := gin.New()
	r.Use(requestIDMiddleware()) // T464：关联号须先于任何会返回错误的环节
	r.Use(gin.Recovery())

	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	r.GET("/metrics", gin.WrapH(promhttp.Handler())) // T234 Prometheus 采集端点

	v1 := r.Group("/api/v1")
	{
		v1.POST("/devices", h.register)
		v1.GET("/devices/:deviceId", h.getDevice)
		v1.GET("/devices/:deviceId/bindings", h.listBindings)
		v1.POST("/devices/:deviceId/bind", h.bind)
		v1.POST("/devices/:deviceId/rebind", h.rebind)
		v1.POST("/devices/:deviceId/unbind", h.unbind)
		v1.POST("/devices/:deviceId/wifi", h.setWifi)
		v1.PUT("/devices/:deviceId/contact-area", h.setContactArea) // T508 有效受压面积配置
		v1.POST("/devices/:deviceId/provision-key", h.provisionKey) // T067
		v1.POST("/install-records", h.createInstall)
		v1.GET("/install-records/:id", h.getInstall)        // T122 单条详情
		v1.PUT("/install-records/:id", h.updateInstallMeta) // T122 回填元数据
		v1.POST("/baselines", h.saveBaseline)
		v1.GET("/devices/:deviceId/baseline", h.getDeviceBaseline) // T407 读侧（契约 getDeviceBaseline）
		h.registerListRoutes(v1)                                   // T030：GET /devices 列表 + GET /install-records 列表
	}

	internal := r.Group("/internal")
	{
		internal.POST("/devices/:deviceId/report", h.report)
		internal.GET("/devices/:deviceId/secret", h.getSecret) // T032 gateway 设备验签密钥来源
		internal.GET("/vendor-keys", h.vendorKeyCandidates)    // T706 gateway 厂商 key 鉴权候选行
		internal.POST("/vendor-denied", h.vendorDenied)        // T706 越权回报（audit + 自动停 key）
	}

	// T706 厂商 key 面：网关验签后注入 X-Vendor-* 三头；本组不走 JWT。
	vendor := v1.Group("/vendor")
	vendor.Use(h.vendorRateLimit())
	{
		vendor.POST("/devices", h.vendorBatchRegister)
		vendor.GET("/devices", h.vendorListDevices)
		vendor.GET("/devices/:deviceId", h.vendorDeviceMeta)
		vendor.GET("/devices/:deviceId/secret", h.vendorFetchSecret)
	}

	// T728：设备验签密钥的服务端专用端点（仅 ROLE_ADMIN，判定见 admin_secret_t728.go）。
	// 挂在 /admin/ 前缀下与网关 adminOnlyPatterns 同形；文件响应不是统一 JSON 信封（失败才回信封）。
	admin := v1.Group("/admin")
	{
		admin.GET("/devices/:deviceId/secret-file", h.downloadDeviceSecretFile)      // T728 单台 .env
		admin.POST("/device-secrets/export", h.exportDeviceSecrets)                  // T728 批量 zip（勾选白名单）
		admin.POST("/devices/:deviceId/secret-regenerate", h.regenerateDeviceSecret) // T728 重生成（旧值作废）
		// T706 厂商主体与 key 生命周期（运营管理员面）
		admin.POST("/vendors", h.createVendor)
		admin.GET("/vendors", h.listVendors)
		admin.POST("/vendors/:vendorId/keys", h.issueVendorKey)
		admin.GET("/vendors/:vendorId/keys", h.listVendorKeys)
		admin.POST("/vendor-keys/:keyId/revoke", h.revokeVendorKey)
	}
	return r
}

// jsonResp 统一响应体（命名避开 Ella 预置测试 handler_test.go 中的 apiResponse 定义）
// T464：错误响应的 Message 为用户面中文，技术文本只进日志；Trace 回传错误码 + 请求关联号。
type jsonResp struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    any         `json:"data"`
	Trace   *errorTrace `json:"trace,omitempty"`
}

func ok(c *gin.Context, data any) {
	c.JSON(http.StatusOK, jsonResp{Code: model.CodeOK, Message: "success", Data: data})
}

// fail 错误响应：Data 为该错误的结构化附带数据（多数为 nil），供前端取机器可读字段而非解析文案。
// Message 由错误码映射为中文短句，原始技术文本连同关联号写服务端日志（T464 双通道）。
func fail(c *gin.Context, appErr *model.AppError) {
	requestID := requestIDOf(c)
	logTechnical(c, appErr.Code, appErr.HTTPStatus, appErr.Message, requestID)
	c.JSON(appErr.HTTPStatus, jsonResp{
		Code:    appErr.Code,
		Message: model.UserText(appErr.Code),
		Data:    appErr.Data,
		Trace:   &errorTrace{ErrorCode: appErr.Code, RequestID: requestID},
	})
}

// operatorID 操作人：一律取网关注入的 X-User-Id（T261 身份单一来源）。
// 请求体中的 operatorId / calibratorId 字段保留仅为前端兼容，其值被忽略，
// 防止客户端伪造操作人身份。
func operatorID(c *gin.Context) string {
	return c.GetHeader(headerUserID)
}

// ─────────────────────────────────────────────────────────────
// 请求 DTO
// ─────────────────────────────────────────────────────────────

type registerRequest struct {
	DeviceID string `json:"deviceId"`
	Model    string `json:"model"`
}

// registerResponseDTO 注册响应体（T728）：设备 DTO + 仅本次新建那一次才出现的密钥明文。
// 密文（device_secret_enc）与解密逻辑都不出后端，前端能拿到的只有这一发一次性明文；
// 幂等命中既有行时该字段整体省略（omitempty），列表与详情 DTO（model.DeviceDTO）恒不含密钥。
type registerResponseDTO struct {
	model.DeviceDTO
	DeviceSecret string `json:"deviceSecret,omitempty"`
}

// bindRequest 绑定/换绑入参。ConfirmSwap=T299 确认换绑意图（技师在「该患者已绑定设备 xxx，是否换绑？」
// 弹窗确认后重试时置 true）；缺省 false，即患者已占用其它设备时按一患者一设备规则 409 拒绝。
type bindRequest struct {
	PatientID   string `json:"patientId"`
	OperatorID  string `json:"operatorId"` // T261: 保留字段兼容前端，值被忽略，操作人一律取 X-User-Id
	ConfirmSwap bool   `json:"confirmSwap"`
}

type unbindRequest struct {
	OperatorID string `json:"operatorId"` // T261: 保留字段兼容前端，值被忽略，操作人一律取 X-User-Id
}

type wifiRequest struct {
	Ssid string `json:"ssid"`
	// Cleared T448：true 表示「BLE 清除已完成」的留痕上报，与 ssid 回写互斥（此时 ssid 必须为空）
	Cleared bool `json:"cleared"`
}

// contactAreaRequest T508：PUT /devices/:deviceId/contact-area 的请求体。
//
// 指针只用来把「没给数」和「给了 0」分开报：省略键与显式 null 都解成 nil，两者一律 400。
// 本列没有回退成 NULL 的通路（PRD §7D.5 只有设置、没有清除），所以这里不允许「不表态」
// 被静默读成清空——那是整值覆盖路由最容易踩的形状。
type contactAreaRequest struct {
	ContactAreaCm2 *float64 `json:"contactAreaCm2"`
}

type installRequest struct {
	DeviceID     string `json:"deviceId"`
	PatientID    string `json:"patientId"`
	TechID       string `json:"techId"`
	Notes        string `json:"notes"`
	SignatureURL string `json:"signatureUrl"`
}

// installNotesMaxRunes 安装备注长度上限（T475，PM 2026-09-29 08:1x 甲案：维持 200）。
// 库列 install_records.notes 是无上限 TEXT（000001:127），裁定不动 schema ⇒ 上限只能在入口判。
// 前端 apps/tech-miniapp/src/pages/install/index.vue 的 maxlength=200 是产品现行为，
// 本常量与它同值，守住绕开小程序直打 API 的客户端。按 rune 计（中文一字算一），与 PG 字符口径一致 ——
// 先例 services/alert-service/internal/handler/public.go 的 maxProcessNote。
const installNotesMaxRunes = 200

// checkInstallNotes 安装备注 200 字符上限判定（T475 定判据，T476 接进另两条写入通路）。
// notes == "" 是「本条请求不送该列」，不判（可选字段语义归调用方的 nil 处理）。
//
// 为什么是函数而不是两处内联：install_records.notes 只有两个库写点
// （repo.go:477 INSERT / repo.go:585 UPDATE COALESCE），但入口有三个 handler ——
// PUT 由 T475 收口（其判定按当时口径写成了内联），POST 创建与 baseline 回填此前直接把这个
// 字符串递给同一个库写点，等于 PUT 的入口判定形同虚设。本卡按边界「不动 T475 已合入的实现」
// 不回填 PUT 那处，两处新通路共用这一份判定，常量同源（不会漂成两个上限）。
func checkInstallNotes(notes string) *model.AppError {
	if notes != "" && utf8.RuneCountInString(notes) > installNotesMaxRunes {
		return model.ErrInvalidParam("notes too long: max %d characters, got %d",
			installNotesMaxRunes, utf8.RuneCountInString(notes))
	}
	return nil
}

// installMetaRequest PUT /api/v1/install-records/:id 入参（T122）。
// notes / signatureUrl 均可选：空字符串不覆盖该列（对齐 repo.UpdateInstallMeta COALESCE 语义）。
// wifiStatus（T447 接通）：同样「空字符串 = 不送该列」。此前该键根本不在结构体里，
// 技师端 PUT 一直带着它却被 ShouldBindJSON 静默丢弃 —— 所以「已跳过/失败」两态从未落库。
// 非空时由 service 校验四值，未知取值回 400。
type installMetaRequest struct {
	Notes        string `json:"notes"`
	SignatureURL string `json:"signatureUrl"`
	WifiStatus   string `json:"wifiStatus"`
}

// installDetailDTO 单条安装记录响应体（T122 GET /:id）
//
// T418：补 patientName / techName / model 三列（GetInstall LEFT JOIN 带出）。
// 前两列契约 InstallRecordDetail 早就按「继承列表行」声明、此前只有列表 DTO 真回，
// 详情页靠前端兜底；model 是设计稿 安装记录.html:177「设备型号」行的数据源（T312 I-3）。
type installDetailDTO struct {
	InstallID     string    `json:"installId"`
	DeviceID      string    `json:"deviceId"`
	PatientID     string    `json:"patientId"`
	PatientName   *string   `json:"patientName"`
	TechID        string    `json:"techId"`
	TechName      *string   `json:"techName"`
	Model         *string   `json:"model"` // devices.model；设备行缺失为 null
	CalibrateTime string    `json:"calibrateTime"`
	BaselineID    *string   `json:"baselineId"`
	Notes         string    `json:"notes"`
	SignatureURL  string    `json:"signatureUrl"`
	WifiStatus    string    `json:"wifiStatus"`
	CreatedAt     string    `json:"createdAt"`
	OffsetValues  []float32 `json:"offsetValues"` // T248 9.1：20 点偏移值网格；未校准为 []
	CalibStatus   string    `json:"calibStatus"`  // T248 9.3：uncalibrated / normal / abnormal
}

type baselineRequest struct {
	InstallID    string    `json:"installId"` // 契约 saveBaseline：string
	OffsetValues []float32 `json:"offsetValues"`
	Notes        string    `json:"notes"`
	SignatureURL string    `json:"signatureUrl"`
	CalibratorID string    `json:"calibratorId"` // T261: 保留字段兼容前端，值被忽略，校准人一律取 X-User-Id
}

type reportRequest struct {
	Timestamp int64 `json:"timestamp"` // Unix 秒；0=服务器当前时刻
	FaultCode int   `json:"fault_code"`
}

// BindResponseDTO 绑定/换绑响应体（对齐前端 bindDevice 契约）
type BindResponseDTO struct {
	model.DeviceDTO
	Swapped bool `json:"swapped"` // true=本次关闭过既有绑定（设备级自动换绑 或 T299 患者级确认换绑）
	// PatientSwappedFrom T299 确认换绑时被解除绑定的原设备号；""=未发生患者级换绑
	PatientSwappedFrom string `json:"patientSwappedFrom,omitempty"`
}

// toBindResponse service.BindResult → 前端响应 DTO
func toBindResponse(r *service.BindResult) BindResponseDTO {
	return BindResponseDTO{
		DeviceDTO:          r.Device.ToDTO(),
		Swapped:            r.Rebound,
		PatientSwappedFrom: r.PatientSwappedFrom,
	}
}

// ─────────────────────────────────────────────────────────────
// 处理器
// ─────────────────────────────────────────────────────────────

// register 设备注册（契约 registerDevice；重复注册幂等返回既有记录）
func (h *Handler) register(c *gin.Context) {
	// T404：注册与同族七条同为写动作，身份门禁排在方法体最前 —— 先于 JSON 解析与仓储访问，
	// 于是「非法 body 的医护」也拿 403 而不是 400（否则 body 合法性变成身份探测面），
	// 且任意 deviceId 不再能被无归属身份幂等入库。
	if !h.assertDeviceWriteRole(c, "register a device") {
		return
	}
	var req registerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, model.ErrInvalidParam("invalid request body: %v", err))
		return
	}
	dev, _, secret, appErr := h.svc.RegisterWithOneTimeSecret(c.Request.Context(), req.DeviceID, req.Model)
	if appErr != nil {
		fail(c, appErr)
		return
	}
	// T728：明文只在本次新建那一发给出（service 保证幂等命中既有行时回空串——那一发本次生成的
	// 随机数根本没落库，回出去等于回一个与库里不同的密钥）。空串 ⇒ 字段整个不出现，
	// 前端据此决定弹不弹回显窗；要取已存在设备的密钥走 T728 下载端点（每次都留痕）。
	ok(c, registerResponseDTO{DeviceDTO: dev.ToDTO(), DeviceSecret: secret})
}

// getDevice 设备详情
func (h *Handler) getDevice(c *gin.Context) {
	// T378：归属判定排在读之前；受限身份下跨团队与查无合一律 403
	if !h.assertDeviceInScope(c, c.Param("deviceId")) {
		return
	}
	dev, appErr := h.svc.GetDevice(c.Request.Context(), c.Param("deviceId"))
	if appErr != nil {
		fail(c, appErr)
		return
	}
	ok(c, dev.ToDTO())
}

// listBindings 绑定历史（验收：历史可追溯）
func (h *Handler) listBindings(c *gin.Context) {
	// T378：绑定历史泄露「该设备曾绑过哪些患者号」，同属设备详情面，门禁一致
	if !h.assertDeviceInScope(c, c.Param("deviceId")) {
		return
	}
	bindings, appErr := h.svc.ListBindings(c.Request.Context(), c.Param("deviceId"))
	if appErr != nil {
		fail(c, appErr)
		return
	}
	list := make([]model.BindingDTO, 0, len(bindings))
	for i := range bindings {
		list = append(list, bindings[i].ToDTO())
	}
	ok(c, gin.H{"list": list})
}

// getDeviceBaseline 设备当前生效基线只读（T407）。
//
// 存在的理由：daily_wear_stats.avg_pressure 取的是**校准前**的 20 点原值，而 /records、
// /realtime 每帧回的都是 calibration.Apply **减过偏移后**的值 —— 调用方拿不到那 20 个偏移
// 就无法把读接口回的值还原回聚合式吃的值（Ella T366 验收附带发现 1）。本端点回的就是
// calibration 实际减的那一条（规矩 A：该设备 baseline_id 最新）。本端点出口统一换算为 N，
// 与 /records 同量纲，可直接相加反推；存储与安装详情仍保留原始 mN。
//
// 设备存在却从未校准：200 + calibrated=false + offsetValues 空数组（与 install 详情
// 「未校准为 []」同形），不是 404 —— 404 留给设备不存在。
func (h *Handler) getDeviceBaseline(c *gin.Context) {
	deviceID := c.Param("deviceId")
	// T378 读侧口径：基线偏移属于设备详情面，医护仅本团队可读
	if !h.assertDeviceInScope(c, deviceID) {
		return
	}
	bl, appErr := h.svc.DeviceBaseline(c.Request.Context(), deviceID)
	if appErr != nil {
		fail(c, appErr)
		return
	}
	offsets := []float32{}
	if bl != nil {
		offsets = make([]float32, len(bl.OffsetValues))
		for i, v := range bl.OffsetValues {
			offsets[i] = float32(units.MnToN(float64(v)))
		}
	}
	data := gin.H{
		"deviceId":     deviceID,
		"calibrated":   bl != nil,
		"offsetValues": offsets,
	}
	if bl != nil {
		data["baselineId"] = strconv.FormatInt(bl.BaselineID, 10)
		data["installId"] = strconv.FormatInt(bl.InstallID, 10)
		data["calibratorId"] = bl.CalibratorID
		data["createdAt"] = bl.CreatedAt
	}
	ok(c, data)
}

// bind 绑定（契约 bindDevice → ApiResponse<BindResponseDTO>；同设备已被他患者绑定 → 自动换绑；
// 目标患者已持有其它生效设备：未带 confirmSwap → 409/20409 且 data 带占用设备号；
// 带 confirmSwap=true → 同事务先解旧设备再绑本机，T299 一患者一设备）
func (h *Handler) bind(c *gin.Context) {
	// T387：绑定属技师/管理员动作，医护一律 403（判定先于解析与仓储访问 ⇒ 零写）
	if !h.assertDeviceWriteRole(c, "bind a device") {
		return
	}
	var req bindRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, model.ErrInvalidParam("invalid request body: %v", err))
		return
	}
	result, appErr := h.svc.Bind(c.Request.Context(), c.Param("deviceId"), req.PatientID, operatorID(c), req.ConfirmSwap)
	if appErr != nil {
		fail(c, appErr)
		return
	}
	ok(c, toBindResponse(result))
}

// rebind 换绑（旧绑定写 unbind_at+reason=rebind+operator，历史可追溯）
func (h *Handler) rebind(c *gin.Context) {
	if !h.assertDeviceWriteRole(c, "rebind a device") { // T387
		return
	}
	var req bindRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, model.ErrInvalidParam("invalid request body: %v", err))
		return
	}
	result, appErr := h.svc.Rebind(c.Request.Context(), c.Param("deviceId"), req.PatientID, operatorID(c), req.ConfirmSwap)
	if appErr != nil {
		fail(c, appErr)
		return
	}
	ok(c, toBindResponse(result))
}

// unbind 解绑（幂等）
func (h *Handler) unbind(c *gin.Context) {
	if !h.assertDeviceWriteRole(c, "unbind a device") { // T387
		return
	}
	var req unbindRequest
	// body 可空（幂等解绑可无 body）
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, model.ErrInvalidParam("invalid request body: %v", err))
			return
		}
	}
	_, appErr := h.svc.Unbind(c.Request.Context(), c.Param("deviceId"), operatorID(c))
	if appErr != nil {
		fail(c, appErr)
		return
	}
	ok(c, nil)
}

// setWifi 配网状态：devices.wifi_ssid 维护（架构 §2.3）；
// T448 起同一路由还接「清除已完成」的留痕上报（body 只带 cleared=true，只写审计）。
func (h *Handler) setWifi(c *gin.Context) {
	// T387：配网回写与绑定同类（技师安装流程内动作），患者端调用方见卡内登记 ——
	// 该路由自 T260 起就在 staffOnlyPatterns 里，患者令牌在网关已 403，服务层口径与之相符。
	if !h.assertDeviceWriteRole(c, "configure device wifi") {
		return
	}
	var req wifiRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, model.ErrInvalidParam("invalid request body: %v", err))
		return
	}
	// T448：cleared=true 走留痕支 —— 只写 audit_logs， ssid 回写的那两列一律不碰。
	if req.Cleared {
		if req.Ssid != "" {
			fail(c, model.ErrInvalidParam("ssid and cleared are mutually exclusive"))
			return
		}
		if appErr := h.svc.ReportWifiCleared(c.Request.Context(), c.Param("deviceId"),
			operatorID(c), c.GetHeader(headerRole), c.ClientIP()); appErr != nil {
			fail(c, appErr)
			return
		}
		ok(c, nil)
		return
	}
	if appErr := h.svc.SetWifiSSID(c.Request.Context(), c.Param("deviceId"), req.Ssid); appErr != nil {
		fail(c, appErr)
		return
	}
	ok(c, nil)
}

// setContactArea T508：设备有效受压面积配置（devices.contact_area_cm2）。
// 整值覆盖，一次写一个设备；变更后下一次实时读数即生效（PRD §7D.5），无需等设备上报。
func (h *Handler) setContactArea(c *gin.Context) {
	// 判定排在方法体最前，先于 JSON 解析与任何仓储访问（同族其余八条写端点一致）。
	if !h.assertDeviceWriteRole(c, "configure device contact area") {
		return
	}
	var req contactAreaRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, model.ErrInvalidParam("invalid request body: %v", err))
		return
	}
	if req.ContactAreaCm2 == nil {
		fail(c, model.ErrInvalidParam("contactAreaCm2 is required"))
		return
	}
	if appErr := h.svc.SetContactArea(c.Request.Context(), c.Param("deviceId"), *req.ContactAreaCm2); appErr != nil {
		fail(c, appErr)
		return
	}
	ok(c, nil)
}

// provisionKey 配网密钥派生（T067，硬件清单 §2.1 HKDF-SHA256 16B→32hex）。
// T091：端点已迁入 gateway JWT 组（JWT + RBAC + per-user 限流）；
// 操作人取网关注入的 X-User-Id（§5.2 内部信任链），用于审计日志与重发间隔。
// T193：放开患者领卡，但限「本人已绑定设备」——归属校验在派生之前（越权请求不得
// 占用该设备的重发间隔窗口）。未注册 device → 20404；同设备重发间隔内 → 20429。
func (h *Handler) provisionKey(c *gin.Context) {
	if appErr := h.requireDeviceBoundToCaller(c); appErr != nil {
		fail(c, appErr)
		return
	}
	keyHex, appErr := h.svc.GetProvisionKey(c.Request.Context(), c.Param("deviceId"), c.GetHeader(headerUserID))
	if appErr != nil {
		fail(c, appErr)
		return
	}
	ok(c, gin.H{"provision_key_hex": keyHex, "expires_in_sec": service.ProvisionKeyExpiresInSec})
}

// requireDeviceBoundToCaller T193 配网密钥归属校验：放行返回 nil，否则已写出失败响应。
//
// 口径与 gateway rbac.go 的 provisionKeyRoles 白名单对齐（纵深防御，兜住绕过网关的直连）：
//   - ROLE_ADMIN / technician：不限设备（T089 安装时序里技师要为未绑定/他人换绑设备领卡）
//   - patient：必须命中 devices.patient_id == 调用者 X-User-Id
//   - 其余（含 X-Role 缺失或未知角色）：一律 403，fail-closed
//
// 事实源取 devices.patient_id：Bind/Rebind/Unbind 与 device_bindings active 行同事务维护
// （000002 注释即称其为"当前绑定冗余"列），且 data-service 反查患者当前设备用的也是这一列。
// 未绑定（patient_id IS NULL）对患者一律 403：本人设备尚未绑定属流程未完成，不该发钥匙。
func (h *Handler) requireDeviceBoundToCaller(c *gin.Context) *model.AppError {
	role := c.GetHeader(headerRole)
	if role == roleAdmin || role == roleTech {
		return nil // 技师安装/运维兜底：不限设备
	}
	if role != rolePatient {
		return model.ErrForbidden("role %q may not claim provision key", role)
	}
	uid := c.GetHeader(headerUserID)
	if uid == "" {
		return model.ErrForbidden("missing caller identity")
	}
	dev, appErr := h.svc.GetDevice(c.Request.Context(), c.Param("deviceId"))
	if appErr != nil {
		return appErr // 未注册 → 20404（沿用既有错误码契约）
	}
	if dev.PatientID == nil || *dev.PatientID != uid {
		return model.ErrForbidden("device %q is not bound to caller", c.Param("deviceId"))
	}
	return nil
}

// createInstall 新建安装记录（技师安装流程 bind → matrix → save-baseline → complete）
func (h *Handler) createInstall(c *gin.Context) {
	if !h.assertDeviceWriteRole(c, "create an install record") { // T387
		return
	}
	var req installRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, model.ErrInvalidParam("invalid request body: %v", err))
		return
	}
	// T476：这条通路此前把 req.Notes 原样递给 svc.CreateInstall，直落 repo.go:477 的 INSERT ——
	// PUT 上的 T475 判定管不到它，200 上限等于只对一条通路成立。判定排在写库之前。
	if appErr := checkInstallNotes(req.Notes); appErr != nil {
		fail(c, appErr)
		return
	}
	in := &service.CreateInstallRequest{
		DeviceID:  req.DeviceID,
		PatientID: req.PatientID,
		TechID:    req.TechID,
	}
	if req.Notes != "" {
		in.Notes = &req.Notes
	}
	if req.SignatureURL != "" {
		in.SignatureURL = &req.SignatureURL
	}
	rec, appErr := h.svc.CreateInstall(c.Request.Context(), in)
	if appErr != nil {
		fail(c, appErr)
		return
	}
	// T485：核心业务数据的写操作须在审计面留痕；留痕失败只记日志，不反转这条已经落库的新建。
	h.auditInstallRecord(c, rec.InstallID, installAuditDescCreate, nil)
	ok(c, gin.H{"installId": strconv.FormatInt(rec.InstallID, 10)})
}

// getInstall GET /api/v1/install-records/:id —— 单条安装记录详情（T122）
func (h *Handler) getInstall(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		fail(c, model.ErrInvalidParam("invalid install id %q", c.Param("id")))
		return
	}
	// T378：安装记录带技师备注与签名图链接，跨团队读与查无合一律 403
	if !h.assertInstallInScope(c, id) {
		return
	}
	rec, appErr := h.svc.GetInstall(c.Request.Context(), id)
	if appErr != nil {
		fail(c, appErr)
		return
	}
	ok(c, toInstallDetailDTO(rec))
}

// updateInstallMeta PUT /api/v1/install-records/:id —— 回填 notes / signatureUrl（T122）/ wifiStatus（T447）。
// 空字符串字段不覆盖（repo COALESCE 语义），与 saveBaseline 回填行为一致。
func (h *Handler) updateInstallMeta(c *gin.Context) {
	// T387：网关在 T190 已把本路由收口为技师+管理员，服务层此前零判定（直连即绕过网关），
	// 这里补的是同一口径的缺口，不是二次收紧。
	if !h.assertDeviceWriteRole(c, "update an install record") {
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		fail(c, model.ErrInvalidParam("invalid install id %q", c.Param("id")))
		return
	}
	var req installMetaRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, model.ErrInvalidParam("invalid request body: %v", err))
		return
	}
	// T475：备注按字符数校验排在写库之前 —— 库列无上限，超长的值一旦落库，
	// 前端 maxlength=200 的现行为就被直打 API 的客户端绕过去了。
	if req.Notes != "" && utf8.RuneCountInString(req.Notes) > installNotesMaxRunes {
		fail(c, model.ErrInvalidParam("notes too long: max %d characters, got %d",
			installNotesMaxRunes, utf8.RuneCountInString(req.Notes)))
		return
	}
	var notes, sigURL, wifiStatus *string
	if req.Notes != "" {
		notes = &req.Notes
	}
	if req.SignatureURL != "" {
		sigURL = &req.SignatureURL
	}
	if req.WifiStatus != "" {
		wifiStatus = &req.WifiStatus
	}
	if appErr := h.svc.UpdateInstallMeta(c.Request.Context(), id, notes, sigURL, wifiStatus); appErr != nil {
		fail(c, appErr)
		return
	}
	// T485：回填成功后留痕，detail 带本次实际提交的列名（全空请求也留一行，形状同 user-service
	// 的表驱动埋点：成功即留痕）。留痕失败只记日志，不反转这条已经落库的更新。
	h.auditInstallRecord(c, id, installAuditDescUpdate, changedInstallMetaColumns(notes, sigURL, wifiStatus))
	ok(c, nil)
}

// calibOffsetAnomalyN 校准偏移越界阈值（单位 N）。PRD §7D.12 口径为「可配置占位值、待按 mN/÷1000 量级重定」
// ⇒ 不硬编码，走 CALIB_OFFSET_ANOMALY_N；存储的 offset_values 为 mN（T733 方案A），N 与 mN 的比较
// 统一由 model.CalibStatus 经 units 归一，本阈值保持 N 语义；
// 显式置 0 关闭越界判定（只区分已/未校准）。后台可视化调参入口归 T257 的 12.4。
func calibOffsetAnomalyN() float32 {
	if v := os.Getenv("CALIB_OFFSET_ANOMALY_N"); v != "" {
		f, err := strconv.ParseFloat(v, 32)
		if err == nil && f >= 0 {
			return float32(f)
		}
	}
	return 2.8
}

// offsetsOrEmpty 未校准（nil）序列化为 []，避免前端网格判 null
func offsetsOrEmpty(offsets []float32) []float32 {
	if offsets == nil {
		return []float32{}
	}
	return offsets
}

// toInstallDetailDTO model.InstallRecord → 单条详情响应 DTO
func toInstallDetailDTO(r *model.InstallRecord) installDetailDTO {
	dto := installDetailDTO{
		InstallID:     strconv.FormatInt(r.InstallID, 10),
		DeviceID:      r.DeviceID,
		PatientID:     r.PatientID,
		PatientName:   r.PatientName,
		TechID:        r.TechID,
		TechName:      r.TechName,
		Model:         r.DeviceModel,
		CalibrateTime: r.CalibrateTime.UTC().Format("2006-01-02T15:04:05Z07:00"),
		Notes:         strOrEmpty(r.Notes),
		SignatureURL:  strOrEmpty(r.SignatureURL),
		WifiStatus:    r.WifiStatus,
		CreatedAt:     r.CreatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
		OffsetValues:  offsetsOrEmpty(r.OffsetValues),
		CalibStatus:   model.CalibStatus(r.BaselineID, r.OffsetValues, calibOffsetAnomalyN()),
	}
	if r.BaselineID != nil {
		s := strconv.FormatInt(*r.BaselineID, 10)
		dto.BaselineID = &s
	}
	return dto
}

// saveBaseline 校准基线落库（契约 saveBaseline → ApiResponse<null>）
func (h *Handler) saveBaseline(c *gin.Context) {
	if !h.assertDeviceWriteRole(c, "save a calibration baseline") { // T387
		return
	}
	var req baselineRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, model.ErrInvalidParam("invalid request body: %v", err))
		return
	}
	installID, err := strconv.ParseInt(req.InstallID, 10, 64)
	if err != nil || installID <= 0 {
		fail(c, model.ErrInvalidParam("invalid installId %q", req.InstallID))
		return
	}
	// T476：req.Notes 不进 baselines，而是在本方法尾部回填进 install_records（下面那段），
	// 走的是和 PUT 同一个库写点，却绕开了 PUT 的入口判定。
	// 判定必须排在 SaveBaseline 之前：基线行与备注回填是同一请求里的两笔写，
	// 只拒备注会把这次校准留下「基线已落、备注被丢」的半条结果。
	if appErr := checkInstallNotes(req.Notes); appErr != nil {
		fail(c, appErr)
		return
	}
	calibrator := operatorID(c)
	baselineID, appErr := h.svc.SaveBaseline(c.Request.Context(), installID, req.OffsetValues, calibrator)
	if appErr != nil {
		fail(c, appErr)
		return
	}
	// notes/signatureUrl 回填安装记录（基线之外的一次性元数据）
	var notes, sigURL *string
	if req.Notes != "" {
		notes = &req.Notes
	}
	if req.SignatureURL != "" {
		sigURL = &req.SignatureURL
	}
	if notes != nil || sigURL != nil {
		// wifiStatus 传 nil：baselineRequest 根本没有该键，saveBaseline 不参与配网状态（T447 只放开 PUT 通路）
		if err := h.svc.UpdateInstallMeta(c.Request.Context(), installID, notes, sigURL, nil); err != nil {
			fail(c, err)
			return
		}
	}
	ok(c, gin.H{"baselineId": strconv.FormatInt(baselineID, 10)})
}

// report 上报/补传状态校正（internal：data-service 联动或运维手工；不经网关）
func (h *Handler) report(c *gin.Context) {
	var req reportRequest
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, model.ErrInvalidParam("invalid request body: %v", err))
			return
		}
	}
	var ts time.Time // 零值 → service 用服务器当前时刻
	if req.Timestamp > 0 {
		ts = time.Unix(req.Timestamp, 0)
	}
	if appErr := h.svc.Touch(c.Request.Context(), c.Param("deviceId"), ts, req.FaultCode); appErr != nil {
		fail(c, appErr)
		return
	}
	ok(c, nil)
}
