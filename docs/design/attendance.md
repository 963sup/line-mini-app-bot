# 出勤

## 目標、需求與範圍

- **Objective**。提供可追溯的出勤、工時與個人查詢。
- **Requirements**。支援打卡、補正、請假登記及月報。

### Bounded Context — 單一界限上下文

| 責任面向 | 本領域的界定                                     |
| -------- | ------------------------------------------------ |
| 業務目的 | 提供可追溯的出勤、工時與個人查詢。               |
| 責任分界 | 群組提供操作情境，請假登記的主管確認在線下處理。 |

用例流程：提交出勤補正。

```mermaid
flowchart TD
  input["本人識別、原紀錄與更正內容"] --> decision{"補正已通過具資格者審核？"}
  decision -->|是| accept["更新有效出勤紀錄並保留審核結果"]
  decision -->|否| reject["保留原有效紀錄"]
```

Attendance 管理打卡嘗試、出勤紀錄、補正與請假登記。群組提供操作情境，工時由個人的有效出勤紀錄計算。

## 主體、資源與所有權

### Ubiquitous Language — 通用語言

| 領域用語 | 在本頁的意思             |
| -------- | ------------------------ |
| 打卡嘗試 | 使用者送出的一次出勤操作 |
| 補正     | 更正出勤紀錄的申請       |
| 有效紀錄 | 核算出勤時採用的資料     |
| 補正申請 | 要求調整有效紀錄的提案   |
| 核准     | 使本次更正生效的審核結果 |

- **Actor**。本人、具資格的補正審核者及群組查詢者。
- **Resource**。打卡嘗試、出勤紀錄、補正及請假登記。

## 操作、流程與授權

- **Behavior**。打卡產生可核對的結果，核准補正才更動有效紀錄。
- **Workflow**。群組入口引導本人取得定位並提交，資料也可在本人月報查閱。
- **Authorization**。寫入核對本人與群組資格，補正審核再核對審核資格。

### 操作與責任邊界

打卡須核對本人、群組資格與定位。補正申請、審核及有效紀錄各有生命週期。請假登記交由主管另行確認。

