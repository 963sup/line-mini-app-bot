# 成員資格

Membership 保存資源範圍內的成員資格與邀請。各領域依當前資格執行自己的授權政策。

## 操作與責任邊界

組織成員可以退出，Owner 可依治理規則移除他人。現任 Owner 須先移轉所有權。資格異動與邀請重送依治理規則核對有效資格及版本。

[領域規則](#領域規則) · [邀請與重送](authorization.md#組織邀請的接受與重送) · [資格文件](data_model.md#資格與聊天室文件)

## 契約與驗證入口

[HTTP 契約](../../api/contract/organization/membership.yaml) · [實作與測試](../../backend/internal/business/membership/adapter/firestore/)

## 領域規則

組織頁預設開啟成員分頁，另有團隊與管理分頁。首版成員名單只對當前成員開放，使用組織範圍內的成員代碼供辨識。使用者可分享自己的代碼供 Owner 核對；原始 LINE 使用者 ID 不回傳。一般成員可退出，Owner 可移除他人，現任 Owner 必須先移轉才能退出。

現行 HTTP 契約為 `GET /api/v1/organizations/{organizationId}/members`、`DELETE /api/v1/organizations/{organizationId}/membership`（本人退出）及 `DELETE /api/v1/organizations/{organizationId}/members/{memberId}`（Owner 移除）。兩個異動都要求 `Idempotency-Key`。交易中重新讀取組織、Owner 狀態與成員資格，原子更新 `memberships` 中的關係、記錄最近退出時間並保存稽核與重送收據。最近退出時間阻擋之前簽發、尚未兌換的邀請重新開權。退出後重載組織選單，移除後重載名單。

[Membership 實作](../../backend/internal/business/membership/)
