# 主題分類提案

v0.1.0 的 Explore 提供儲存庫搜尋。主題分類的產品設計收錄於下列規格。

## D41

**主題**　Topic 擁有唯一正規 slug，每庫最多 20 個主題、每詞最多 50 字元；詞彙識別不可更名或合併，改用另一詞時對該庫替換關聯。具 Maintain 或 Admin 的操作者透過 Repository 增刪 Topic 關聯，對合法的新 slug，先驗管理資格，再由 Topic 的交易埠確保詞彙存在並由 Repository 提交關係。公開頁只列 public 庫，private／internal 的主題關係可在具權的庫頁查閱。無可見關聯時清單為空，主題頁與計數均不暴露私人庫。相同組合唯一。

**合理調整。** GitHub 的主題名稱可公開，讀者可在搜尋看到其有權的私人庫。本產品公眾 Topic 頁只列 public 庫，登入後可在授權範圍搜尋該主題。私庫專用詞不供匿名聯想，避免透露工程代號。庫端角色以 GitHub 的逐動作表 Manage topics 為準。

`PUT／DELETE R/topics/{slug}`。`GET topics/{slug}/repositories`。[GitHub 產品參照](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/customizing-your-repository/classifying-your-repository-with-topics)
