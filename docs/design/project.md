# 專案

## 目標、需求與範圍

- **Objective**。組織跨資源工作的進度、視圖及驗收。
- **Requirements**。支援按 Owner 建立、查閱、編輯、複製、引用及驗收。

### Bounded Context — 單一界限上下文

| 責任面向 | 本領域的界定                                               |
| -------- | ---------------------------------------------------------- |
| 業務目的 | 組織跨資源工作的進度、視圖及驗收。                         |
| 責任分界 | Project 擁有自身進度與引用，來源領域仍擁有來源內容和讀權。 |

用例流程：新增來源引用。

```mermaid
flowchart TD
  input["專案、來源庫、資源識別與版本"] --> decision{"可編輯專案且已連結來源庫並能讀取來源？"}
  decision -->|是| accept["以專案版本保存引用"]
  decision -->|否| reject["拒絕引用並保留來源資料"]
```

Project 擁有個人或組織範圍內的專案、欄位、檢視與項目進度。初始來源工作庫與單筆引用的實際來源各自保存。

## 主體、資源與所有權

### Ubiquitous Language — 通用語言

| 領域用語   | 在本頁的意思             |
| ---------- | ------------------------ |
| 來源引用   | 連結至來源領域資源的關係 |
| 項目進度   | 項目在本專案內的工作狀態 |
| 連結工作庫 | 允許挑選來源的專案關聯庫 |
| 驗收提交   | 專案項目的送驗紀錄       |

- **Actor**。個人或組織範圍內的建立者、具有讀權的成員及驗收操作者。
- **Resource**。Project、欄位、視圖、工作項目、連結工作庫和驗收提交。

## 操作、流程與授權

- **Behavior**。維護專案與引用、調整進度、查驗引用現狀及保存送件。
- **Workflow**。選 Owner 建立專案，選初始來源或之後連結其他庫，再加入引用、更新進度及選擇性送件。
- **Authorization**。核對專案讀寫資格及來源庫讀權。複製須同時核對來源與目的地。

### 操作與責任邊界

編輯專案須核對專案權限與版本，讀取引用則核對來源庫的存取權。跨 Owner 複製建立獨立專案，沿用規格所列的欄位與檢視。驗收送件保存在引用下。

