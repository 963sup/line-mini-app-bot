# 討論

## 目標、需求與範圍

- **Objective**。讓庫內成員以主題與留言保存協作對話。
- **Requirements**。提供有範圍的主題與留言讀寫及分頁。
- **Boundary**。Discussion 管理自身內容，Repository 管理庫權，Project 可引用主題。

Discussion 擁有工作庫內的討論主題與留言。

## 主體、資源與所有權

- **Actor**。有庫權的讀者、作者及編輯操作者。
- **Resource**。同庫 Discussion 與其留言，伺服器配置 ID、編號與作者。

## 操作、流程與授權

- **Behavior**。列出、讀取、建立與更新主題及留言。
- **Workflow**。選擇儲存庫與主題後讀取分頁，送出內容時使用對應的建立鍵或版本。
- **Authorization**。庫權與內容編輯權依操作核對，寫入時再驗證。

### 操作與責任邊界

存取依儲存庫範圍判定。建立以重送鍵保護，編輯須校驗版本。新增留言時，主題內容版本維持原值。

[領域規則](#領域規則) · [資源編號](data_model.md#儲存庫共用資源編號) · [留言契約](../../api/contract/discussion/comments.yaml)

## 業務規則、狀態與例外

- **Business Rules**。字數、本文格式及排序見領域規則。
- **State**。主題內容版本和留言更新分開。
- **Lifecycle**。主題與留言建立後各自更新，建立時保存穩定身分。
- **Exception**。無效游標、內容、版本或權限依契約拒絕。空搜尋頁仍可有下一頁。

### 領域規則

- 主題 title 去除首尾空白後 1–120 字元，body 最多 8000 字元；留言 body 去除首尾空白後 1–4000 字元。以 Unicode 字元計算。JSON 上限 65536
  bytes，不接受未知欄位；作者、ID、number、時間由伺服器取得。所有建立操作必須提供 Idempotency-Key，所有編輯操作必須提供 expectedVersion。

#### 討論與留言分頁

- 討論依共用 number 遞減，一頁掃描二十筆候選後依標題搜尋；允許空頁續查。留言依 createdAt 及 ID 遞增分頁，每頁二十筆；新增留言不改主題內容版本。兩者皆有範圍綁定游標，
  前端不以單頁資料推算總數。

[Discussion 實作](../../backend/internal/business/discussion/)

## 資料、事件與一致性

- **Data**。Discussion 擁有主題及留言，串接 Repository 共用編號。
- **Event**。本文件未定義外部通知，新增留言獨立於主題內容版本異動。
- **Consistency**。建立用重送鍵，更新校驗版本。游標限定查詢範圍。

## 介面、依賴與時序

- **Interface**。HTTP 操作、分類骨架與前端使用端見清冊。
- **Dependency**。Repository 提供庫權與編號，Label 提供標籤參照。
- **Sequence**。辨識庫與操作者 → 驗權 → 依游標讀取或在交易中建立及更新 → 回傳結果。

### 契約與驗證入口

[HTTP 契約](../../api/contract/discussion/discussions.yaml) · [實作與測試](../../backend/internal/business/discussion/adapter/firestore/)

### 操作與呼叫端清冊

`discussion` 與 `discussion.comments` 對應現行主題與留言操作。專案的來源挑選器也會讀取討論清單。`discussion.categories` 是契約骨架，目前未公開提供分類操作。

能力鍵為 `discussion`、`discussion.comments`、`discussion.categories`。[契約清冊](../../api/contract/capabilities.json)

## 驗收案例與待決事項

核對分類參照和範圍，另依公開契約驗收分頁與版本。[分類測試](../../backend/internal/business/discussion/domain/entity/classification_test.go)
