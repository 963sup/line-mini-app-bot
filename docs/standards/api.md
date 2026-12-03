# API 規範

## 契約與產物

- MUST 依介面查閱唯一的 OpenAPI 契約：[公開業務 API](../../api/contract/openapi.yaml)、[內部工作端點](../../api/contract/internal_openapi.yaml)、[公開定位診斷](../../api/diagnostics/openapi.yaml)。
- MUST 依序修改契約、重新產生並驗證受影響的產物、更新後端 adapter，再更新前端消費端。契約、產生碼、adapter、前端與測試須在同一變更同步。
- MUST NOT 在 OpenAPI 之外建立平行的公開 HTTP 契約，或新增未登錄的公開操作。
- MUST 在 HTTP adapter 轉譯傳輸 DTO。MUST NOT 手動修改契約產物，或將 DTO 作為領域實體或持久化模型。
- SHOULD 使用由契約生成的型別與 client。
- SHOULD NOT 僅因命名便利而複製等價 schema。

## 資源與操作

使用[契約清冊](../../api/contract/capabilities.json)查找擁有者、實作與呼叫端。`operations` 先按公開與內部入口分組，再依領域、路徑與方法排序。獨立定位診斷見 `diagnostics`，LINE 分派見 `lineDispatch`，後者依實際執行順序列出早期指令、觀察者及一般指令。 `events` 記錄已定義的事件契約。

新增前端 API 呼叫時，同步更新該操作的 `consumers`。契約檢查會反查前端使用固定方法與路徑的直接呼叫。間接呼叫也須記錄對應的使用端。

- 公開 API 使用 `/api/v1` 前綴；內部端點與診斷端點使用獨立契約。
- SHOULD 採用標準 HTTP 語意及資源導向設計，使用穩定的資源識別字。
- 路徑以資源與具名業務操作表達。MUST NOT 暴露資料庫集合、持久化結構或內部套件。
- MUST 為每項操作指定擁有者，定義 Actor、Resource、Action、授權、前置狀態、成功結果與可辨識失敗。安全 HTTP 方法不得要求業務狀態轉換。
- 列表需定義穩定排序、分頁游標、篩選語意及回傳欄位。SHOULD 依實際消費端需求設計分頁、篩選與排序。
- SHOULD NOT 暴露不必要的欄位或操作，或在標準 HTTP 足夠時引入自訂協議。
- SHOULD NOT 在缺乏明確需求時，為個別端點引入不同的傳輸慣例。
- 當有可證明的消費端需求時，MAY 新增 API 投影。

## 輸入與輸出

- MUST 在適用的信任邊界驗證輸入與輸出。HTTP 邊界應明確區分缺少、`null`、空值與零值。
- 時間使用明定格式與時區；業務日期由對應領域時區解釋。
- 共用錯誤格式為 `error.code` 與安全的 `error.message`；客戶端依穩定 code 處理。
- 回應不得洩漏內部錯誤、憑證、個資或資料庫結構。

## 寫入可靠性

可能重送的寫入必須定義 idempotency key 的範圍、相同鍵不同內容的行為、版本衝突及回應遺失後的查詢或重試方式。HTTP timeout 不代表後端未提交。

## 相容性

- 以舊請求在候選服務的行為、舊消費端解讀新回應的能力及回退時反向組合驗證相容性。對 /internal/summary，Cloud Tasks 會獨立重送；先部署能讀取兩種 payload 的 worker，再切換生產端，確認舊任務與可回退版本退出後才移除舊格式。
- MUST 保護仍受支援的已發布契約、獨立部署的呼叫端及尚待處理的任務資料。未發布且可同步切換的操作可連同全部消費端與測試一起修正。移除或改變既有欄位、狀態碼、enum 或回應語意而造成破壞性變更時，MUST 提供明確遷移方案，先確認所有消費端與遷移窗口。以具名已發布版本為基準核對差異。
- SHOULD NOT 只因內部實作改變而新增 API 版本。

- 逐一驗證原始碼與產生型別、線上請求與回應，以及使用者看到的語意。例如回應 enum 擴充可能使舊 SDK 的窮舉判斷失敗；新回應新增欄位時，也須測新版 UI 回到舊服務的行為。這沿用 Google AIP-180 的相容性分類及 GitHub REST 對破壞性變更、版本公告與遷移說明的做法。支援期限由本產品依發布承諾與實際消費端決定。[Google AIP-180](https://google.aip.dev/180) · [GitHub REST API 版本](https://docs.github.com/en/rest/about-the-rest-api/api-versions)
