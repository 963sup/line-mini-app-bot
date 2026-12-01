# 專案

Project 擁有個人或組織範圍內的專案、欄位、檢視與項目進度。初始來源工作庫與單筆引用的實際來源各自保存。

## 操作與責任邊界

編輯專案須核對專案權限與版本，讀取引用則核對來源庫的存取權。跨 Owner 複製建立獨立專案，沿用規格所列的欄位與檢視。驗收送件保存在引用下。

[領域規則](#領域規則) · [專案資料模型](data_model.md#專案歸屬與引用位置) · [引用結果核對](#專案引用結果核對)

## 契約與驗證入口

[HTTP 契約](../../api/contract/project/owner_projects.yaml) · [實作與測試](../../backend/internal/business/project/adapter/firestore/)

## 領域規則

每個專案恰有一個 Owner，類型只能是使用者或組織。LINE 群組可提供入口，但群組身分本身不具備專案所有權。一個專案可追蹤零至多個儲存庫的工作。建立時可以先建空白專案；若從儲存庫進入，可預選有權使用且屬於同一擁有者的初始來源。之後可加入其他有權讀取的來源。各項引用沿用來源庫的讀取權限。

每個 Project item 各自保存待辦、進行中或完成。缺少欄位的既有項目讀為待辦。來源狀態依[問題生命週期](issue.md#領域規則)、工程物件或巡檢規則讀取。畫面分別標示「本專案進度」與「來源狀態」。更新進度沿用 Project 編輯權、版本檢查與交易；來源讀權仍由來源庫核驗。 Repository、Issue、Discussion 與 Object 提供交易內的來源讀取能力，由各自的擁有者解析持久化資料，Project 只組合引用結果。

### 專案檢視與跨 Owner 複製

專案建立者可在詳情頁編輯自訂欄位、選項及檢視，與專案內容一併儲存。每個檢視依專案內的穩定欄位 ID 建立關聯，重新命名欄位後仍指向同一欄位。移除欄位前須先改選或移除引用它的檢視。後端在同一筆專案版本更新中驗證設定；版本衝突時須重新讀取。一般讀者可以查看設定。

使用者可選擇另一個有權建立專案的 Owner 作為目的地。後端須同時核驗來源專案讀取權與目的地建立權。成功後目的地清單出現具有新 ID 的獨立副本；原專案保留原 ID、Owner 與內容。副本的存取權由目的地決定，引用的儲存庫資料仍須逐庫核驗。

複製以來源專案作為設定範本。使用者選擇自己的帳戶或有建立權的組織，並指定新專案名稱。副本保留檢視、自訂欄位與選項；檢視參照的欄位須對應到副本自己的欄位。原有工作項目、外部引用、巡檢紀錄、協作者、團隊與儲存庫連結均不複製，副本的初始來源為空。

### Project 契約切換

下一個次版本同步切換 Mini App 與 Go API。已發布基準 `8b77f529` 的 13 個 Project 操作移至 `/api/v1/owners/{ownerType}/{ownerId}/projects`，保留原操作識別字及業務能力。個人操作使用登入帳戶的平台 UserID，組織操作使用組織 UUID。複製專案時，`copyFrom` 同時提供來源的 `ownerType`、`ownerId` 與 `projectId`。[契約轉換清冊](../../api/contract/approved-public-changes.json)

切換前以同一候選 revision 驗證前端及 API 的個人與組織流程，並在發布說明告知使用者切換後重新開啟 Mini App。回退時將流量指回前後端配對的舊 revision，依[發布流程](../workflows/release.md)驗證。Firestore 已清空，本次切換無舊專案資料需要遷移。

### 工程驗收送件

GET／POST /api/v1/owners/{ownerType}/{ownerId}/projects/{id}/references/{itemId}/inspection-submissions 分別讀歷史與提交。資料保存在引用下的 inspectionSubmissions。施工進度維持原值，有送件紀錄的引用不可移除。

專案引用回傳 `inspectionMode`。工程物件與子物件可查閱驗收紀錄，來源可用時可在空紀錄下提交；問題與討論不提供驗收入口。實際讀寫時，後端仍會核對儲存庫存取、專案連結及既有驗收紀錄。

[送件契約](../../api/contract/project/inspection_submissions.yaml)

[Project 實作](../../backend/internal/business/project/)

## 專案引用結果核對

`GET /api/v1/owners/{ownerType}/{ownerId}/projects/{id}/reference-state` 供已登入的專案建立者核對目前引用狀態。後端核驗 Project owner 範圍與建立者，再於交易內重查 owner、Project 及目標引用，不讀取來源內容，因此來源權限失效時仍可核對。

輸入為 `desiredPresent` 與互斥的兩種識別：`itemId`，或完整來源組合 `sourceRepositoryId`、`sourceType`、`sourceId`（子物件另帶 `parentObjectId`）。混用、缺漏或格式無效回傳 `invalid_input`；非建立者拒絕存取。回傳 `present` 與 `matches`，只代表讀取當下狀態，不是原寫入的成功收據，也不保證後續未被其他操作改變。

這是唯讀操作，不新增業務事件、不寫入資料；回應禁止快取。前端在符合預期後解除待確認狀態並重新讀取專案，不再逐頁掃描引用推斷原操作結果。未符合或查詢失敗時保留原請求供重試。

契約見 [references.yaml](../../api/contract/project/references.yaml)，核心見 [references.go](../../backend/internal/business/project/domain/entity/references.go)。既有引用授權、HTTP 與前端流程檢查涵蓋此路徑；真實 Firestore 交易與 LINE 裝置驗收仍需另行執行。
