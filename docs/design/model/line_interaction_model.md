---
status: implemented
owner: LINE integration
---

# LINE 使用者旅程

本文件說明使用者如何從私聊或群組進入 MINI App、完成業務操作並確認結果。呈現規則見[互動標準](../../standards/line_interactions.md)，渠道驗證與用例接線見[LINE 技術整合架構](../../architecture/line.md)。

## 從聊天室到正式操作

```mermaid
flowchart TD
  dm["1:1 聊天室：Rich Menu／個人導覽"] --> session
  group["群組：Flex 協作入口"] --> session
  subgraph app["LINE MINI App"]
    session["恢復本人 Session；首次使用時透過 LIFF 登入"] --> entry{"依開啟的入口顯示畫面"}
    entry -->|個人入口| home["首頁／企業／組織／團隊／儲存庫／個人設定"]
    home --> teams["企業或組織 → 團隊 → 成員"]
    home --> repo["儲存庫清單 → 開啟或建立儲存庫"]
    entry -->|群組入口| setup["設定群組連結頁"]
    setup --> resolve["分別向後端查詢本群組可見的 Team、Repository"]
    resolve -->|有可見的 Team| teams
    resolve -->|有可見的 Repository| repo
    setup -->|要設定連結| choose["選擇既有資源，或先建立資源"]
    choose -->|分人處理| consent["申請或核准跨人員連結"]
    choose -->|同一人具雙側資格| manage["團隊管理區／儲存庫詳情 → 更新聊天室連結"]
    consent -->|聊天室已同意| manage
    teams --> submit["提交成員操作"]
    repo --> submitRepo["提交儲存庫操作"]
    manage --> result["依後端結果顯示完成、拒絕、衝突或待確認"]
    submit --> result
    submitRepo --> result
  end
```

