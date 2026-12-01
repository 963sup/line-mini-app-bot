# Topic 主題

本文為實作提案。Topic 提供跨儲存庫的主題分類與瀏覽，例如 `firestore`。[Label](label.md) 負責儲存庫內的工作分類。

目前已有 slug 值物件及依讀者查詢的應用介面，尚未接上資料儲存、API 或頁面。骨架使用小寫英數及單一連字號分段，長度上限 50。 [Topic 讀取用例](../../backend/internal/business/topic/application/query/topic.go)

## 責任與授權

- Topic 管理標準名稱、唯一 slug 和主題頁。Repository 管理自己與 Topic 的關聯，沿用 Repository 管理權限。
- 重複加入同一主題應得到相同結果。移除關聯只影響該儲存庫。slug 的命名、更名和合併規則待確認。
- 主題頁透過 Repository 可見性政策取得清單。私人或停用的儲存庫不得出現在主題清單，清單如顯示數量也採相同範圍。
- Repository 記錄主題關聯異動，包含行為人、儲存庫、主題、動作與時間。

## 交付與驗收

最小讀取用例由 Topic 依 slug 取得主題並列出可見儲存庫。最小寫入用例由 Repository 驗權後新增或移除主題關聯。先定義主題資料來源與關聯儲存介面，再由 bootstrap 接上 adapter、HTTP 路由與 MINI App 頁面。測試須從正常入口走到真實儲存讀寫。

先提供 Repository 的主題設定與主題頁，再接入 [Explore](explore.md) 的瀏覽入口，以及 [Search](search.md) 的主題分類及篩選。驗收涵蓋 slug 衝突、無權變更、重複加入、移除及切回私人後清單同步排除。

探索相關的狀態轉換與事件見 [Explore 可見性提案](explore.md#探索可見性提案)及[主題與可見性異動提案](explore.md#探索可見性與主題異動提案)。
