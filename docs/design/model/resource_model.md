# 資源模型

系統以 bounded context 擁有資源與規則。API resource、Domain model 與 Firestore document 可以有不同形狀，但語意與擁有者必須一致。

## 主要資源範圍

| 範圍                                | 主要責任                            |
| ----------------------------------- | ----------------------------------- |
| Organization／Enterprise／Team      | 組織結構、狀態與管理歸屬            |
| Membership                          | actor 與組織資源之間的資格          |
| Repository                          | 工作空間、分類、里程碑、wiki 與統計 |
| Project／Issue／Discussion／Journal | 專案協作與記錄                      |
| Attendance                          | 打卡、紀錄、請假、更正與審核        |
| Object                              | 文件候選、物件範本與 PDF 擷取       |
| Summary／Weather                    | 衍生摘要與外部天氣資料              |

現行 Explore 提供儲存庫搜尋入口，Search 負責名稱比對與分頁，Repository 決定哪些啟用的儲存庫可提供摘要。其他領域與擴充提案的進度見[業務能力模型](business_capability_model.md#設計中的領域與能力)。

## 識別與歸屬

資源 ID 必須穩定且不可直接由未驗證輸入拼成資料庫路徑。每個資源明確記錄租戶、organization、team、group、repository 或其他作用域；跨作用域引用使用公開 ID 與契約，不共享可變 entity。

## 操作模型

每個業務操作至少定義：

- Actor、Resource、Action；
- 輸入與可信度；
- 前置狀態與授權來源；
- 成功結果、拒絕與失敗狀態；
- 重送、版本衝突及結果未知；
- 必要 Event、Audit 與外部副作用。

前端只收集輸入與呈現結果；OpenAPI 發布操作契約；後端根據目前資料執行權威判斷。

## 跨資源合作

跨 bounded context 的操作透過使用端 port 取得必要事實。不得直接讀寫另一 context 的 document schema。若多個資源需要同一原子結果，先確認它們是否屬於同一一致性邊界；否則明確設計補償、工作狀態或最終一致性。

## 物件欄位與來源識別

| 欄位                                                       | 規則                                                                                                                                                                                             |
| ---------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| name、description                                          | 名稱 1–120 字元、完整說明最多 8000 字元；首尾空白移除，不靜默截斷                                                                                                                                |
| type、unit                                                 | 目標使用 work（施作）或 non_work（非施作）。可留空表示未分類。單位可留空，填寫時最多32字元；追蹤進度時必填，不換算                                                                               |
| quantity                                                   | 可留空表示未知；填寫時為精確正十進位字串，最多 18 位整數及 6 位小數；不用浮點數。拒絕零、負數、指數、千分位，整數前導零只允許單一 0，小數尾零正規化後保存                                        |
| completedQuantity                                          | 可選精確非負十進位字串，精度同quantity；施作已知完成量須介於0與總量，非施作不保存完成量。缺值不是0                                                                                               |
| status                                                     | 施作有完成量時由後端switch衍生：0為not_started、中間為in_progress、等總量為completed；新UI不可另選狀態。未分類物件不顯示進度與狀態；非施作在 UI 顯示不適用且不保存施作狀態；完成不代表驗收／付款 |
| id、repositoryId、creatorId、version、createdAt、updatedAt | 後端可信來源，建立不可自行指定；不提供額外 #number                                                                                                                                               |

來源欄位可獨立留白，只是追溯資料，不承諾 sourceDocument＋revision＋itemNo 唯一。同來源換建立鍵仍可新增另一筆；不自動認定為同一物件。新版 PDF 不會自動比對、合併或覆寫既有物件與狀態。來源項次不作為資料庫 ID。

手動新增物件僅顯示名稱，不要求或預填類型、數量、單位、空間與完成數；也不讀取空間選項。只含 `name` 的 API 請求可成功建立，未提供的資料以空值保存，不補施作、1 或 SET。

建立者開啟編輯後可逐步補資料；名稱仍必填，數量若填寫仍須為精確正數。要追蹤施作完成量時才核驗總量、單位與完成數，既有有進度物件仍不能藉清空欄位繞過進度保護。來源文件覆核建立也只要求名稱，保留來源與引文，不暗中套入未確認的類型或數量。更新仍使用原有完整內容與 expectedVersion 契約。

建立 Object 時可指定同一 Repository 中已存在的 `parentId`。省略時建立根節點。父、子和葉是依階層推導的角色。父連結建立後固定，因此新節點可以接到現有節點，更新內容不會改寫階層或產生循環。每個節點各自保存數量、單位與進度。一般 Object 清單仍使用既有分頁，回傳包含各層的 Object。

[物件契約](../../../api/contract/object/objects.yaml) · [數量格式](../../../backend/internal/business/object/internal/domain/valueobject/quantity.go)

## 儲存庫空間與物件分配

| 操作                                                                                                                           | Result／重送                                                                                                          |
| ------------------------------------------------------------------------------------------------------------------------------ | --------------------------------------------------------------------------------------------------------------------- |
| 成員讀取列表／單筆Context／Authority／Policy：可信 actor、目前 repository 成員；容器 ACTIVE；不另設 Space 成員                 | [空間列表與單筆查詢](../../../api/contract/repository/spaces.yaml)，列表每頁 20 筆，游標綁 actor/channel/repository。 |
| 成員建立空間Context／Authority／Policy：同上；名稱 trim 後 1–120 字；寫入交易核 repository ID、Owner、actor 資格與 ACTIVE 狀態 | POST collection；Idempotency-Key 綁 actor/repository 與名稱。同鍵同內容回原空間，異內容衝突；不使用共用編號。         |
| 物件建立／修改分配Context／Authority／Policy：沿物件既有權限與 expectedVersion；同交易核業務空間屬於目前 channel/repository    | 可選 spaceId：建立省略為未分配；PATCH 省略保留、空字串解除。失敗不寫物件或收據。                                      |

[空間契約](../../../api/contract/repository/spaces.yaml)

## 物件進度

- quantity是唯一總數，completedQuantity是完成數；畫面進度由兩者組成，不另外保存百分比或重複總量。後端以math/big精確比較18位整數／6位小數，前端以固定小數位的BigInt預驗，不使用float或int64保存數量。更新是設定絕對完成數，不是每次加一；同一值不製造版本變更。

- 施作已有完成量時，省略完成量保留現值；減少總量到完成數以下拒絕，除非同次明確提交合法新完成數。目前完成數大於0時拒絕轉為非施作或未分類；須先明確將施作完成數調為0保存，再改類型。從非施作或未分類轉施作必須明確提供完成數，不靜默歸零；新施作已提供總量與單位時，建立省略值才預設0。

- 目標的進度寫入僅接受完成量。未分類或未填完成量時顯示待確認；非施作顯示不適用。施作狀態由總量與完成量推導。

- 既有expectedVersion、建立者與當下成員資格不變；交易讀取目前總量／完成量／類型／版本後同時驗證與更新。同建立鍵與相同正規化請求回傳原建立結果。

[現行進度測試](../../../backend/internal/business/object/internal/domain/entity/conversion_test.go)

## 儲存庫、群組與工區識別

Space 是 Repository 內的業務分類空間，具有獨立的 32 位小寫十六進位 ID 與名稱。它不是 LINE 群組，也不產生新的成員或授權範圍；既有物件可保持未分配。

| 識別碼       | 權威與責任                                                                                                                          |
| ------------ | ----------------------------------------------------------------------------------------------------------------------------------- |
| GroupID      | 簽章驗證的 LINE 群組互動綁定；C 加 32 位十六進位。它不是 Owner，也不直接授予 Repository 權限。                                      |
| UserID       | 後端驗證 LINE 身分取得的 actor，不接受 body 宣告。LINE User ID 以 provider 為範圍；同 provider 的相關 channels 才能對應同一使用者。 |
| RepositoryID | 伺服器管理的資料來源容器，與 LINE GroupID 分開。                                                                                    |
| Owner        | Repository 的業務擁有者，只能是 User 或 Organization；授權由 Owner 所屬領域判定。                                                   |
| SpaceID      | 本功能的 repository-owned 業務空間 ID；同一空間不能掛到其他 repository 或 channel。                                                 |

[工區契約](../../../api/contract/repository/spaces.yaml)

## 儲存庫可見性與主題（提案）

參考 GitHub 的 `owner/repository`，Explore 顯示擁有者與儲存庫名稱。現有 RepositoryID 維持資料關聯與路由的穩定鍵；名稱組合先用於顯示與搜尋，網址別名與更名依 D13。擁有者為 User 或 Organization，顯示時只使用允許揭露的標籤。

庫的 private、internal、public、匿名內容與敏感資料隔離依 [Repository D04](../repository.md#d04)；公開清單由 Explore 消費，已授權範圍由 Search 消費。

依提案，新增與移除主題由 Repository 驗權及保存關聯，Topic 管理主題詞彙、slug 與主題頁。主題清單、擁有者頁和搜尋結果都逐筆檢查 Repository 的可見性。目前已有主題 slug 值物件與查詢介面，資料儲存、API 和頁面仍待接線。 [Topic](../topic.md) · [搜尋與總覽授權](../authorization.md#搜尋與總覽授權提案)

## 組織、企業與團隊的探索（後續提案）

現行 Explore 只支援儲存庫名稱搜尋，使用者搜尋仍為提案。組織、企業和團隊的探索參考 GitHub 的組織頁與團隊成員範圍，分為可瀏覽的組織總覽、企業內部目錄及團隊名錄。

| 資源         | 建議入口及可見範圍                                                                                                                   | 維護權                                                    |
| ------------ | ------------------------------------------------------------------------------------------------------------------------------------ | --------------------------------------------------------- |
| Organization | 擁有者同意後，已登入者可在全站 Search 的帳號分類搜尋組織名稱與代號，開啟唯讀總覽。列表只顯示訪客有權讀取的儲存庫；成員名單另行授權。 | 由組織 Owner 設定。                                       |
| Enterprise   | 在企業內部目錄查找所屬組織。每次確認當前企業資格與各組織的讀權。企業名稱和關聯預設不進全域 Explore。                                 | 由企業擁有者管理目錄政策。                                |
| Team         | 在有權使用的組織或企業名錄內搜尋。團隊名稱、成員和 LINE 群組綁定各按自身權限讀取；團隊預設不進全域 Explore。                         | 團隊維護者管理介紹；組織 Owner 管父隊，群組綁定另驗同意。 |

先接通名錄查詢、目標頁讀權與撤回行為，再開放分類搜尋。驗收涵蓋組織撤回後隱藏摘要、同名團隊不跨範圍混列，以及移除成員後舊游標與直接連結重新驗權。 [授權設計](../authorization.md)

## 資源關係圖

下圖描述七要素矩陣基準版本的業務關係。箭頭依標籤讀取；同一 channel 的 Firestore 路徑只提供隔離範圍。Ownership 決定資源屬於誰，Membership 記錄誰以何種資格參與，Binding 把外部入口或管理範圍接到資源，Reference 讓來源保有自己的生命週期，Containment 表示子資源的識別或生命週期依附容器。

```mermaid
flowchart TD
  Session -->|驗證出 Actor| User
  User -->|Ownership 一至多位 Owner| Enterprise
  User -->|Ownership 每個組織一位 Owner| Organization
  Organization -->|可選企業歸屬 enterpriseId| Enterprise
  User -->|Membership 含角色與世代| Qualification
  Qualification -->|企業資格| Enterprise
  Qualification -->|組織資格| Organization
  Qualification -->|衍生團隊資格| Team
  Organization -->|管理 Binding| Team
  Enterprise -->|管理 Binding| Team
  Team -->|企業團隊可指派多個同企業組織| Organization
  LINEGroup["LINE Group"] -->|外部 groupId 對應獨立 Team UUID| Team
  LINEGroup -->|Binding 每個群組一份文件| LineBinding
  LineBinding -->|指向一庫；可停用| Repository
  User -->|個人 Ownership| Repository
  Organization -->|組織 Ownership| Repository
  User -->|個人 Ownership| Project
  Organization -->|組織 Ownership| Project
  Repository -->|Containment| Wiki & Issue & Discussion & Object & Space & Label & Milestone & RepoTemplate
  Wiki -->|Containment| Revision
  Discussion -->|Containment| Comment
  Issue -->|Reference| Label & Milestone
  Discussion -->|Reference| Label
  Object -->|可引用同庫父物件| ParentObject["Object 父節點"]
  Object -->|可選分配| Space
  User -->|Ownership| PersonalTemplate["個人範本"]
  PersonalTemplate -->|Containment| TemplateRevision["範本版本"]
  Object -->|可保留版本來源| TemplateRevision
  RepoTemplate["庫範本"] -->|可套用建立| Object
  Project -->|Reference 零至多庫| Repository
  Project -->|Containment| Item & Field & View
  View -->|Reference| Field
  Item -->|來源 Reference| Issue & Discussion & Object
  Item -->|工程引用包含| Inspection
  Repository -->|新日誌的主庫| Journal
  Journal -->|Reference 或名稱快照| Project & Object & Space
  User -->|本人紀錄依群組分範圍| Shift & Leave & Correction
  Shift -->|打卡與休息事實| Punch
  Review["群組配置的獨立審核者"] -->|決定| Correction
  Correction -->|核准才作用於班次| Shift
  LINEGroup -->|群聊範圍| Messages & SummaryJob
  SummaryJob -->|Reference 來源訊息| Messages
  Location["群組位置訊息"] -->|查外部預報| Weather
  Explore -->|委派名稱搜尋與分頁| Search
  Search -->|讀啟用且同意曝光的摘要| Repository
```

| 關係的權威位置                                                  | 可驗證的判別                                                                                                                                                                                                                                                                                                                                                    |
| --------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Identity 的 Session／LINE 驗證                                  | actor 是本人或服務身分。組織偏好、LINE 名字與前端選單均不能給予角色。[Session](../../../backend/internal/business/identity/internal/application/session/)                                                                                                                                                                                                       |
| Organization Owner 狀態與 Enterprise Owner 關係                 | 組織移轉保留 createdBy；企業可有多名 Owner。企業與組織連結須雙方資格，不授予雙方全部內容權。[組織連結](../../../backend/internal/business/organization/internal/adapter/firestore/enterprise_link.go)                                                                                                                                                           |
| Membership 關係                                                 | 以 memberships 判定成員資格，Organization 的唯一 Owner 另存於 resourceMembershipStates。Team 資格還須匹配管理上層的類型、ID 與世代，撤權不靠同步清空所有子資格。[資格讀取](../../../backend/internal/business/membership/internal/adapter/firestore/qualification.go)                                                                                           |
| Team 的 managementScope／managementId、組織下的 enterpriseTeams | 管理歸屬至多一個；對組織的指派可多筆。Group 目錄同時核對聊天室連線、Team 業務狀態與正式成員資格。LINE 事件只更新聊天室觀察。[Group 查詢](../../../backend/internal/business/team/internal/adapter/firestore/group_catalog.go) · [啟用測試](../../../backend/internal/business/team/internal/adapter/firestore/activation_test.go)                               |
| Repository 的 ownerType／ownerId、repositoryLineBindings        | Owner 決定內容存取。Binding 的狀態與事件水位決定聊天室入口。建立指令明選 Owner；群組觀察更新連線狀態與水位，已連結且聊天室有效時可更新 repositoryUsers 候選索引。[讀寫判定](../../../backend/internal/business/repository/internal/application/repository.go) · [聊天室觀察](../../../backend/internal/business/repository/internal/adapter/firestore/store.go) |
| Project 的 Owner 路徑、linkedRepositories、items                | 建立者編輯權與來源讀權分判。defaultRepositoryId 表示初始來源，專案操作一律使用個人或組織的 Owner 路徑。複製專案產生新 ID，來源移除權限時仍能顯示可見專案的基本資料。[所有權測試](../../../backend/internal/business/project/internal/adapter/firestore/ownership_test.go) · [前端專案測試](../../../frontend/miniapp/tests/projects.test.tsx)                   |

收據、唯一名稱索引、查詢游標、候選清單、稽核與 outbox 均服務於具體操作，其生命週期依[資料模型](../data_model.md)與[事件模型](../../architecture/execution.md#事件命令與收據)。逐項讀寫資格和提交結果見[七要素矩陣](business_capability_model.md#七要素用例矩陣)。

## 第二階段目標：資源定位與應用程式導覽

現況、前置依賴與驗收條件見[開發清單](delivery_plan.md)。下列操作為第二階段目標。

Shell 在同一個靜態入口承接 canonical 路由，例如 /u/{ownerKey}/{repoSlug}、/u/{ownerKey}/{repoSlug}/issues/{number} 與 /o/{ownerKey}/{repoSlug}/discussions/{number}。u、o 區分個人與組織，穩定公開 key 可獨立於 profile handle。先驗證輸入與 Session，解析候選 ID，再以來源當前 scope 驗權，最後導向該來源畫面。瀏覽器重新整理、從 LINE 進入與站內點選遵循同一結果。資料載入依 Session epoch 和資源鍵隔離，返回清單保留該情境自己的查詢。靜態匯出與 Go 路由的直接 GET／重新載入皆納入第二階段驗收。

### D13

**資源網址**　Shell 採 Owner 命名空間、庫 slug、資源種類、庫內 number 定位。伺服器先解出目前 ID 並驗權，再回 canonical URL。含舊 ID 的連結永遠解析該 ID，已刪除時回不存在；無 ID 的名稱連結代表當前名稱占用者，刪除後重新占名須在確認頁說明。未被釋放的改名別名仍重驗現行讀權。靜態匯出用既有入口承接深連結。

**等價轉譯。** GitHub 的 owner/repo 與庫內編號便於分享；保留型別和 ID，避免靜態入口、LINE 舊連結或跨庫同號指向錯人。沒有讀權時先遮蔽再決定是否揭露新網址。

首頁 GET resolver 以 owner、slug 回已授權庫與現行 slug。庫內來源 GET resolver 再依 kind、number 回已授權 ID 與 canonicalUrl。D01 的名稱占用紀錄是唯一定位來源。D12 同一交易取得新名稱、更新庫的現行 slug，並把原名稱占用標為 alias。D13 透過相同紀錄解析目前庫 ID，核對目前 Owner、庫讀權、庫內編號及來源仍存在，才回傳目前 slug 的 canonical URL。D13 先使用預置 alias 驗證解析與拒絕，D12 寫入完成後再以實際改名重跑 LINE 舊連結旅程。[GitHub 產品參照](https://docs.github.com/en/repositories/archiving-a-github-repository/referencing-and-citing-content)

### D14

**全域導覽**　Shell 共用組織、庫、資源麵包屑及返回位置。建立、管理、編輯按後端允許動作顯示。切換組織清空舊選取、游標、草稿歸屬及晚回的讀取。

**等價轉譯。** 全域導覽與資源內頁都顯示操作情境。手機與 LINE 的返回鍵保留原篩選，角色取自伺服器，避免由頁籤存在推論授權。

Shell 使用定位結果及 allowedActions。無獨立導覽寫入端點。[GitHub 產品參照](https://docs.github.com/en/account-and-profile/get-started/personal-dashboard-quickstart)

### D26

**首頁**　首頁組合有權的最近資源、待處理事項與建立捷徑。來源各自分頁、獨立顯示錯誤。個人紀錄僅作候選，每次重開再驗權。

**等價轉譯。** 個人首頁依可見工作聚合，不另存一套工作事項。使用者能直接返回當前庫；局部查詢失敗只影響該區，避免整頁無法導航。

首頁依身份載入現行清單或本人待辦投影。錯誤只重試失敗區塊。[GitHub 產品參照](https://docs.github.com/en/account-and-profile/get-started/personal-dashboard-quickstart)

### D27

**儀表板**　保留唯讀工程概況，日誌撰寫入口導向 Journal 並保留目標庫。按日期、庫與取樣範圍標示統計，避免以單頁筆數當總量。

**合理調整。** GitHub dashboard 提供工作總覽。本產品採工程／日期讀取，原始日誌由 Journal 建立；圖表需標明範圍，不以載入更多改變同一統計值的意義。

沿用 Journal 日期、庫與進度讀取。compose 連結抵達可寫工作區。[GitHub 產品參照](https://docs.github.com/en/account-and-profile/reference/personal-dashboard)
