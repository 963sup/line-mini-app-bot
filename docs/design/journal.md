# 工作日誌

Journal 擁有發佈後的工作日誌。新稿以儲存庫為主範圍，舊群組日誌保留歷史讀取入口。

## 操作與責任邊界

發佈交易核對主庫寫權並保存名稱快照。讀取時核對當前來源存取權，來源不可見時保留工作列並遮蔽相關資訊。

[領域規則](#領域規則) · [持久化與交易](../architecture/persistence.md)

## 契約與驗證入口

[HTTP 契約](../../api/contract/journal/journals.yaml) · [實作與測試](../../backend/internal/business/journal/adapter/firestore/)

## 領域規則

新版已支援從儲存庫建立與查閱。首版以啟用儲存庫既有存取判定核驗操作者：個人庫限本人，組織庫依組織的成員模式核驗。保存前交易會再檢查庫狀態及擁有者。舊群組日誌保留歷史查閱。建立 API 只接受 `repositoryId`，傳入 `groupId` 或缺少主庫會被拒絕。Feed 與 Dashboard 可切換為儲存庫和工作日期。日誌可複製僅含入口的連結，直接發送群組摘要與正式渠道驗收仍待接線。撰寫時可另選群組查詢[出勤參考](attendance.md#領域規則)。

[Journal 實作](../../backend/internal/business/journal/)
