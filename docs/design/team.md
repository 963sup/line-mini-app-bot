# 團隊

## 目標、需求與範圍

- **Objective**。維護團隊治理及與外部聊天室的連結。
- **Requirements**。支援啟用、調整管理歸屬、群組查詢及團隊指派相關流程。
- **Boundary**。Team 擁有團隊狀態，Membership 持有成員資格，LINE Group 只是外部聊天室。

Team 擁有團隊識別、管理歸屬與聊天室連結。外部 LINE Group 提供聊天情境。

## 主體、資源與所有權

- **Actor**。具上層管理權的操作者、有效 Maintainer、組織讀者及 LINE 觀察者。
- **Resource**。團隊、管理範圍、初始 Maintainer、群組觀測及綁定。

## 操作、流程與授權

- **Behavior**。啟用或設定團隊，查群組資料，依資格建立或解除關聯。
- **Workflow**。收到群組事件後保存觀察，後續由合格人員提交治理或綁定操作。
- **Authorization**。核對上層管理與成員資格，聊天室連結依對應授權核准。

### 操作與責任邊界

啟用團隊須核對上層管理權及初始 Maintainer 資格。企業指派為組織列表提供候選團隊，讀取仍須核對組織資格。

[領域規則](#領域規則) · [團隊資格世代](authorization.md#團隊資格世代) · [資格與聊天室文件](data_model.md#資格與聊天室文件)

## 業務規則、狀態與例外

- **Business Rules**。企業指派只提供組織候選，上層資格仍須當場核對。
- **State**。團隊業務狀態、聊天室連線狀態和權限變更各自判定。
- **Lifecycle**。先有群組觀察或治理準備，再依合格操作啟用與調整關聯。
- **Exception**。撤權或聊天室離線會影響操作與可見性，團隊業務狀態依自身規則維持。

### 領域規則

Enterprise Team 指派只是組織的候選來源；在組織列表中仍須先具備該組織可見資格。LINE 群組資料與原有群組操作繼續適用自身的資格規則。

Team 啟用須具備上層資源的管理權，初始 Maintainer 須具備有效上層資格。維護成員資格與變更團隊管理歸屬是兩項不同能力。

[Team 實作](../../backend/internal/business/team/)

### 團隊狀態與聊天室連線

Team 的業務狀態由 Team 擁有。聊天室離線是外部連線狀態，上層撤權使資格判定失效，畫面載入則只存在於客戶端；三者都不等於 Team 終止。查詢可以在同一狀態回傳不同可見結果。

各資源的轉換依[狀態轉換契約](../standards/architecture.md#狀態轉換契約)描述，驗收依[狀態轉換案例](../standards/testing.md#狀態轉換案例)。

## 資料、事件與一致性

- **Data**。團隊、外部群組觀測與成員資格依各資料權威保存。
- **Event**。群組觀察是外部事件。啟用、指派與綁定是具資格的業務操作。
- **Consistency**。交易重新核對上層與成員資格，指派和綁定依各自資料鍵寫入。

## 介面、依賴與時序

- **Interface**。team、group 的 HTTP 操作及 LINE 觀察見清冊。
- **Dependency**。依賴 LINE 群組事實、Membership 資格及 Organization、Enterprise 治理範圍。
- **Sequence**。觀察聊天室 → 保存觀測 → 驗證操作者及上層權限 → 提交啟用或連結。

### 契約與驗證入口

[HTTP 契約](../../api/contract/team/teams.yaml) · [實作與測試](../../backend/internal/business/team/adapter/firestore/)

### 操作與呼叫端清冊

`team` 對應團隊治理，`group` 包含群組目錄及聊天室綁定申請。綁定申請的授權規則見[聊天室連結授權](authorization.md#聊天室連結授權)。群組觀察見 `lineDispatch` 的 `team`。

能力鍵為 `team`、`group`。[契約清冊](../../api/contract/capabilities.json)

## 驗收案例與待決事項

核對觀察與啟用的權限差異、指派與撤權後的可見性。[團隊啟用測試](../../backend/internal/business/team/adapter/firestore/activation_test.go)

### 規則驗收對照

| 情境           | 預期結果                                               | 證據或完成條件                                                                                                                                  |
| -------------- | ------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------- |
| 觀察與啟用     | 觀察不等同啟用。啟用須有 LINE 與上層資格。             | [測試原始碼](../../backend/internal/business/team/adapter/firestore/activation_test.go)中的 `TestObservedTeamCanOpenWithLINEAndParentAuthority` |
| 群組與成員資格 | 外部群組可觀察，但目錄只回傳符合正式團隊資格的項目。   | [測試原始碼](../../backend/internal/business/team/adapter/firestore/group_catalog_test.go)中的 `TestGroupCatalogUsesFormalTeamQualification`    |
| 有效生命週期   | 非啟用狀態的寫入拒絕，結束或撤權後依現行團隊資格判定。 | [測試原始碼](../../backend/internal/business/team/adapter/firestore/assignment_lifecycle_test.go)中的 `TestTeamWritesRequireActiveLifecycle`    |
