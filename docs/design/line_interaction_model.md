---
status: implemented
owner: LINE integration
---

# LINE 使用者旅程

本文件說明使用者如何從私聊或群組進入 MINI App、完成業務操作並確認結果。呈現規則見[互動標準](../standards/line_interactions.md)，渠道驗證與用例接線見[LINE 技術整合架構](../architecture/line.md)。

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

群組入口先解析本人可見的連結，再開啟對應資源；尚未連結時可進入設定頁。[連結授權](authorization.md#聊天室連結授權) · [聊天室設定人](../operations/configuration.md#聊天室設定人)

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

聊天可用指令及 Flex 使用條件分別見[指令參考](line_commands.md)與[互動標準](../standards/line_interactions.md)。LIFF 登入、裝置上的 Rich Menu／Flex 開啟與真實訊息交付須另以測試帳號驗收。