[領域規則](#領域規則) · [專案資料模型](data_model.md#專案歸屬與引用位置) · [引用結果核對](#專案引用結果核對)

### 專案引用結果核對

`GET /api/v1/owners/{ownerType}/{ownerId}/projects/{id}/item-state` 供已登入的專案建立者核對目前引用狀態。後端核驗 Project owner 範圍與建立者，再於交易內重查 owner、Project 及目標引用，不讀取來源內容，因此來源權限失效時仍可核對。

輸入為 `desiredPresent` 與互斥的兩種識別：`itemId`，或完整來源組合 `sourceRepositoryId`、`sourceType`、`sourceId`。混用、缺漏或格式無效回傳 `invalid_input`；非建立者拒絕存取。回傳 `present` 與 `matches`，只代表讀取當下狀態，不是原寫入的成功收據，也不保證後續未被其他操作改變。

這是唯讀操作，不新增業務事件、不寫入資料；回應禁止快取。前端在符合預期後解除待確認狀態並重新讀取專案，不再逐頁掃描引用推斷原操作結果。未符合或查詢失敗時保留原請求供重試。

契約見 [items.yaml](../../api/contract/project/items.yaml)，核心見 [references.go](../../backend/internal/business/project/internal/domain/entity/references.go)。引用授權與交易已有用例、HTTP、前端及 Firestore emulator 測試。正式 Firestore 既有資料及 LINE 裝置流程另行驗收。

## 業務規則、狀態與例外

- **Business Rules**。初始庫、逐筆來源與項目進度各自區分，來源權限不隨專案轉移。
- **State**。項目有待辦、進行中與完成。引用存在狀態可獨立核對。
- **Lifecycle**。建立後可編輯、複製並增減引用。引用若已有送件紀錄則不可移除。
- **Exception**。衝突須重查版本，結果未知可查當下引用狀態。來源不可見時限制來源資料。

### 領域規則

每個專案恰有一個 Owner，類型只能是使用者或組織。LINE 群組可提供入口，但群組身分本身不具備專案所有權。一個專案可追蹤零至多個儲存庫的工作。建立時可以先建空白專案；若從儲存庫進入，可預選有權使用且屬於同一擁有者的初始來源。之後可加入其他有權讀取的來源。各項引用沿用來源庫的讀取權限。

每個 Project Item 各自保存待辦、進行中或完成，以及獨立的歸檔標記。歸檔及還原沿用項目更新的來源讀權與版本核對，保留項目識別、來源、進度與送件歷史。既有項目缺少歸檔標記時視為未歸檔。透過 Issue 或來源引用加入項目時，交易會寫入初始進度 `todo`。每筆項目必須具有有效的 `itemStatus`、`sourceRepositoryId`、`sourceType` 與 `sourceId`。讀取或更新遇到缺欄或無效值時回報服務不可用。正式環境若有此類文件，列為發布阻塞。來源狀態依[問題生命週期](issue.md#領域規則)、工程物件或巡檢規則讀取。畫面分別標示「本專案進度」與「來源狀態」。更新進度沿用 Project 編輯權、版本檢查與交易；來源讀權仍由來源庫核驗。 Repository、Issue、Discussion 與 Object 提供交易內的來源讀取能力，由各自的擁有者解析持久化資料，Project 只組合引用結果。

#### 專案檢視與跨 Owner 複製

專案建立者可在詳情頁編輯自訂欄位、選項及檢視，與專案內容一併儲存。每個檢視依專案內的穩定欄位 ID 建立關聯，重新命名欄位後仍指向同一欄位。移除欄位前須先改選或移除引用它的檢視。後端在同一筆專案版本更新中驗證設定；版本衝突時須重新讀取。一般讀者可以查看設定。

使用者可選擇另一個有權建立專案的 Owner 作為目的地。後端須同時核驗來源專案讀取權與目的地建立權。成功後目的地清單出現具有新 ID 的獨立副本；原專案保留原 ID、Owner 與內容。副本的存取權由目的地決定，引用的儲存庫資料仍須逐庫核驗。

複製以來源專案作為設定範本。使用者選擇自己的帳戶或有建立權的組織，並指定新專案名稱。副本保留檢視、自訂欄位與選項；檢視參照的欄位須對應到副本自己的欄位。原有工作項目、外部引用、巡檢紀錄、協作者、團隊與儲存庫連結均不複製，副本的初始來源為空。

#### Project API 路徑

Mini App 與 Go API 使用 `/api/v1/owners/{ownerType}/{ownerId}/projects`。個人操作使用登入帳戶的平台 UserID，組織操作使用組織 UUID。複製專案時，`copyFrom` 同時提供來源的 `ownerType`、`ownerId` 與 `projectId`。[公開 OpenAPI](../../api/contract/openapi.yaml)

部署切換前，以同一候選 revision 驗證前端與 API 的個人及組織流程。發布說明須告知使用者切換後重新開啟 Mini App。只有通過同一正式 Schema 驗收的前後端成對 revision 才可回退。目標環境須通過正式 Schema 查驗與[發布流程](../workflows/release.md)驗證。

#### 工程驗收送件

GET／POST /api/v1/owners/{ownerType}/{ownerId}/projects/{id}/items/{itemId}/inspection-submissions 分別讀歷史與提交。資料保存在引用下的 inspectionSubmissions。施工進度維持原值，有送件紀錄的引用不可移除。

專案引用回傳 `inspectionMode`。工程物件與子物件可查閱驗收紀錄，來源可用時可在空紀錄下提交；問題與討論不提供驗收入口。實際讀寫時，後端仍會核對儲存庫存取、專案連結及既有驗收紀錄。

[送件契約](../../api/contract/project/inspection_submissions.yaml)

[Project 實作](../../backend/internal/business/project/)

## 資料、事件與一致性

- **Data**。Owner、初始來源、來源庫連結、引用及送件各依資料模型定位。
- **Event**。引用結果核對為唯讀。送件與版本更新按各操作保存記錄。
- **Consistency**。交易核對 Owner、版本與來源條件。複製使用新 ID 且維護副本內部引用。

## 介面、依賴與時序

- **Interface**。公開分組使用 project.group、project.items、project.inspections，其他 schema 能力見清冊。
- **Sequence**。解析 Owner → 檢查專案與來源資格 → 在交易中核對版本與引用 → 回傳專案或引用結果。

### Context Mapping — 上下文映射

箭頭由資料或決策的提供方指向使用方。

```mermaid
flowchart LR
  n0["Identity"]
  n1["Project"]
  n2["Repository"]
  n3["Issue"]
  n4["Object"]
  n5["Discussion"]
  n6["Organization"]
  n7["Journal"]
  n0 -->|"個人 Owner 的站內識別"| n1
  n1 -->|"CountRepositoryProjects 關聯專案數"| n2
  n3 -->|"ProjectReference 問題來源引用"| n1
  n4 -->|"ProjectReference 工程物件來源引用"| n1
  n5 -->|"ProjectReference 討論來源引用"| n1
  n2 -->|"CanReadOwned 來源庫讀取資格"| n1
  n6 -->|"VisibleTo 組織可見性"| n1
  n1 -->|"CheckReference 專案引用查驗"| n7
```

| 提供方       | 使用方     | 交換的資料或決策                   |
| ------------ | ---------- | ---------------------------------- |
| Identity     | Project    | 個人 Owner 的站內識別              |
| Project      | Repository | CountRepositoryProjects 關聯專案數 |
| Issue        | Project    | ProjectReference 問題來源引用      |
| Object       | Project    | ProjectReference 工程物件來源引用  |
| Discussion   | Project    | ProjectReference 討論來源引用      |
| Repository   | Project    | CanReadOwned 來源庫讀取資格        |
| Organization | Project    | VisibleTo 組織可見性               |
| Project      | Journal    | CheckReference 專案引用查驗        |

[領域實作](../../backend/internal/business/project/) · [消費端介面](../../backend/internal/business/project/internal/application/port/) · [服務接線](../../backend/internal/bootstrap/project.go)

### 契約與驗證入口

[HTTP 契約](../../api/contract/project/owner_projects.yaml) · [實作與測試](../../backend/internal/business/project/internal/adapter/firestore/)

### 操作與呼叫端清冊

現行專案操作由 `project.group` 登錄，公開路徑以個人或組織 Owner 為範圍。引用及驗收分別查 `project.items` 與 `project.inspections`。欄位、視圖與工作項目契約來源見其他 Project 能力鍵。從專案畫面呼叫的儲存庫、討論及物件 API 仍列在各自操作的 `consumers`。

能力鍵為 `project`、`project.fields`、`project.group`、`project.inspections`、`project.items`、`project.items`、`project.views`。[契約清冊](../../api/contract/capabilities.json)

### 從公開契約追到業務實作

| 能力                  | 契約                                                                 | 傳輸介面                                                                             | 業務規則或用例                                                                        |
| --------------------- | -------------------------------------------------------------------- | ------------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------- |
| `project`             | [請求與回應](../../api/contract/project/projects.yaml)               | [入口](../../backend/internal/business/project/internal/adapter/http/routes.go)      | [核心](../../backend/internal/business/project/internal/domain/entity/project.go)     |
| `project.fields`      | [請求與回應](../../api/contract/project/fields.yaml)                 | [入口](../../backend/internal/business/project/internal/adapter/http/routes.go)      | [核心](../../backend/internal/business/project/internal/domain/entity/project.go)     |
| `project.group`       | [請求與回應](../../api/contract/project/owner_projects.yaml)         | [入口](../../backend/internal/business/project/internal/adapter/http/routes.go)      | [核心](../../backend/internal/business/project/internal/domain/entity/project.go)     |
| `project.inspections` | [請求與回應](../../api/contract/project/inspection_submissions.yaml) | [入口](../../backend/internal/business/project/internal/adapter/http/inspections.go) | [核心](../../backend/internal/business/project/internal/domain/entity/inspections.go) |
| `project.items`       | [請求與回應](../../api/contract/project/items.yaml)                  | [入口](../../backend/internal/business/project/internal/adapter/http/routes.go)      | [核心](../../backend/internal/business/project/internal/domain/entity/project.go)     |
| `project.items`       | [請求與回應](../../api/contract/project/items.yaml)                  | [入口](../../backend/internal/business/project/internal/adapter/http/references.go)  | [核心](../../backend/internal/business/project/internal/domain/entity/references.go)  |
| `project.views`       | [請求與回應](../../api/contract/project/views.yaml)                  | [入口](../../backend/internal/business/project/internal/adapter/http/routes.go)      | [核心](../../backend/internal/business/project/internal/domain/entity/project.go)     |

## 驗收案例與待決事項

核對跨庫同名識別、來源撤權、複製與送件，區分快照和現在狀態。[引用與獨立授權測試](../../backend/internal/business/project/internal/application/references_test.go)

Go 的 `DefaultRepositoryID` 與公開契約的 `defaultRepositoryId` 表示專案選用的預設庫。每個引用的 `sourceRepositoryId` 表示實際來源庫。查閱引用時依其來源庫重新授權。[初始來源賦值](../../backend/internal/business/project/internal/application/references.go) · [Project 資料模型](data_model.md#專案歸屬與引用位置)

本機 HTTP 與 Firestore Emulator 已覆蓋專案列表、詳情及項目狀態的授權。案例包含同組織列表依專案權限篩選、直接授權、公開投影，以及跨組織或撤權後回傳 404。項目狀態允許編輯者查詢，僅有讀權者回傳 403。[Project 驗收紀錄](../workflows/authorization_acceptance.md#project-讀取與項目狀態證據)

### 規則驗收對照

| 情境                    | 預期結果                                                                                | 證據或完成條件                                                                                                                                                      |
| ----------------------- | --------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 引用來源與撤權          | 跨庫引用可保持各自 ID。撤銷來源權限後限制預覽及驗收讀取，符合資格的建立者仍可解除引用。 | [測試原始碼](../../backend/internal/business/project/internal/adapter/firestore/references_test.go)中的 `TestEmulatorProjectTypedReferencesLatestAndRevokedSources` |
| 建立重送及跨 Owner 複製 | 中斷後重試可讀回原專案。複製後保有獨立欄位、選項及視圖。                                | [測試原始碼](../../backend/internal/business/project/internal/adapter/firestore/browser_test.go)中的 `TestProjectSettingsBrowserRoundTrip`                          |
| 驗收能力                | 工程物件有驗收模式，問題與討論沒有；回應仍受來源可見性限制。                            | [測試原始碼](../../backend/internal/business/project/internal/adapter/http/references_test.go)中的 `TestReferenceInspectionModes`                                   |
| 發布與既有資料          | 同一候選 revision 驗證兩類 Owner、初始來源與逐筆引用來源。                              | **待正式驗收**。須查驗目標 Firestore 及 LINE 裝置。                                                                                                                 |

## 第二階段目標：專案授權與來源

現況、前置依賴與驗收條件見[開發清單](model/delivery_plan.md)。下列操作為第二階段目標。

Admin 治理 grant，write 處理設定及項目，read 看專案基本資料。個人專案只允許個人協作者，組織專案可加同組織團隊。刪除 grant、子隊搬移、失去來源資格後，舊書籤、匯總數、引用詳情、匯出和送件都重新驗權。不能以建立者、快照或有效專案 grant 取代來源許可。保留個人與組織兩種 Owner 路徑。

### D09

**專案權限**　Project 擁有 read／write／admin 的個人或同組織團隊 grant。個人 Owner 或現任組織 Owner 保有 admin。新組織專案預設 base=none，admin 可設 none／read／write，僅及有效組織成員。專案基本資訊依自身權限，來源讀取與送件另驗來源。不依 creatorId 永久授予編輯權。

**直接對齊。** Project 基本權、角色與來源庫權各自判定。以 grant 交接維護，可撤回且保留真實 CreatorID；若只認建立者，組織無法接管工作。

`PUT／DELETE P/grants/{subjectType}/{subjectId}`。P 回傳 canEdit、canManage。[GitHub 產品參照](https://docs.github.com/en/issues/planning-and-tracking-with-projects/managing-your-project/managing-access-to-your-projects)

專案可見性由 Project admin 單獨設定（private／public，預設 private），public 允許匿名與已登入者唯讀瀏覽專案公開欄位、檢視與可見項目。來源不可讀時連項目身分、標題與統計分母均遮蔽；出勤、巡檢與送件一律走原身分政策。企業政策可禁止轉 public。本系統無 GitHub Enterprise Managed Users 帳號制度，Project 不採其專有 internal 模式，企業內部協作使用組織 base 與明示 team grant。測試公開專案內的私庫引用與同一使用者在撤權前後的來源投影。[GitHub Project visibility](https://docs.github.com/en/issues/planning-and-tracking-with-projects/managing-your-project/managing-visibility-of-your-projects)

### D10

**多儲存庫專案**　沿用 Owner 專案作聚合根，預設來源只做建立時預選。連結與移除走專案命令。歷史送件保留不可變引用，來源不可讀時遮蔽內容。複製只複製設定。

**直接對齊。** Projects 可集中不同庫的工作，庫的連結只提供選取範圍。新增 link 不產生對 Issue、Object 或送件的讀寫權，避免在專案再維護一份來源 ACL。

儲存庫連結由 updateOwnerProject 管理。addProjectItem 與 removeProjectItem 管理專案項目；來源由 sourceRepositoryId、sourceType、sourceId 識別。[GitHub 產品參照](https://docs.github.com/en/issues/planning-and-tracking-with-projects/learning-about-projects/about-projects)

### D23

**專案設定**　write 編輯資料，admin 可關閉、重開或永久刪除。closed 從進行中清單移出，保留內容、查詢及重開；本產品將已結案工程凍結一般寫入，需重開才可更新。刪除會移除項目及設定，不刪來源 Issue、Discussion 或 Object。有巡檢送件／保全時拒絕刪除並顯示受限原因；無阻擋時二次確認後永久刪除，無還原入口。複製只取設定與重映欄位。

**直接對齊／合理調整。** 關閉、重開與永久刪除是不同命令。工程驗收證據有獨立存續義務，因此已有送件或保全的 Project 不能永久刪除，關閉後凍結一般修改。刪專案不改原庫資料。

沿用 updateOwnerProject／copyFrom。`PUT／DELETE P/closed`。DELETE P。[GitHub 產品參照](https://docs.github.com/en/issues/planning-and-tracking-with-projects/managing-your-project/closing-and-deleting-your-projects)

### D54

**專案自動化**　Project admin 綁定「引用 Issue 關閉→指定欄位值」。Workflow 傳入來源事件、欄位 ID 與預期版本，Project 核對連結、委派可讀來源與可寫專案。只更新專案項目。

**直接對齊／合理調整。** 比照 Projects 內建自動化，以來源事實更新專案欄位；已人工更新的版本不被較舊事件覆寫，避免自動化回寫 Issue 形成循環。

`PUT P/automations/{id}`。委派只可執行指定欄位的 Project 命令。[GitHub 產品參照](https://docs.github.com/en/issues/planning-and-tracking-with-projects/automating-your-project/using-the-built-in-automations)
