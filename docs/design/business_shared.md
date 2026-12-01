# 業務共用模組

`backend/internal/business/internal` 提供治理 HTTP 轉譯與整合測試資料。共用程式的責任限於入口與測試支援。業務政策、錯誤語意及正式資料寫入由對應領域掌管。[架構邊界](../architecture/boundaries.md)

## 治理 HTTP

Enterprise、Organization、Membership 與 Team 的 HTTP adapter 使用 `governancehttp` 共用入口。入口呼叫注入的驗證器並檢查服務設定，再執行呼叫者提供的操作。它將領域錯誤轉為 HTTP 回應，並提供限制本文大小、拒絕未知欄位的 JSON 解碼。操作授權、狀態轉換及交易仍由各用例決定。[HTTP 共用實作](../../backend/internal/business/internal/adapter/governancehttp/response.go) · [治理授權](authorization.md#資源治理)

## 測試資料

`testfixture` 準備組織、Owner 與成員資格資料，供整合測試建立與切換資格情境。測試可用它直接建立所需資料。正式程式透過對應領域的用例操作，架構測試禁止正式程式匯入這個套件。[測試資料實作](../../backend/internal/business/internal/testfixture/organization_membership.go) · [依賴與寫入邊界測試](../../backend/tests/architecture/dependency_test.go) · [資格資料模型](data_model.md#資格與聊天室文件)
