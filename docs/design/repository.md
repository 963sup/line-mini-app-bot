# 儲存庫

Repository 擁有工作庫身分、Owner、啟用狀態、聊天室綁定及庫內空間。Issue、Discussion 等領域在庫的範圍內管理各自資源。

## 操作與責任邊界

建立工作庫須執行明確的建立操作並核對管理資格。群組事件保存聊天室觀察，連結由獨立操作提交。探索摘要、讀取詳情及內容寫入各有資格判定。

[領域規則](#領域規則) · [聊天室連結授權](authorization.md#聊天室連結授權) · [探索摘要](explore.md)

## 契約與驗證入口

[HTTP 契約](../../api/contract/repository/repositories.yaml) · [實作與測試](../../backend/internal/business/repository/adapter/firestore/)

## 領域規則

成員可讀取所屬儲存庫的事項狀態、討論、里程碑與相容專案數。此數量只計入以該庫為初始來源（`defaultRepositoryId`）的專案；後來才連結此庫的跨庫專案不計入。Project 由個人或組織擁有，這項統計不表示 Repository 擁有 Project。

只有明確的建庫指令會建立 Repository，並依已驗證的管理資格設定指定的 User 或 Organization 為 Owner。LINE 群組事件只提供聊天室觀察；資源與聊天室的連結由獨立的綁定操作提交。[資源關係](resource_model.md#資源關係圖) · [建庫與綁定交易](../../backend/internal/business/repository/adapter/firestore/governance.go)

### 地址

地址是 Repository 擁有的可選 Value Object，由 ISO 兩碼國家代碼、郵遞區號及地址行組成。成員僅能修改當下有權存取且仍啟用的儲存庫；寫入須帶目前版本，Firestore 交易再次核對儲存庫身分、擁有者、狀態與版本，過期寫入回 409 且不改變資料。OpenAPI 是傳輸契約，Go 是驗證與狀態轉移的權威，前端只使用產生的 API client 編輯及呈現。

### Wiki 頁面與修訂

頁面、修訂及併發規則見 [Wiki 設計](wiki.md)。

### 洞察統計的讀取範圍

| 項目                    | 規則                                                                |
| ----------------------- | ------------------------------------------------------------------- |
| Actor／Resource／Action | Session／Bearer 核驗本人，讀取所屬儲存庫的完整統計                  |
| Context／Authority      | 啟用儲存庫及其 Owner 範圍資格；只可讀取有權範圍                     |
| Policy／Decision        | 統計完整集合，不以單頁筆數作總數；沿用各功能自己的狀態              |
| Result                  | 真實數量與觀察時間；讀取失敗顯示錯誤，不偽裝為 0 或沿用過期成功數字 |
| 併發／一致性            | 即時查詢，無快取或背景工作；不提供跨請求統計快照保證                |
| Event／Audit            | 唯讀，不建立額外寫入或外部通知                                      |

[統計查詢](../../backend/internal/business/repository/adapter/firestore/statistics.go)

[Repository 實作](../../backend/internal/business/repository/)

探索相關的狀態轉換與事件見 [Explore 可見性提案](explore.md#探索可見性提案)及[主題與可見性異動提案](explore.md#探索可見性與主題異動提案)。
