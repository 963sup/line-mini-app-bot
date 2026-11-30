# 狀態轉換模型

Team 的業務狀態由 Team 擁有。聊天室離線是外部連線狀態，上層撤權使資格判定失效，畫面載入則只存在於客戶端；三者都不等於 Team 終止。查詢可以在同一狀態回傳不同可見結果。

各資源的轉換依[狀態轉換契約](../standards/architecture.md#狀態轉換契約)描述，驗收依[狀態轉換案例](../standards/testing.md#狀態轉換案例)。

## 探索可見性（提案）

個人檔案和儲存庫分別保存私人或對已登入者開放的可見性。新增資源或缺少設定時預設私人。舊 `discoverable` 只保留原有摘要語意，需明確同意後才能開放唯讀總覽。

開放或撤回時，來源領域在寫入交易內核對操作者、預期版本及資源狀態。有效變更遞增版本。拒絕與版本衝突保留原狀態。停用或撤回後，驗收須涵蓋搜尋、續頁、主題清單與直接連結。 [授權設計](authorization.md) · [事件模型](event_model.md)

## 出勤補正審核

補正清單及審核詳情回傳目前查詢身分可執行的操作。本人清單的待審與過期申請可撤回。審核者可核准待審申請，也可駁回待審或過期申請。畫面依 `canApprove`、`canReject`、`canCancel` 顯示操作；送出後仍在交易內核對資格與最新資料。

[補正契約](../../api/contract/attendance/corrections.yaml) · [審核契約](../../api/contract/attendance/approvals.yaml)

## 專案引用結果核對

`GET /api/v1/owners/{ownerType}/{ownerId}/projects/{id}/reference-state` 供已登入的專案建立者核對目前引用狀態。後端核驗 Project owner 範圍與建立者，再於交易內重查 owner、Project 及目標引用，不讀取來源內容，因此來源權限失效時仍可核對。

輸入為 `desiredPresent` 與互斥的兩種識別：`itemId`，或完整來源組合 `sourceRepositoryId`、`sourceType`、`sourceId`（子物件另帶 `parentObjectId`）。混用、缺漏或格式無效回傳 `invalid_input`；非建立者拒絕存取。回傳 `present` 與 `matches`，只代表讀取當下狀態，不是原寫入的成功收據，也不保證後續未被其他操作改變。

這是唯讀操作，不新增業務事件、不寫入資料；回應禁止快取。前端在符合預期後解除待確認狀態並重新讀取專案，不再逐頁掃描引用推斷原操作結果。未符合或查詢失敗時保留原請求供重試。

契約見 [references.yaml](../../api/contract/project/references.yaml)，核心見 [references.go](../../backend/internal/business/project/domain/entity/references.go)。既有引用授權、HTTP 與前端流程檢查涵蓋此路徑；真實 Firestore 交易與 LINE 裝置驗收仍需另行執行。

## 摘要重送與訊息收回

- 模型呼叫完成但結果尚未保存時若程序中斷，可能重新呼叫模型；不宣稱模型費用 exactly-once。不同摘要指令是不同工作，第一版沒有跨請求快取或頻率限制。

- 收到收回事件時覆寫為不含原文的 tombstone（保留48小時防止延遲原訊息恢復），清除實際採用該來源的結果。新結果保存時核對每則來源的編輯版本、撤回與到期狀態；推送前若群組版本變動，重查實際來源。舊結果缺版本資料時沿用群組版本檢查。群組世代變更仍使舊工作失效。 現行入口不接受「關閉摘要／開啟摘要」，也不會因這兩個指令切換版本或建立清理工作。worker 保留處理既有 purge 工作的相容分支；該分支清理較舊 Epoch 的訊息與工作子集合，不假設刪除父文件可連帶刪除。 發送前重查版本；已開始的外部 Push、已送出的 LINE 訊息或已提交給模型的請求無法藉由後續收回撤銷。

[摘要工作](../../backend/internal/business/summary/application/summarization/summary.go) · [資料保存](../../backend/internal/business/summary/adapter/firestore/summary.go)

## 里程碑更新與進度計算

| 項目                    | 規則                                                                                        |
| ----------------------- | ------------------------------------------------------------------------------------------- |
| Actor／Resource／Action | Session／Bearer 核驗本人；同一啟用儲存庫中的 Milestone；列出、建立、詳情與更新              |
| Context／Authority      | 核驗當下庫權；建立者才能編輯                                                                |
| Policy／Decision        | 標題 1–120 字元、描述最多 8000 字元；可選 YYYY-MM-DD 曆日                                   |
| Result                  | 回傳內容、版本與更新時間；無事項時顯示「尚無事項」                                          |
| 重送／併發              | 建立鍵同內容回同一 ID，異內容回 409；更新檢查 expectedVersion，衝突回 409；無變化不增加版本 |
| Event／Audit            | 保存建立者與時間、更新操作者／版本／時間；無外部通知                                        |

- 進度由當前來源事項計算，不複製事項狀態；查詢成本隨資料量增長，不自行加入計數器或排程。

[里程碑契約](../../api/contract/repository/milestones.yaml)
