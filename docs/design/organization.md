# 組織

Organization 擁有組織基本資料與治理用例。每個組織有一位現任 Owner。

## 操作與責任邊界

建立組織時為建立者建立初始資格。現任 Owner 可移轉所有權給有效成員，交易同步更新 Owner 與版本。原 Owner 保留一般成員資格。

[領域規則](#領域規則) · [組織偏好與 Owner 移轉](authorization.md#組織偏好與-owner-移轉) · [資格權威](authorization.md#權威與狀態)

## 契約與驗證入口

[HTTP 契約](../../api/contract/organization/context.yaml) · [實作與測試](../../backend/internal/business/organization/adapter/firestore/)

## 領域規則

每個組織有一位現任 Owner。建立組織時，後端以登入者建立正式成員資格與初始所有權，組織文件的 `createdBy` 保存建立者。只有現任 Owner 可將所有權移轉給有效成員；交易同步更新 Owner 與版本，原 Owner 保留一般成員資格。權威欄位與資格判定見[成員治理](authorization.md#權威與狀態)。
