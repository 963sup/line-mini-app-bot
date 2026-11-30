# 用例與應用服務

先描述可驗收的用例，再安排可信輸入、規則、保存及結果。以下為假設性示例。

<a id="application-service"></a>

## 應用服務（Application Service）

Application Service 執行一個明確用例，安排取得事實、領域決策、保存及結果回傳。它可以是函數、具名命令處理器或服務方法，不要求特定框架。

### 責任與流程

1. 接收 Adapter 轉換的命令及可信 Actor，驗證必要的用例輸入。
2. 透過 Port 取得資源、資格及版本，協調授權與業務政策。
3. 呼叫模型、Factory 或 Domain Service 執行領域決策。
4. 依一致性需求保存結果、冪等收據與稽核。
5. 明確區分資料提交與外部通知的結果。

具體角色政策與合法狀態轉換應有自己的模型擁有者，不能因為用例需要協調，就將所有業務判斷改寫進 Application。HTTP status、JSON 格式與資料庫 document 也不屬於用例。

### 設計例子

接受成員邀請的用例，須協調登入者、邀請、目前管理資格、上層資格、合法轉換與提交。HTTP 與 Webhook 可以驅動同一用例，各自保留認證來源與呈現格式；新增入口不能繞過相同政策。

### 設計產出與核對

列明 Actor、Resource、Action、Authority、前置條件、讀寫集合、版本、防重與結果。

<a id="use-case"></a>

## 用例（Use Case）

描述參與者意圖、前置條件、成功結果與失敗分支的操作。

先寫可驗收的結果，再定入站契約、授權與交易。工作佇列也可驅動同一用例，並依訊息契約驗證呼叫來源。

<a id="command"></a>

## 命令（Command）

應用層接收的變更意圖，可能被接受或拒絕。

具名輸入及拒絕語意，定義預期版本與[冪等契約](consistency.md#idempotency)。

AcceptInvitation 指定目標邀請，InvitationAccepted 表示已發生的事實。

<a id="domain-command"></a>

## 領域命令（Domain Command）

用領域語言表達要模型嘗試執行的意圖，可由方法參數承載。

保留模型決策所需的值與事實，請求追蹤和交易編排由應用層處理。

用例接收重試鍵後，將已驗證接受者和時間交給 Invitation.Accept。

<a id="query"></a>

## 查詢（Query）

取得資訊且不改變業務狀態的用例。

定義可見性、分頁與資料鮮度；讀模型可直接投影所需欄位。

查詢邀請列表可讀投影，若投影落後則以契約揭露時效。以命令、查詢命名可澄清用例意圖。需要獨立讀寫模型時再評估 [CQRS](advanced_patterns.md#cqrs)。
