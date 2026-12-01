# 討論

Discussion 擁有工作庫內的討論主題與留言。

## 操作與責任邊界

存取依儲存庫範圍判定。建立以重送鍵保護，編輯須校驗版本。新增留言時，主題內容版本維持原值。

[領域規則](#領域規則) · [資源編號](data_model.md#儲存庫共用資源編號) · [留言契約](../../api/contract/discussion/comments.yaml)

## 契約與驗證入口

[HTTP 契約](../../api/contract/discussion/discussions.yaml) · [實作與測試](../../backend/internal/business/discussion/adapter/firestore/)

## 領域規則

- 主題 title 去除首尾空白後 1–120 字元，body 最多 8000 字元；留言 body 去除首尾空白後 1–4000 字元。以 Unicode 字元計算。JSON 上限 65536
  bytes，不接受未知欄位；作者、ID、number、時間由伺服器取得。所有建立操作必須提供 Idempotency-Key，所有編輯操作必須提供 expectedVersion。

### 討論與留言分頁

- 討論依共用 number 遞減，一頁掃描二十筆候選後依標題搜尋；允許空頁續查。留言依 createdAt 及 ID 遞增分頁，每頁二十筆；新增留言不改主題內容版本。兩者皆有範圍綁定游標，
  前端不以單頁資料推算總數。

[Discussion 實作](../../backend/internal/business/discussion/)
