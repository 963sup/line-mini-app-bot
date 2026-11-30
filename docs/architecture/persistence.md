# 持久化與交易架構

Bootstrap 建立 Firestore client。各業務的出站 Adapter 實作讀寫 Port，將領域值轉為 channel 下的文件與索引。DDD Repository 指這種保存及取回業務狀態的責任；產品中的 Repository 是使用者或組織擁有的業務資源。[Firestore client](../../backend/internal/platform/firestore/) · [業務資料表示](../design/data_model.md)

## 提交邊界

以要保護的不變條件選擇同一次 transaction 的讀寫集合。例如成員異動讀取目前資源、操作者資格、目標版本與收據；符合條件後一併提交關係與收據。一個 aggregate 可以使用多份文件，同一次交易也可透過擁有者提供的讀取函式核對其他領域的事實。Firestore 重跑 callback 時會重新讀取；外部群員查詢、推送與模型呼叫在快照之外。[資格交易](../../backend/internal/business/membership/adapter/firestore/) · [跨域接線](boundaries.md)

## 讀取與保存期限

列表以索引選候選、依穩定游標分頁，資格敏感結果再檢查權威資料。持久化投影須可回查原資源。TTL 延遲實體刪除，Session、邀請與申請由應用核對業務期限。Cloud Storage 保存檔案內容，Firestore 保存相關資源識別與 metadata，兩者沒有共同交易。[物件儲存](../../backend/internal/platform/objectstorage/) · [Schema、索引與唯一性](../design/data_model.md)

唯一名稱等競爭條件由交易內的占用文件保護。Firestore 保留子集合直到個別刪除。[格式變更驗證](../workflows/verification.md#firestore-emulator-整合測試) · [復原演練](../operations/observability.md#正式環境證據與恢復)
