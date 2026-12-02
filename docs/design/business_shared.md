# 業務共用模組

## 目標、需求與範圍

- **Objective**。集中治理 HTTP 轉譯及整合測試資料準備。
- **Requirements**。共用解碼、驗證入口與回應，並提供可重用的組織資格測試資料。

### Bounded Context — 單一界限上下文

| 責任面向 | 本領域的界定                                          |
| -------- | ----------------------------------------------------- |
| 業務目的 | 集中治理 HTTP 轉譯及整合測試資料準備。                |
| 責任分界 | 正式共用程式限於 HTTP 邊界。測試資料由 fixture 建立。 |

用例流程：治理 HTTP 操作。

```mermaid
flowchart TD
  input["傳輸請求與已注入的操作"] --> decision{"身分驗證與請求解碼成功？"}
  decision -->|是| accept["呼叫領域操作並將結果轉成 HTTP 回應"]
  decision -->|否| reject["回傳驗證或輸入錯誤"]
```

`backend/internal/business/internal` 提供治理 HTTP 轉譯與整合測試資料。共用程式的責任限於入口與測試支援。業務政策、錯誤語意及正式資料寫入由對應領域掌管。[架構邊界](../architecture/boundaries.md)

## 主體、資源與所有權

### Ubiquitous Language — 通用語言

| 領域用語     | 在本頁的意思                           |
| ------------ | -------------------------------------- |
| HTTP 轉譯    | 將請求或結果轉為傳輸格式               |
| fixture      | 測試前建立的業務資料                   |
| 治理 adapter | 將傳輸請求交給治理用例的入口           |
| 領域錯誤     | 由業務用例定義並交由 HTTP 層映射的結果 |

- **Actor**。治理 HTTP handler 及業務整合測試。
- **Resource**。HTTP 請求與回應，以及測試專用的組織、Owner 和成員資料。

## 操作、流程與授權

- **Behavior**。呼叫注入操作並轉譯結果，fixture 依案例建立或切換資格。
- **Workflow**。正式 handler 經共用入口執行用例。整合測試先準備資料再執行。
- **Authorization**。HTTP 入口經注入驗證器取得身分，操作資格由領域判定。

## 業務規則、狀態與例外

- **Business Rules**。共用解碼限制本文大小並拒絕未知欄位。
- **State**。共用 HTTP 程式只處理請求期間的結果。fixture 建立測試指定的狀態。
- **Lifecycle**。請求完成即回應，測試資料歸測試環境及案例管理。
- **Exception**。驗證失敗由驗證器處理。領域錯誤依共用映射回應。

## 資料、事件與一致性

- **Data**。治理轉譯省略資料保存，fixture 可直接操作測試資料。
- **Event**。本模組沒有獨立業務事件，呼叫用例提交後的事件依其領域規則。
- **Consistency**。正式交易與冪等由用例保證。fixture 的直接寫入只用於準備案例。

## 介面、依賴與時序

- **Interface**。治理 HTTP helper 與整合測試資料套件，實際入口見清冊。
- **Sequence**。HTTP 驗證身分 → 檢查設定 → 呼叫操作 → 映射回應。測試先準備 fixture 再執行用例。

### Context Mapping — 上下文映射

箭頭由資料或決策的提供方指向使用方。

```mermaid
flowchart LR
  n0["共用 HTTP 工具"]
  n1["治理 adapter"]
  n2["fixture"]
  n3["治理測試"]
  n0 -->|"請求與回應轉譯"| n1
  n2 -->|"組織、Owner 與成員測試資料"| n3
```

| 提供方         | 使用方       | 交換的資料或決策           |
| -------------- | ------------ | -------------------------- |
| 共用 HTTP 工具 | 治理 adapter | 請求與回應轉譯             |
| fixture        | 治理測試     | 組織、Owner 與成員測試資料 |

[領域實作](../../backend/internal/business/internal/)

### 治理 HTTP

Enterprise、Organization、Membership 與 Team 的 HTTP adapter 使用 `governancehttp` 共用入口。入口呼叫注入的驗證器並檢查服務設定，再執行呼叫者提供的操作。它將領域錯誤轉為 HTTP 回應，並提供限制本文大小、拒絕未知欄位的 JSON 解碼。操作授權、狀態轉換及交易仍由各用例決定。[HTTP 共用實作](../../backend/internal/business/internal/adapter/governancehttp/response.go) · [治理授權](authorization.md#資源治理)

### 操作與呼叫端清冊

這些領域的治理 HTTP handler 使用共用轉譯。從各能力的 `operations[].adapter` 追到領域 handler，再查 `consumers` 得知前端呼叫端。此模組本身沒有獨立的操作或 LINE 分派項目。

相關能力鍵為 `enterprise`、`organization`、`membership`、`team`。[契約清冊](../../api/contract/capabilities.json)

## 驗收案例與待決事項

以架構測試核對依賴與寫入所有權，再用治理 HTTP 測試核對回應。[架構依賴測試](../../backend/tests/architecture/dependency_test.go) · [治理 HTTP 回應測試](../../backend/internal/business/enterprise/internal/adapter/http/responses_test.go)

### 測試資料

`testfixture` 準備組織、Owner 與成員資格資料，供整合測試建立與切換資格情境。測試可用它直接建立所需資料。正式程式透過對應領域的用例操作，架構測試禁止正式程式匯入這個套件。[測試資料實作](../../backend/internal/business/internal/testfixture/organization_membership.go) · [依賴與寫入邊界測試](../../backend/tests/architecture/dependency_test.go) · [資格資料模型](data_model.md#資格與聊天室文件)

### 規則驗收對照

| 情境               | 預期結果                                               | 證據或完成條件                                                                                                                                        |
| ------------------ | ------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------- |
| 正式程式與 fixture | 正式依賴不可指向測試 fixture，資料寫入維持領域所有權。 | [測試原始碼](../../backend/tests/architecture/dependency_test.go)中的 `TestDependencyBoundaries`                                                      |
| 治理 HTTP 回應     | 企業業務錯誤仍轉譯為既定的 HTTP 狀態與公開錯誤碼。     | [測試原始碼](../../backend/internal/business/enterprise/internal/adapter/http/responses_test.go)中的 `TestEnterpriseErrorsPreservePublicHTTPContract` |
