# 平台帳號與外部身分

## 目標、需求與範圍

- **Objective**。讓同一人的可信外部身分解析為穩定的站內帳號。
- **Requirements**。跨 MINI App、HTTP 及 LINE 維持站內 ID，並維護瀏覽器 Session。

### Bounded Context — 單一界限上下文

| 責任面向 | 本領域的界定                                                     |
| -------- | ---------------------------------------------------------------- |
| 業務目的 | 讓同一人的可信外部身分解析為穩定的站內帳號。                     |
| 責任分界 | Identity 擁有帳號、外部綁定和 Session。Membership 管理參與資格。 |

用例流程：建立瀏覽器工作階段。

```mermaid
flowchart TD
  input["LINE 憑證與可信供應者設定"] --> decision{"憑證有效且站內帳號可用？"}
  decision -->|是| accept["解析站內 UserID 並發行 Session"]
  decision -->|否| reject["拒絕建立工作階段"]
```

### 可探索個人檔案（提案）

參考 GitHub 的帳號名稱與個人檔案，已登入者可用唯一的站內 `@handle` 或顯示名稱找到使用者。平台 UserID 維持身分與關聯的穩定鍵，handle 用於辨認與導覽。handle 更名、舊連結及保留字依[個人檔案目標](#d24)。LINE 識別與電子郵件不納入公開檔案。

本人從個人設定開放或撤回檔案。Identity 保存可見性、版本與變更紀錄，並分別提供給 Search 的摘要和個人檔案頁的唯讀查詢。首版預設私人，開放範圍為已登入者。個人檔案若列出擁有的儲存庫，每一筆仍依 Repository 可見性判定。驗收涵蓋同名、handle 衝突、非本人寫入遭拒及撤回後舊結果與舊連結重新驗權。 [Search](search.md)

探索相關的狀態轉換與事件見 [Explore 可見性提案](explore.md#探索可見性提案)及[主題與可見性異動提案](explore.md#探索可見性與主題異動提案)。

## 主體、資源與所有權

### Ubiquitous Language — 通用語言

| 領域用語    | 在本頁的意思               |
| ----------- | -------------------------- |
| 站內 UserID | 平台帳號的穩定識別         |
| 外部綁定    | 供應者身分與站內帳號的對應 |
| Session     | 已驗證帳號的工作階段       |
| issuer      | 簽發外部憑證的來源         |
| subject     | 供應者用來識別帳號的主體值 |

- **Actor**。已驗證的 LINE 使用者、瀏覽器使用者及具名服務主體。
- **Resource**。站內 UserID、外部 issuer/provider/subject 綁定與 Session。

### 目的、主體與資源

Identity 讓同一使用者跨入口取得穩定的內部 UserID。UserID 由平台配置且不可重用。Actor 為已解析的使用者或具名服務主體，服務帳戶不自動建立 User。使用者擁有其帳號，Identity 是帳號與 ExternalIdentity 綁定的唯一寫入者。Membership 另管參與關係。

## 操作、流程與授權

- **Behavior**。解析或建立帳號，提供本人資料，建立、續期或撤銷 Session。
- **Workflow**。入口驗證外部憑證並解析站內帳號，取得 Session 後再次核對帳號狀態。
- **Authorization**。外部聲明須由可信入口證實。Cookie 寫入依 CSRF 規則驗證。

### 操作、授權與狀態

Adapter 驗證 LINE token 或 Webhook，以可信的 issuer、provider 與 subject 解析站內 UserID。LINE user ID 是外部 subject。首次登入可建立 active 帳號，不依名稱、電子郵件或跨 provider 的相同字串自動合併。停用帳號即使持有尚有效的 Session，也無法執行業務操作。Identity 管理瀏覽器 Session 的生命週期，並在 HTTP 入口核對 CSRF。LINE Webhook 由傳輸層驗簽。

後續若加入自助綁定，須同時證明目前帳號及新身分控制權，並禁止解除最後一個可登入身分。在清冊登錄正式操作、稽核契約及驗收前，這些條件屬設計要求。

## 業務規則、狀態與例外

- **Business Rules**。不同 provider 的外部身分隔離，站內 ID 保持穩定。
- **State**。有效、停用帳號與有效、過期、撤銷 Session 各自判定。
- **Lifecycle**。帳號首次解析可建立。瀏覽器 Session 從發行、續期到過期或撤銷。
- **Exception**。失效憑證、停用帳號或失效 Session 都不能取得有效業務身分。

## 資料、事件與一致性

- **Data**。身分綁定及 Session 各自保存，站內 ID 供其他領域參考。
- **Event**。帳號及首次綁定屬資料異動。自助綁定、解除及停用的稽核要求見下節。
- **Consistency**。首次建立和外部綁定同交易。每次用 Cookie 時重查有效帳號。

### 契約、事件與一致性

HTTP 與 LINE 分派皆接線至 `ResolveAccount`，再由 LINE 帳號 adapter 的 `Resolve` 呼叫 `ResolveOrCreate`。帳號與首次唯一綁定在同一交易建立，競爭建立只產生一個帳號。Membership 管理成員資格及角色。Identity 的 Session 服務透過自己的持久化介面建立、續期及撤銷瀏覽器 Session。[HTTP 帳號解析](../../backend/internal/business/identity/internal/adapter/http/identity.go) · [LINE 帳號解析](../../backend/internal/business/identity/internal/adapter/line/accounts.go) · [Session 實作](../../backend/internal/business/identity/internal/application/session/session.go)

後續的身分綁定、解除與停用操作，如對外提供，須在提交後留下時間及操作者紀錄，憑證不得寫入稽核。

## 介面、依賴與時序

- **Interface**。本人、設定及 Session HTTP 操作和 LINE 身分接線見清冊與架構。
- **Sequence**。驗證外部憑證 → 解析站內帳號 → 發行 Session 或轉交已解析主體。

### Context Mapping — 上下文映射

箭頭由資料或決策的提供方指向使用方。

```mermaid
flowchart LR
  n0["LINE"]
  n1["Identity"]
  n2["Membership"]
  n3["Enterprise"]
  n0 -->|"供驗證的外部身分憑證"| n1
  n1 -->|"成員關係使用的站內 UserID"| n2
  n1 -->|"治理操作者的站內識別"| n3
```

| 提供方   | 使用方     | 交換的資料或決策          |
| -------- | ---------- | ------------------------- |
| LINE     | Identity   | 供驗證的外部身分憑證      |
| Identity | Membership | 成員關係使用的站內 UserID |
| Identity | Enterprise | 治理操作者的站內識別      |

[領域實作](../../backend/internal/business/identity/) · [服務接線](../../backend/internal/bootstrap/identity.go)

### 實作進度與切換條件

認證層已使用 Principal 表達驗證結果。Identity 的 Firestore adapter 可依 issuer、provider、subject 在同一交易建立平台 UUID 帳號與唯一外部綁定，或解析既有 active 帳號。Mini App、瀏覽器 Session 與已驗簽的 LINE 事件使用同一解析器。簽發與續期在寫入交易內讀取已解析站內帳號的狀態，停用即拒絕。輪換瀏覽器 Session 時，交易只撤銷同渠道的舊 Session。建立與續期 Session 回傳平台 UUID，每次以 Cookie 存取時重查 active 帳號。[設定範圍](../operations/configuration.md#identity-雙入口驗證)

登入 channel audience 用於驗 token；LINE provider 是不同欄位，需由可信的部署配置對應。相同 provider 下的 Mini App 與 Messaging API 可解析同一人。[LINE user ID 語意](https://developers.line.biz/en/docs/messaging-api/getting-user-ids/)

Emulator 案例已涵蓋同一外部身分並行首次登入、同 subject 不同 provider，以及解析已停用帳號時拒絕。跨入口案例以測試 token 驗證回應與已簽章的 webhook 核對同一帳號；停用後兩端拒絕，恢復後接受邀請才建立成員資格。[跨入口驗收](../../backend/internal/bootstrap/identity_test.go) · [帳號解析測試](../../backend/internal/business/identity/internal/adapter/firestore/accounts_test.go)

開發期以新建資料驗收平台 UserID。業務端以平台 UUID 識別本人、會員、Owner 與 Creator；LINE 群員查詢與推播使用對應 provider 的 LINE user ID。舊開發資料的搬遷、回填及還原均不在交付範圍。

### 操作與呼叫端清冊

`identity` 對應 MINI App 設定、本人資料、Session 建立、續期與撤銷。呼叫端見 `operations[].consumers`。LINE Webhook 的帳號轉譯在業務分派之前執行。

能力鍵為 `identity`。[契約清冊](../../api/contract/capabilities.json)

## 驗收案例與待決事項

核對同一外部身分跨入口一致、停用後拒絕及 Session 到期和撤銷。[Session 測試](../../backend/internal/business/identity/internal/adapter/firestore/session_store_test.go)

Session 建立、本人資料讀取、續期與撤銷已有本機 HTTP 與 Firestore Emulator 驗收紀錄。案例涵蓋同通道憑證旋轉、停用與解除重綁、錯誤 CSRF、拒絕後版本不變，以及撤銷後拒絕讀取與續期。[Session 驗收紀錄](../workflows/authorization_acceptance.md#session-http-與交易證據)

### 驗收

同一已驗身分從 HTTP 與 LINE 得到相同 ID；兩個不同 provider 的相同 subject 保持區隔；搶綁同一外部身分只成功一次；停用者使用舊 Session 不能寫入。以新建帳號、會員與資源驗證 Actor、Creator 與 Owner 的識別一致。[現行入口](../architecture/identity.md)

### 規則驗收對照

| 情境           | 預期結果                                                                        | 證據或完成條件                                                                                                                        |
| -------------- | ------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------- |
| 跨入口帳號對應 | 以同一可信 LINE 身分走 HTTP 與已簽章 Webhook，取得同一站內 ID。停用後兩端拒絕。 | [測試原始碼](../../backend/internal/bootstrap/identity_test.go)中的 `TestMiniAppAndInvitationShareAccount`                            |
| 外部綁定一致性 | 同一外部身分並行首次登入維持單一帳號，同 subject 的不同 provider 保持隔離。     | [測試原始碼](../../backend/internal/business/identity/internal/adapter/firestore/accounts_test.go)中的 `TestResolveOrCreate`          |
| Session 失效   | 到期與撤銷後拒絕載入 Session。                                                  | [測試原始碼](../../backend/internal/business/identity/internal/adapter/firestore/session_store_test.go)中的 `TestRevocationAndExpiry` |

## 第二階段目標：檔案與偏好

現況、前置依賴與驗收條件見[開發清單](model/delivery_plan.md)。現行 MINI App 可從「個人設定」更新檔案與顯示偏好。

公開 handle 採小寫 ASCII 英數與單一連字號分段，1 至 39 字元。所有路由固定段、保留別名禁止註冊。交易同時寫唯一名稱索引與 profile revision。私人帳號的舊名也不得被另一人取得。無舊偏好時沿用目前 UI 語系與顯示時區，新增設定採允許清單。

### D24

**個人檔案**　本人以版本更新唯一 handle、介紹及公開同意。預設私人，對外只給已登入者看核准欄位。關聯資源逐筆驗權。handle 變更保留舊名為同帳號別名。

**合理調整。** GitHub 的個人檔案與貢獻曝光有隱私設定。LINE 的工作身分可能連到真實姓名，因此公開檔案需本人同意，受眾限登入者；帳號別名保留是避免工作連結被新帳號接管的取捨。

`GET／PUT me/profile` 讀寫本人檔案。`GET profiles/{handle}` 以目前名稱或保留別名定位，重新核對讀者、帳號狀態和公開同意。[GitHub 產品參照](https://docs.github.com/en/account-and-profile/how-tos/profile-customization/setting-your-profile-to-private)

### D25

**帳戶設定**　以 /me 取得或更新語言、時區與檔案展示設定。驗證支援語系與 IANA 時區。通知訂閱另由 Notification 持有。既有帳號未設定時依產品預設呈現。

**等價轉譯。** 以本人身分管理偏好。語系與時區只影響呈現；出勤的業務時區與帳款計算維持來源規則。通知偏好由訂閱模型提供。

`GET／PATCH me/preferences`。省略保留原值，無效值整次不提交。[GitHub 產品參照](https://docs.github.com/en/account-and-profile/tutorials/personalize-your-profile)

### 本機驗收

Identity 在 Firestore 交易內保存名稱索引、本人檔案及版本紀錄。協作讀取以內部帳號鍵查詢目前署名；已登入讀者只會得到同意公開且仍有效帳號的 handle 與顯示名稱。匿名讀者取得的協作內容省略署名。歷史修訂採用當前公開名稱。已序列化而尚未開始傳送的協作回應，會在寫出前再次驗證憑證、庫權與所含署名；撤回後須重新讀取。[名稱與同意測試](../../backend/internal/business/identity/internal/adapter/firestore/profile_test.go) · [交付前撤權測試](../../backend/internal/bootstrap/repository_disclosure_test.go)

日期與時間顯示可選繁體中文或英文格式，以及有效的 IANA 時區，預設採台北時間。版本衝突保留表單內容。Firestore Emulator、實際 HTTP 及 Chromium 驗收涵蓋開放檔案、別名取回、隱私撤回、偏好重整與兩個分頁同時修改。[API 驗收](../../backend/internal/bootstrap/profile_test.go) · [瀏覽器旅程](../../backend/internal/bootstrap/testdata/profile_browser.py)
