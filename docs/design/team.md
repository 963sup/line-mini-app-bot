# 團隊

Team 擁有團隊識別、管理歸屬與聊天室連結。外部 LINE Group 提供聊天情境。

## 操作與責任邊界

啟用團隊須核對上層管理權及初始 Maintainer 資格。企業指派為組織列表提供候選團隊，讀取仍須核對組織資格。

[領域規則](#領域規則) · [團隊資格世代](authorization.md#團隊資格世代) · [資格與聊天室文件](data_model.md#資格與聊天室文件)

## 契約與驗證入口

[HTTP 契約](../../api/contract/team/teams.yaml) · [實作與測試](../../backend/internal/business/team/adapter/firestore/)

## 領域規則

Enterprise Team 指派只是組織的候選來源；在組織列表中仍須先具備該組織可見資格。LINE 群組資料與原有群組操作繼續適用自身的資格規則。

Team 啟用須具備上層資源的管理權，初始 Maintainer 須具備有效上層資格。維護成員資格與變更團隊管理歸屬是兩項不同能力。

[Team 實作](../../backend/internal/business/team/)

## 團隊狀態與聊天室連線

Team 的業務狀態由 Team 擁有。聊天室離線是外部連線狀態，上層撤權使資格判定失效，畫面載入則只存在於客戶端；三者都不等於 Team 終止。查詢可以在同一狀態回傳不同可見結果。

各資源的轉換依[狀態轉換契約](../standards/architecture.md#狀態轉換契約)描述，驗收依[狀態轉換案例](../standards/testing.md#狀態轉換案例)。
