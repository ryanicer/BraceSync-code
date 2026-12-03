# CI 基线复现（一次性触发文件，勿合并）

本文件仅用于在 **main 基线代码**（origin/main 79f8ae7，data-service 与当前 main 逐字节一致）上
触发一次 CI-Go，复现 `TestIT_HistoryBuckets_CSTAlignedAndZeroKept` 的日期窗失败
（`timestamp outside existing partitions`，data-service 集成用例，与任何业务改动无关）。

触发方的整改 PR #463（fix-miniapp-privacy-compliance）不含任何 data-service / scripts-db 改动，
失败归因为基线时间炸弹：`integration_test.go` 的 ensurePartitions 只预建「当前 UTC 月 + 未来 2 月」，
而用例锚点取「东八区今天 − 2 天」，在每月 1–3 日（CST）锚点落入上一 UTC 月、分区缺席 ⇒ 20402。

取证完成后本 PR 关闭、分支删除，不进入 main。
