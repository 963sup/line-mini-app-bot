---
name: security-review
description: 以防禦性拒絕案例審查 Authentication、Authorization、資源所有權及租戶隔離。
---

## 任務與範圍

依 docs/architecture/identity.md 與 docs/standards/security.md 畫出憑證、主體、租戶、資源及信任邊界；從入口追到資料存取。

## 執行

以 Repository 寫入建立匿名、過期身分、合法成員、異組織及撤權角色矩陣。用合成身分與既有測試檢查最小權限、錯誤回應、敏感欄位及日誌遮蔽。

## 證據與停止條件

逐格記錄預期決策、實際結果與拒絕前後資料；HTTP 入口另記錄狀態碼。必要控制都有允許與拒絕證據才通過。缺少測試身分或 emulator 時標出靜態控制位置及未驗格，輸出遮蔽識別資料。