[領域規則](#領域規則) · [打卡預檢、月報與補正](#打卡預檢出勤月報與補正) · [補正審核](#出勤補正審核)

### 打卡預檢、出勤月報與補正

#### 打卡預檢結果

- Existing receipt; any action: replay original result despite changed state; no location.

- No open shift; clock in: needs_position.

- Working/resting; clock in: already_in and original start; no location.

- No open shift; clock out/break/confirm: not_in; no location.

- Working; clock out/start break/confirm breaks: needs_position.

- Working without break start; end break: not_resting; no location.

- Resting; start break/confirm: already_resting/break_incomplete; no location.

- Resting; clock out/end break: needs_position, subject to event ordering.

- Request predates last event; any unreceipted action: stale_event; no location.

- Expired unreceipted or non-owned request; any action: 403; no location/punch.

- Unknown backend state; any action: retryable error; no location.

- Preflight/submit share transactions and state machine; preserve code/message.accepted identifies current/original successful punches.needs_position reserves nothing, creates no event/receipt/shift and guarantees no later success.Persisted rejections replay forever for requestId; changed state needs a new group card.All successful actions, including breaks/confirmation, retain location evidence requirements.

[預檢入口](../../backend/internal/business/attendance/internal/adapter/http/attendance_preflight.go) · [判定與收據](../../backend/internal/business/attendance/internal/adapter/firestore/attendance.go)

#### 定位失敗與送出後重試

- Location failure: no submit; retry same requestId through preflight first.

- Submit disconnect/timeout: unknown result; retry resolves receipt first.Display existing success without locating again.

- Leave/logout: cancel waiting and ignore late HTTP/location results by generation;already submitted transactions cannot be recalled.

- Same-page retries keep requestId and preflight.Navigation, session reset or full reopening clears page caches and revalidates launch/membership;a valid same card still exchanges the same requestId.

- After expiry, owners may replay existing receipts but unfinished requests cannot write.Location acquisition never extends deadlines.

#### 本人查詢與月報範圍

打卡日期、查詢區間與月報使用出勤領域的臺北時區（`Asia/Taipei`）。[出勤時區定義](../../backend/internal/business/attendance/internal/domain/policy/calendar.go)

打卡連結交換、預檢、提交及重試各自確認當前 LINE 群員資格。預檢與提交先由站內請求解析群組與本人，再查 LINE；交易再次核對請求綁定、收據與狀態。

伺服器以 Session Cookie 或 LINE ID token 驗證本人，不接受指定他人的 user ID。回應不快取；新版列表與詳情不公開精確位置或原始事件證據。

下表均為 GET，路徑前綴為 `/api/v1/attendance`。參數型別與回應結構見[出勤 OpenAPI](../../api/contract/attendance/records.yaml)。

| 用途         | 路徑               | 查詢參數                                             | 回應與範圍                                             |
| ------------ | ------------------ | ---------------------------------------------------- | ------------------------------------------------------ |
| 選群組       | `/groups`          | `pageSize`、`cursor`                                 | `items`（id、name）、`nextCursor`、`asOf`、`queryMode` |
| 查單群月摘要 | `/monthly/summary` | `group`、`month`（YYYY-MM）                          | 完整月份 Calculation、`count`、`asOf`                  |
| 列出本人班次 | `/records`         | `month`、`pageSize`、`cursor`；可選 `group` 篩選單群 | `items`、`nextCursor`、`asOf`、`queryMode`             |
| 查班次明細   | `/records/{id}`    | `group`                                              | 本人在該群組的班次詳情與版本                           |

群組與本人班次列表使用索引分頁，HTTP 回應的 `queryMode` 固定為 `indexed`。

- pageSize 預設20、範圍1–100；cursor 必須與本人、channel、群組／月份與排序版本相符，無效回400 invalid_cursor。班次排序為上班時間DESC、下班時間DESC（未下班的零值排在同上班時間的已下班班次之後）、文件ID DESC，以完整排序欄位消歧義，不使用offset。沒有下一頁時 nextCursor 為空。上一頁由瀏覽器保存已使用的cursor。

- 月摘要計算完整相關班次，不是目前一頁的加總。LINE 查詢完整月報與群組清單。即時分頁不提供跨HTTP請求快照保證；asOf只是產生時間。核准後重新查詢，資料變更時從第一頁重新載入。

- 月查詢包含與月份重疊的班次，計算時裁切為臺灣時間月初至下月初， 不把跨月整班時間全部算到上班月份。相同工作區間只累計一次並回報重疊異常。 月卡與 Web 顯示暫估合計（包含已確認工時）、出勤時數、休息待確認與無法計算筆數，正常工時／加班待認定。

#### 補正請求與冪等性

- Web在 POST /api/v1/attendance/corrections 帶一個 Idempotency-Key UUID。一次已確認的payload與key在結果未知時保持不變，重試不能產生新key；更改表單才建立新的提交。key不含使用者或敏感資料。

- 伺服器以channel、已驗證本人與key隔離回執，對固定版本的業務payload做正規化雜湊。時間以UTC正規化，breaks順序保留，server ID／CreatedAt不參與。申請與最小回執同交易建立；交易可能重跑，但不能建立第二筆申請。

- 空白、無效或重複header：400 invalid_idempotency_key。

- 提交時須提供 Idempotency-Key。缺少該欄位時回 400 invalid_idempotency_key。

- 提交回應 status=accepted 只表示申請已接收，不宣稱仍待審；目前狀態使用既有狀態查詢取得。申請本人與審核權限仍由後端決定，禁止自己核准；核准保留 expectedRevision／expectedEventSequence 與不可變audit驗證。回執不保存token，未確定保存政策前不擅自設定TTL。

[補正 HTTP 處理](../../backend/internal/business/attendance/internal/adapter/http/attendance_correction.go)

#### 補卡核准與班次重疊

- 「補卡」處理漏上班、漏下班或整班皆漏；已有資料但時間不正確則使用「更正」。兩者是不同使用者功能與入口，但共用同一申請與審核核心。漏下班通常已有上班紀錄，仍屬補卡，不以「有沒有整筆紀錄」分類。沒有打卡資料不能自動認定缺勤或實際出勤。

- 員工送出時只建立申請；待審、駁回或撤回均不改有效工時。所有補卡及更正一律須人工核准。

- 補卡與更正使用同一審核資格：審核者必須由伺服器管理的 `attendanceReviewers` 明確配置於申請所屬群組，且不得是申請人本人。組織擁有者、一般角色、LINE 群組管理員或群組成員身分均不自動取得審核權；LINE 群組成員資格也不等於資源權限。

- 完整角色管理與管理介面延後；目前不從其他角色或成員資料推導 `attendanceReviewers`。未配置合資格審核者時申請維持待審，不自動核准；申請人只能撤回自己的待審申請，不能核准或駁回。

- 核准同交易保存有效投影、before／proposal／after 稽核與決定；新補登班次無原始打卡事件或GPS，不偽造定位打卡。既有班次保留原始事件與版本檢查。

- 駁回保存理由、審核人及時間；撤回僅本人可操作。終態不能互換；相同決定重送不重複生效。撤回／駁回後要修改內容，另建申請。

- 核准時重查同員工、同群組的班次重疊；以既有 attendanceStates 群組文件協調正常打卡與核准交易。端點相接不算重疊，跨日／跨月不自動拒絕。

- 重疊檢查沿用月份出勤的時段索引。候選需在補正結束前開始，並在補正開始後結束或仍未結束。檢查不受員工歷史總筆數限制。

[核准交易](../../backend/internal/business/attendance/internal/adapter/firestore/attendance_correction.go)

## 業務規則、狀態與例外

- **Business Rules**。工時按有效班次與休息規則計算。
- **State**。補正申請狀態與有效出勤狀態各自判定。
- **Lifecycle**。班次由打卡開始，隨休息或下班改變。補正由申請走向審核、駁回或撤回。
- **Exception**。定位失敗不提交，送出後中斷先核對結果。

### 領域規則

| Term                            | Meaning here                                                                                                           |
| ------------------------------- | ---------------------------------------------------------------------------------------------------------------------- |
| Punch Event                     | Identified attempt with action, time/result. Rejected attempts also have results; only accepted actions change shifts. |
| Shift (worktime.Session)        | One person's clock-in/out within one group. Open shifts lack end times; this Session differs from login sessions.      |
| Interval                        | Start/end values for clipping reports, merging overlaps and calculating breaks; value-comparable without identity.     |
| Attendance Record               | Identifiable shift with times, event sequence and correction version; target of corrections.                           |
| Break confirmation              | Personal confirmation that breaks are complete. Empty lists distinguish confirmed no-break from unconfirmed.           |
| Confirmed net / Estimated total | Confirmed time requires complete verifiable evidence. Estimated total already includes confirmed time; never add them. |
| Correction                      | Reasoned changes to a specified record. Request, review decision and effective record are distinct.                    |
| Leave registration              | Personal group leave type, period/reason. Registration neither approves leave nor changes attendance.                  |

`GET /api/v1/attendance/daily-headcount` 以群組及 Asia/Taipei 工作日期查詢。後端核驗當下群組成員資格，只回傳人數與查詢時間。每位有一筆當天開始的班次的人計一次；跨夜班計在上班日。在規模上限或查詢失敗時回傳不可用，日誌顯示暫無資料。此人數與實際施工名單分開，查詢不寫入出勤或日誌。

#### 工時試算與休息確認

- 09:00～18:00 的出勤為 540 分鐘。休息待確認時暫估 540 分鐘，即使已有休息區間也先保留整段。確認休息 60 分鐘後，已確認工時與暫估合計均為 480 分鐘，出勤仍為 540 分鐘。暫估僅供顯示，不得作為薪資結算依據。

- Go 核心以 ConfirmedNetMinutes 表達已確認淨工時，以 EstimatedTotalMinutes 表達含已確認部分的暫估總計；兩者不可相加。HTTP adapter 明確映射到既有 Minutes／EstimatedMinutes，不改 API 欄位、Firestore 文件或工時計算規則。

#### 群組出勤統計與漏下班查詢

- 這是按指令查詢的最小版本，沒有背景排程、固定時間推播或全群催打卡。群內訊息對所有成員可見，因此看板不顯示姓名、座標或個別明細；本人檢查只回覆本次查詢者是否有未結束班次，不公開上班時間。

- 「現在下班」沿用原有短效連結、LINE本人／群組成員驗證、定位與交易寫入；開啟按鈕本身不會直接下班。記錄的是後端目前時間，不是推測的昨日下班時間。若是過去漏打，應從「補卡」入口或私訊「出勤紀錄」選擇原班次提出申請，不用現在下班來冒充過去時間。

- 連結與既有打卡卡片同樣允許原群組成員使用，但每人只能操作自己的班次；轉傳不會取得查詢者的班次操作權限。不是固定指向某一名員工的補登連結。

- 同日下班多次仍只計一人。下班後再次上班時，以目前活動班次判定上班中或休息中。

- 統計來自打卡紀錄，不是LINE即時成員名冊、排班、實際在場人數或缺勤統計。已離群者若仍有未結束班次，也可能出現在紀錄統計中；請先處理該班次。沒有打卡不能推論缺勤。「未結束」不自動等於確定漏打，第一版沒有班表或逾時判定。

#### 請假與重送

- 請假可直接送出，無須取得定位。

- 假別為事假、病假、特休、其他。理由必填，最多500字；結束須晚於開始，單筆期間最多366天，開始年份限制2000至2100。允許登記過去時段，不計算應到日或可用假額。

- 第一版僅登記，不代表核准。 沒有審核、扣假、撤回、通知或自動發布群組結果；請另行聯絡主管確認。請假不改寫打卡、工時或更正資料，不以假單推定出勤。理由及假別不回傳群聊。

- GET /api/v1/attendance/leaves：登入本人最近20筆登記，按建立時間遞減，不代表完整歷史列表。

- 沿用既有 Cookie Session／Bearer 認證、CSRF 與 OpenAPI 請求驗證。後端以 LINE API 確認原群組成員，只有200才允許送出；非成員拒絕，API故障不寫入。

- 同一本人的 requestKey 在相同內容重試時回原登記；不同內容回409。前端在結果未知時鎖住草稿並重試原內容；成功後才可明確建立另一筆。

- 一般側欄入口供查閱本人紀錄；持群組連結才顯示登記表單。伺服器判定連結過期或失去成員資格後停止送件。回應逾時不代表失敗，先重新載入本人紀錄。頁面重開、連結過期後，應先確認最近紀錄再重新填寫；第一版不保存跨頁草稿，也不提供語意重複／時段重疊的自動拒絕。

[請假契約](../../api/contract/attendance/leave.yaml)

[打卡預檢、出勤月報與補正](#打卡預檢出勤月報與補正) · [Attendance 實作](../../backend/internal/business/attendance/)

### 出勤補正審核

補正清單及審核詳情回傳目前查詢身分可執行的操作。本人清單的待審與過期申請可撤回。審核者可核准待審申請，也可駁回待審或過期申請。畫面依 `canApprove`、`canReject`、`canCancel` 顯示操作；送出後仍在交易內核對資格與最新資料。

[補正契約](../../api/contract/attendance/corrections.yaml) · [審核契約](../../api/contract/attendance/approvals.yaml)

## 資料、事件與一致性

- **Data**。出勤、嘗試及收據的用途見預檢與重試規則。
- **Event**。打卡及補正以領域紀錄供查詢與稽核。本頁未定義獨立對外事件。
- **Consistency**。交易內核對資格、狀態與重送鍵，避免重複記錄。

## 介面、依賴與時序

- **Interface**。HTTP、LINE 與公開定位診斷的入口分別見清冊。
- **Sequence**。驗證入口與本人資格 → 檢查定位及打卡內容 → 提交或核對既有結果。

### Context Mapping — 上下文映射

箭頭由資料或決策的提供方指向使用方。

```mermaid
flowchart LR
  n0["Identity"]
  n1["Attendance"]
  n2["LINE"]
  n0 -->|"本人識別"| n1
  n2 -->|"群組與操作情境"| n1
```

| 提供方   | 使用方     | 交換的資料或決策 |
| -------- | ---------- | ---------------- |
| Identity | Attendance | 本人識別         |
| LINE     | Attendance | 群組與操作情境   |

[領域實作](../../backend/internal/business/attendance/) · [消費端介面](../../backend/internal/business/attendance/internal/application/port/) · [服務接線](../../backend/internal/bootstrap/attendance.go)

### 契約與驗證入口

[HTTP 契約](../../api/contract/attendance/punch.yaml) · [實作與測試](../../backend/internal/business/attendance/internal/adapter/http/)

### 操作與呼叫端清冊

打卡、本人紀錄、補正、審核及請假的 HTTP 呼叫端列在 `operations[].consumers`。`attendance.worktime` 提供紀錄契約共用的工時型別。群組指令與看板見 `lineDispatch` 的 `attendance.punch` 及 `events` 的 `attendance.board`。

公開定位診斷單獨列在 `diagnostics`。診斷回應只確認定位樣本的格式與時間，不授予打卡資格。[公開定位診斷](../architecture/integration.md#公開定位診斷端點)

能力鍵為 `attendance.punch`、`attendance.records`、`attendance.corrections`、`attendance.approvals`、`attendance.leave`、`attendance.worktime`、`attendance.board`。[契約清冊](../../api/contract/capabilities.json)

### 從公開契約追到業務實作

| 能力                     | 契約                                                         | 傳輸介面                                                                                          | 業務規則或用例                                                                           |
| ------------------------ | ------------------------------------------------------------ | ------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------- |
| `attendance.approvals`   | [請求與回應](../../api/contract/attendance/approvals.yaml)   | [入口](../../backend/internal/business/attendance/internal/adapter/http/attendance_correction.go) | [核心](../../backend/internal/business/attendance/internal/domain/policy/review.go)      |
| `attendance.corrections` | [請求與回應](../../api/contract/attendance/corrections.yaml) | [入口](../../backend/internal/business/attendance/internal/adapter/http/attendance_correction.go) | [核心](../../backend/internal/business/attendance/internal/domain/service/correction.go) |
| `attendance.leave`       | [請求與回應](../../api/contract/attendance/leave.yaml)       | [入口](../../backend/internal/business/attendance/internal/adapter/http/leave.go)                 | [核心](../../backend/internal/business/attendance/internal/domain/entity/leave.go)       |
| `attendance.punch`       | [請求與回應](../../api/contract/attendance/punch.yaml)       | [入口](../../backend/internal/business/attendance/internal/adapter/http/attendance_launch.go)     | [核心](../../backend/internal/business/attendance/internal/application/port/punch.go)    |
| `attendance.records`     | [請求與回應](../../api/contract/attendance/records.yaml)     | [入口](../../backend/internal/business/attendance/internal/adapter/http/records.go)               | [核心](../../backend/internal/business/attendance/internal/application/port/store.go)    |
| `attendance.worktime`    | [請求與回應](../../api/contract/attendance/worktime.yaml)    | [入口](../../backend/internal/business/attendance/internal/adapter/http/records.go)               | [核心](../../backend/internal/business/attendance/internal/domain/service/worktime.go)   |

## 驗收案例與待決事項

以工時計算測試核對跨午夜班次與休息規則，再依本頁的預檢及補正規則檢查 HTTP 結果。[工時計算測試](../../backend/internal/business/attendance/internal/domain/service/worktime_test.go)

請假 HTTP 授權已在本機以 Firestore Emulator 與 LINE 群員測試替身驗證。同一請求在取得群員資格前遭拒，取得資格後可建立，撤權後重送遭拒且本人仍可讀取自己的紀錄。缺少 Firestore 審核資格時，審核群組端點回傳 403。[請假 HTTP 測試](../../backend/internal/business/attendance/composition/attendance_authorization_test.go)

### 規則驗收對照

| 情境                 | 預期結果                                                                                     | 證據或完成條件                                                                                                                                                                                             |
| -------------------- | -------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 打卡憑證與請求範圍   | 入口綁定原群組。同一使用者交換同一入口取得相同 request ID，不同使用者取得各自的 request ID。 | [測試原始碼](../../backend/internal/business/attendance/internal/adapter/firestore/attendance_integration_test.go)中的 `TestLaunchExchangeIsStableAndScoped`                                               |
| 補正與核准           | 提交後原紀錄維持不變，核准後才形成有效版本。                                                 | [測試原始碼](../../backend/internal/business/attendance/internal/adapter/firestore/attendance_integration_test.go)中的 `TestAttendanceCorrectionRoundTrip`                                                 |
| HTTP 請求與資料驗證  | 無效請求在寫入前遭拒，回應使用正式 DTO。                                                     | [測試原始碼](../../backend/internal/business/attendance/internal/adapter/http/contract_validation_test.go)中的 `TestContractRejectsInvalidRequestsBeforeStore`、`TestAttendanceResponsesConformToContract` |
| 正式 LINE 打卡與請假 | 從群組入口開啟 MINI App。越權時無有效出勤寫入，重送相同登記不增加第二筆。                    | **待正式驗收**。需測試群組及正式渠道。                                                                                                                                                                     |

## 第二階段目標：補正審核入口

現況、前置依賴與驗收條件見[開發清單](model/delivery_plan.md)。下列操作為第二階段目標。

### D28

**出勤補正審核**　入口標示「出勤補正審核」，pending 才能做相符決定。沿用 Attendance 檢核群組、獨立審核者與原班次。請假線下確認與 Project 驗收分屬原流程。

**不適用／等價轉譯。** GitHub 的 PR review 涉及程式合併；出勤補正決定會改變有效班次，只允許該群獨立審核者，不能改採任一庫管理者核准。

沿用 getAttendanceCorrectionReview、approveAttendanceCorrection、rejectAttendanceCorrection。此處採本產品的群組出勤規則。
