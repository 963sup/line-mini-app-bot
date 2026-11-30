# 持久化與交易架構

Bootstrap 建立 Firestore client。各業務的出站 Adapter 實作讀寫 Port，將領域值轉為 channel 下的文件與索引。DDD Repository 指這種保存及取回業務狀態的責任；產品中的 Repository 是使用者或組織擁有的業務資源。[Firestore client](../../backend/internal/platform/firestore/) · [業務資料表示](../design/data_model.md)

## 提交邊界

以要保護的不變條件選擇同一次 transaction 的讀寫集合。例如成員異動讀取目前資源、操作者資格、目標版本與收據；符合條件後一併提交關係與收據。一個 aggregate 可以使用多份文件，同一次交易也可透過擁有者提供的讀取函式核對其他領域的事實。Firestore 重跑 callback 時會重新讀取；外部群員查詢、推送與模型呼叫在快照之外。[資格交易](../../backend/internal/business/membership/adapter/firestore/) · [跨域接線](boundaries.md)

## 讀取與保存期限

列表以索引選候選、依穩定游標分頁，資格敏感結果再檢查權威資料。持久化投影須可回查原資源。TTL 延遲實體刪除，Session、邀請與申請由應用核對業務期限。Cloud Storage 保存檔案內容，Firestore 保存相關資源識別與 metadata，兩者沒有共同交易。[物件儲存](../../backend/internal/platform/objectstorage/) · [Schema、索引與唯一性](../design/data_model.md)

## 格式演進與驗收

修改保存格式時先核對仍可能讀寫的 revision、佇列與回退版本。用隔離 Firestore Emulator 驗證競爭寫入、撤權、相同請求重放及失敗零部分提交；正式索引、TTL 與 IAM 另依部署環境確認。[驗證流程](../workflows/verification.md) · [部署架構](deployment.md)

唯一名稱等競爭條件以交易內占用文件保護。刪除父文件不會清除子集合；恢復資料前須核對引用、唯一占用、資格與已處理收據。