群組入口帶入聊天室情境。MINI App 只顯示後端允許本人讀取的資源；找不到可見連結時仍可使用設定入口。個人使用者可直接使用個人儲存庫。申請編號如何在三個人的畫面間交接，見[分人核准時序](#分人核准與解除)。

## 聊天室與業務資源

同一聊天室最多連結一個 Team 和一個 Repository，每個資源同時最多連結一個聊天室。兩條連結可獨立建立及解除；聊天室離線後保留連結與業務資料。所有權與管理關係見[資源關係圖](resource_model.md#資源關係圖)。

群組入口先解析本人可見的連結，再開啟對應資源；尚未連結時可進入設定頁。[連結授權](../authorization.md#聊天室連結授權) · [聊天室設定人](../../operations/configuration.md#聊天室設定人)

設定頁分別顯示 Team 與 Repository 的查詢進度。查無結果或本人不可見時，顯示「目前沒有你可開啟的本群組」資源，兩種情況共用相同提示。其他查詢失敗可就該項重試。

從群組建立 Repository 採兩個可分別確認的步驟。成功建立後開啟已有永久 ID 的資源，再確認群組連結；第二步失敗時，已建立的資源可再次開啟。群組名稱、前端傳入的 ID 與使用者的導覽偏好均不授予資格。

### 分人核准與解除

已有 Team 或 Repository 時，以下是三位使用者分別操作 MINI App 的流程。每人以自己的 LINE 身分建立或恢復 Session；瀏覽器寫入使用 Session Cookie 與 CSRF token。兩側資格屬於同一人時，可直接從資源管理表單提交。

```mermaid
sequenceDiagram
    actor U as 群員
    actor O as 指定聊天室設定人
    actor M as 資源管理者
    participant A as MINI App（各自的 Session）
    participant B as 後端 API
    participant L as LINE 群組資格查詢
    participant F as Firestore

    U->>A: 群組設定頁 → 提出連結申請，填資源種類與 ID
    A->>B: setGroupBindingRequest（request）
    B->>L: 查驗申請人目前在群內
    B->>F: 保存申請與目標
    B-->>A: 204，申請已記錄
    A-->>U: 顯示申請編號及交接提示
    U-->>O: 私下交付編號、資源種類與 ID
    O->>A: 同一群組設定頁 → 以聊天室設定人核准
    A->>B: setGroupBindingRequest（approve）
    B->>L: 查驗設定人目前在群內
    B->>F: 核對指定與目標，記錄同意及指定版本
    B-->>A: 204，聊天室側已同意
    A-->>O: 顯示交給資源管理者的編號
    O-->>M: 私下交付已核准的編號
    M->>A: 團隊管理區或儲存庫詳情 → 填申請編號與群組 ID，提交連結
    A->>B: setTeamLineBinding 或 setRepositoryLineBinding
    B->>F: 核對管理權、目前綁定及申請，辨識須驗證的設定人
    B->>L: 重新查驗該設定人的群組資格
    alt 資格有效且交易重查通過
        B->>F: 原子更新連結、消耗指定並保存收據
        B-->>A: 204，連結完成
        A-->>M: 顯示已完成，可查詢目前連結
    else 資格不符或狀態衝突
        B-->>A: 拒絕或衝突
        A-->>M: 顯示拒絕或衝突的原因
    end
```

若提交後網路中斷，重試原操作以核對收據。申請有效 24 小時；目標或設定人異動時重新申請。管理者可在 Bot 離群後解除。

## 日常操作與恢復

| 使用者目的       | 入口與條件                                             | 完成結果與下一步                             |
| ---------------- | ------------------------------------------------------ | -------------------------------------------- |
| 首次使用個人資源 | 私聊開啟 MINI App，恢復 Session 或登入                 | 首頁選個人庫；可直接建立，由本人管理         |
| 開始組織協作     | 建立組織，Owner 私聊發邀，受邀者用本人帳號接受         | 進入可見組織；邀請過期時請現任 Owner 重發    |
| 進入團隊或儲存庫 | 群組卡帶入聊天室，後端查本人資格與綁定                 | 可見時進資源；無可見連結時提供設定入口       |
| 日常查詢或編輯   | 從資源頁選操作，後端逐次驗權                           | 提交後重讀；版本衝突時重新載入再決定         |
| 交接、退出與撤權 | 組織 People 或團隊管理頁選對象；Owner 退出前須完成交接 | 依新資格重新讀取清單；原導覽連結亦須重新驗權 |
| 更換聊天室       | 現任資源管理者解除連結，再為目標群組取得指定與同意     | 原資源及業務紀錄保留；解除成功後可連結新群   |

聊天可用指令及 Flex 使用條件分別見[聊天指令](#聊天指令)與[互動標準](../../standards/line_interactions.md)。LIFF 登入、裝置上的 Rich Menu／Flex 開啟與真實訊息交付須另以測試帳號驗收。

## 聊天指令

在與官方帳號的私聊或有 Bot 的群組輸入下列文字。指令表依目前程式碼整理；線上可用性仍取決於部署版本、渠道設定與使用者權限。

### 私聊與群組

| 指令                    | 用途                                                                           |
| ----------------------- | ------------------------------------------------------------------------------ |
| `選單`、`功能`、`/menu` | 私聊回覆個人功能的 Quick Reply；群組提供出勤與協作入口，尚未連結時可進入設定。 |
| `/help`                 | 依聊天來源提供與「功能」相同的說明或入口。                                     |
| `/miniapp`              | 取得 MINI App Buttons Template。已設定網頁入口時支援桌面替代連結。             |

[導航指令實作](../../../backend/internal/transport/line/navigation/events.go) · [訊息與快捷選單實作](../../../backend/internal/transport/line/navigation/menu.go)

### 群組

| 指令                 | 用途                                                                                 |
| -------------------- | ------------------------------------------------------------------------------------ |
| `打卡`               | 開啟本群的上班、下班、休息開始、休息結束及確認休息選項，再依提示進行本人驗證和定位。 |
| `出勤`               | 查看本群上班中、休息中與今日已下班的紀錄統計。                                       |
| `漏下班`、`下班提醒` | 查詢發話者在本群是否有未結束班次。                                                   |
| `補卡`               | Quick Reply 顯示「補卡」；申請遺漏的上班、下班或整班紀錄。核准前有效紀錄不變。       |
| `更正`               | Quick Reply 顯示「更正」；先選擇既有出勤紀錄，再申請修改錯誤時間。                   |
| `請假`               | Quick Reply 顯示「請假」；取得本群請假表。送出後可查本人登記，主管確認另行辦理。     |
| `摘要`               | Quick Reply 顯示「摘要」；摘要最近 24 小時的群聊，最多 100 則。                      |

直接輸入 `上班`、`下班`、`休息開始`、`休息結束` 或 `確認休息` 會收到操作引導。出勤只在完成 `打卡` 選單中的驗證流程後寫入。群組也可分享位置查天氣，這是位置訊息操作。

[出勤指令實作](../../../backend/internal/business/attendance/internal/adapter/line/attendance.go) · [摘要指令實作](../../../backend/internal/business/summary/internal/adapter/line/commands.go) · [出勤規格](../attendance.md#領域規則)

### 私聊

| 指令                                                    | 用途                                                                          |
| ------------------------------------------------------- | ----------------------------------------------------------------------------- |
| `出勤紀錄`                                              | 查看本人出勤，依畫面選群組與月份。                                            |
| `出勤紀錄 1`                                            | 依本人群組清單的編號選擇群組，再選月份。                                      |
| `我的工程`                                              | 查詢本人可存取的工程儲存庫及入口。                                            |
| `建立組織`、`建立企業`                                  | 開始建立流程，五分鐘內回覆名稱；流程中可輸入 `取消`。企業建立須符合開通資格。 |
| `邀請加入 組織ID 帳戶名稱`                              | 有組織邀請權限時產生邀請碼。                                                  |
| `邀請庫協作 儲存庫ID 帳戶名稱 角色`                     | 具儲存庫邀請權限者可建立具名協作邀請，受邀者可在私訊或 MINI App 回覆。        |
| `接受邀請 邀請碼`、`拒絕邀請 邀請碼`、`撤銷邀請 邀請碼` | 指定受邀者可接受或拒絕，具管理資格者可取消。                                  |

[工程入口實作](../../../backend/internal/business/repository/internal/adapter/line/my_engineering.go) · [建立流程實作](../../../backend/internal/business/organization/internal/adapter/line/creation_line.go) · [邀請指令實作](../../../backend/internal/business/membership/internal/adapter/line/invitations.go)

「物件範本」回覆個人範本庫的 Mini App 連結。開啟後沿用登入流程，套用時核對目標儲存庫權限。[物件範本規格](../object.md#領域規則)

## 聊天室選單

私聊可透過 Rich Menu 開啟「上班、支援、下班」情境入口及 MINI App。群組的「請假」指令可開啟本群請假表。群組可用「功能」或已設定的選單貼圖開啟本群入口，首次可回覆的 Bot 入群事件另顯示協作卡。

[選單發布架構](../../architecture/line.md#rich-menu-發布) · [選單定義](../../../backend/internal/business/attendance/internal/adapter/line/rich_menu.go)

Compact 選單尺寸為 2500 × 250，左側展開上班頁，右側開啟 MINI App。展開後上方切換上班、支援與下班情境，中間執行該情境的主要操作。點目前分頁會顯示個人功能 Quick Reply，底部可收合或開啟首頁。[選單定義](../../../backend/internal/business/attendance/internal/adapter/line/rich_menu.json)

## 操作名稱與 action

下表列出各入口的核准顯示名稱。

| 功能             | 顯示名稱 | 命令或 action                    |
| ---------------- | -------- | -------------------------------- |
| 個人出勤歷史     | 我的出勤 | `出勤紀錄`／`attendance-history` |
| 群組出勤統計     | 出勤     | `出勤`                           |
| 打卡操作選擇     | 打卡     | `打卡`                           |
| 開始上班         | 上班     | `clock-in`                       |
| 結束下班         | 下班     | `clock-out`                      |
| 開始休息         | 休息開始 | `break-start`                    |
| 結束休息         | 休息結束 | `break-end`                      |
| 確認本班休息紀錄 | 確認休息 | `confirm-rest`                   |
| 支援作業指引     | 支援     | `support`                        |
| 請假表單         | 請假     | `請假`                           |
| 補卡表單         | 補卡     | `補卡`                           |
| 既有班次更正     | 更正     | `更正`                           |
| 群聊摘要         | 摘要     | `摘要`                           |
| 組織建立         | 建立組織 | `建立組織`                       |
| 企業建立         | 建立企業 | `建立企業`                       |
| MINI App         | MINI App | `miniapp`                        |
