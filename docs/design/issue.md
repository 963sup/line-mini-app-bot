# 問題

Issue 擁有儲存庫內問題的內容與狀態。Project 可引用問題，並另行維護自己的項目進度。

## 操作與責任邊界

建立者依操作權及版本關閉或重開問題。既有 API 使用 `completed` 表示關閉，並保留舊狀態轉換的相容性。

[領域規則](#領域規則) · [資源編號](data_model.md#儲存庫共用資源編號)

## 契約與驗證入口

[HTTP 契約](../../api/contract/issue/issues.yaml) · [實作與測試](../../backend/internal/business/issue/adapter/firestore/)

## 領域規則

Repository 提供資源範圍，Issue 維護自己的開啟與關閉狀態。問題建立者可以直接關閉開啟中的問題，也可以重新開啟；Go 核驗操作權與版本。專案內的操作與驗收見[專案項目進度](project.md#領域規則)。

相容實作沿用 API 的 `completed` 表示已關閉，保留既有 `in_progress`
與變更紀錄。新版入口直接關閉或重開，舊客戶端仍可送出原有轉換。

### 問題列表與建立收據

- 一次最多掃描二十筆候選，搜尋以正規化標題、不區分大小寫的子字串比對，再套用狀態篩選。可能回傳空頁但仍有 nextCursor，前端必須提供繼續載入；不將單頁筆數作總數，不新增複合索引。
  游標無效或換空間／身分／條件後沿用會被拒絕。 建立鍵與同空間同操作者的其他資源共用範圍；相同鍵及內容回同一 ID／number 的目前快照，內容不同回 409。建立雜湊使用
  adapter 明確編碼的 v1 正規化 title／body，不雜湊 HTTP
  DTO。

[Issue 實作](../../backend/internal/business/issue/)
