# 通知

## 目標、需求與範圍

### Bounded Context — 單一界限上下文

| 責任面向 | 本領域的界定                                           |
| -------- | ------------------------------------------------------ |
| 設計狀態 | 提案                                                   |
| 業務目的 | 把已發生的業務結果傳給指定收件對象，追蹤個別發送結果。 |
| 責任分界 | 業務完成與通知送達是兩個可分別觀察的結果。             |

提案驗收流程：交付一次摘要通知。

```mermaid
flowchart TD
  input["目的地、穩定訊息識別、已生成摘要"] --> decision{"同一通知已有成功交付紀錄？"}
  decision -->|是| accept["沿用既有交付結果"]
  decision -->|否| reject["發送並記錄此次嘗試的成功、失敗或結果未明"]
```

## 主體、資源與所有權

### Ubiquitous Language — 通用語言

| 領域用語 | 在本頁的意思                 |
| -------- | ---------------------------- |
| 收件對象 | 指定使用者或聊天室           |
| 交付嘗試 | 一次對外發送操作             |
| 交付結果 | 渠道回覆或待確認的發送狀態   |
| 訊息識別 | 串起同一通知各次嘗試的穩定鍵 |

## 操作、流程與授權

交付一次摘要通知時傳入目的地、穩定訊息識別、已生成摘要。

## 業務規則、狀態與例外

判定條件：同一通知已有成功交付紀錄？符合時，沿用既有交付結果；另一條路徑為「發送並記錄此次嘗試的成功、失敗或結果未明」。

## 資料、事件與一致性

同一通知識別可有多次交付嘗試。結果未明時保留嘗試紀錄，避免誤報送達。

## 介面、依賴與時序

### Context Mapping — 上下文映射

以下為提案中的合作關係。

箭頭由資料或決策的提供方指向使用方。

```mermaid
flowchart LR
  n0["Summary"]
  n1["Notification"]
  n0 -->|"目的地與訊息識別"| n1
  n1 -->|"交付結果"| n0
```

| 提供方       | 使用方       | 交換的資料或決策 |
| ------------ | ------------ | ---------------- |
| Summary      | Notification | 目的地與訊息識別 |
| Notification | Summary      | 交付結果         |

[相關領域設計](summary.md)

## 驗收案例與待決事項

以相同輸入分別準備符合與不符合判定條件的案例，核對「沿用既有交付結果」與「發送並記錄此次嘗試的成功、失敗或結果未明」兩個可觀察結果。

## 第二階段目標：訂閱與收件匣

現況、前置依賴與驗收條件見[開發清單](model/delivery_plan.md)。下列操作為第二階段目標。

先判收件資格與訂閱模式，寫入收件匣才可排外送。送達狀態與 read 分開。未訂閱但明確被提及仍是收件理由，串層 muted 則不通知。送達不明依穩定鍵查結果，禁止透過第二個通知重送同一正文。推播預設只帶一般提示及需登入的連結。

訂閱關係唯一鍵還須含 channel、targetType 與 targetId；同庫同號但不同內容不會互相覆蓋。新帳號無明示訂閱時只收直接參與或被提及的活動。列表排序以最新事件時間及穩定 ID，收件者可以撤銷對已不可讀資源的訂閱；回應只確認本人設定，不回傳隱藏目標名稱。

### D47

**訂閱**　Notification 擁有 (user,target) 訂閱，庫可選 participating／watching，Issue 或 Discussion 串可選 watching／muted。串層 mute 優先。PUT 或 DELETE 本人訂閱，收藏與追蹤各自獨立。

**等價轉譯。** Watch 與個別討論串訂閱獨立於 Star。以 participating、watching、muted 表達本產品事件，GitHub 的 CI／release 訂閱在此無事件來源。

`PUT／DELETE me/subscriptions/{targetType}/{targetId}`。詳情顯示有效模式。[GitHub 產品參照](https://docs.github.com/en/rest/activity/watching)

### D48

**通知中心**　以 (recipient,eventId) 去重寫入理由集合、來源引用與 unread 狀態。本人可標 read、done，新的活動以新事件產生。列表、未讀數及外送各自重驗來源。

**等價轉譯。** 收件匣有收件者、原因及處理狀態。將同一事實的多個原因合併，外部 LINE 送達和站內已讀分開，避免失敗重送造成新通知。

`GET me/notifications`。`PATCH me/notifications/{id}` 傳 read／done。[GitHub 產品參照](https://docs.github.com/en/subscriptions-and-notifications/concepts/about-notifications)
