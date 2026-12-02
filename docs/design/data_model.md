# 資料模型

資料模型由各 bounded context 的業務語意驅動；Firestore adapter 擁有保存格式與相容轉譯。公開 API、Domain model 與 document schema 不必一一相同。

設計新文件時依[Firestore 文件規範](../standards/backend.md#firestore-文件設計)；交易、索引與 TTL 見[持久化架構](../architecture/persistence.md)。

## 帳號與庫內內容的資料所有權

Identity 在同一交易建立 `users/{userId}` 與 `externalIdentities/{bindingKey}`。帳號使用平台 UUID，綁定鍵由 issuer、provider 與 subject 編碼。Membership 與 Repository 以平台 UserID 參照帳號。[帳號交易](../../backend/internal/business/identity/internal/adapter/firestore/accounts.go)

Label、Milestone、Wiki 各自保存庫文件之下的定義、目標與頁面。Issue 與 Discussion 持有分類指派，寫入時由對應模組參與同一交易查驗。里程碑從 Issue 統計推導進度。Wiki 在同一交易保存目前頁面與修訂。[Label](label.md) · [Milestone](milestone.md) · [Wiki](wiki.md)

## 儲存庫協作授權

`channels/{channel}/repositories/{id}/collaborations/{actorHash}` 記錄 actorId 與 role。授予、改授、撤銷皆由個人庫擁有者或該組織的有效現任 Owner 提交，交易內核對目前授權。撤銷刪除協作文件，候選清單索引仍須經當前角色過濾。個人及組織所有權由各自的權威文件解析。[授權治理交易](../../backend/internal/business/repository/internal/adapter/firestore/collaboration_governance.go)

## 儲存庫共用資源編號

- 每個 Bot 管理的 Repository 共用一條資源編號序列，從 1 開始。例如 Issue #1、Discussion #2、Issue #3；不按資源類型另建計數器。另一個 Repository 從 1 開始。

- id 是不透明的隨機識別碼，number 是資源在空間內的可見編號。資料保存整數，畫面接入時才加 #。單一號碼能解析為資源類型與 ID，但不是授權憑證。各業務仍擁有獨立的狀態、權限與資料。

以下路徑均位於既有 channels/{channelId}/repositories/{repositoryId} 下：

| 路徑                            | 責任                                                                     |
| ------------------------------- | ------------------------------------------------------------------------ |
| counters/resources              | 唯一計數器，schemaVersion 與 lastNumber                                  |
| resourceNumbers/{number}        | schemaVersion、repositoryId、resourceType、resourceId、number、createdAt |
| resourceCreationReceipts/{hash} | schemaVersion、payloadHash 與原始編號對照結果                            |

- 資源類型使用穩定的小寫名稱；本基礎不接受客戶端直接選擇類型、操作者、ID 或號碼。收據鍵使用命名空間、可信操作者與防重鍵的 JSON tuple 做 SHA-256；channel 與 Repository 由保存路徑隔離。同一操作者在同一空間共用建立鍵範圍，跨類型重用鍵會回傳衝突。

- 初次成功寫入時才建立計數器。不回收、不重設、不因 Bot 離開或再加入而清零；不因刪除業務資料而刪除編號對照。上限為 JavaScript 可精確表示的最大整數 2^53−1。既有損壞計數器與下一號已存在時拒絕寫入，不覆蓋舊對照；不自動修復手動刪改的資料。

[編號交易](../../backend/internal/business/repository/internal/adapter/firestore/numbering.go)

## 物件範本與套用收據

建立或改版的收據屬於範本所在的個人或本庫範圍，套用收據屬於目標儲存庫。各自以操作者及 `Idempotency-Key` 識別請求。相同鍵與正規化內容重送回原結果，內容不同回409 `idempotency_conflict`。套用收據包含原始節點 ID、名稱與父連結；結果回放代表建立時狀態，目前內容由既有 Object 讀取 API 取得。

套用範本時，Firestore adapter 在同一交易內由 Repository 的 CanContribute 重查操作者資格，核對容器、範本快照及選填父節點，再一併寫入 Object 與套用收據。[資格接線](../../backend/internal/bootstrap/repository.go) · [寫入交易](../../backend/internal/business/object/internal/adapter/firestore/store.go)

本庫範本位於 `channels/{channelId}/repositories/{repositoryId}`，個人範本位於同一 channel 的 `personalObjectTemplateLibraries/{ownerKey}`。`objectTemplates` 保存目前快照，個人範本改版時將上一版封存至該範本之下。`objectTemplateCreationReceipts` 與來源範本同庫，`objectTemplateInstanceReceipts` 和實際建立的 `objects` 位於目標儲存庫。未提供來源欄位的既有 Object 維持可讀，不搬移舊 `subobjects`。

錯誤包括400 `invalid_input`、404 `not_found`、409 `idempotency_conflict`／`version_conflict`，以及結果未確認時的503 `unavailable`。拒絕發生在寫入前或交易中；未知結果須保留原鍵與原內容重送，不能依掃描物件列表猜測成功與否。

[範本交易](../../backend/internal/business/object/internal/adapter/firestore/templates.go)

## 群組出勤統計的讀取範圍

- 讀取既有 channels/{channel}/users 子集合資料，使用 DocumentRefs 包含只有子集合、沒有父文件的歷史使用者；不新增投影、資料回填、排程或環境變數。

- 每位使用者讀取本群 attendanceStates 與其活動班次；沒有活動班次時，以 clockOutAt 單欄範圍查詢今日已結束班次，於後端過濾本群。使用單欄自動索引，不新增複合索引；若正式環境已豁免該欄位索引，查詢會明確失敗，不能宣稱已驗收。

- 為限制首版讀取成本，單一channel最多列舉200個使用者，每人今日已結束班次查詢上限500筆（包含其他群組）；取得第201人或第501筆時整體拒絕，不回部分人數。看板讀取和本人檢查各有10秒期限，查詢失敗沿用既有Webhook錯誤／重送流程。此讀取方式適用小規模初版，非固定成本的大型群組聚合方案。

- 既有使用者的狀態與班次在同一唯讀交易讀取；使用者列舉在交易之前，不保證同時新增的使用者會納入該次看板。更新時間代表查詢完成時間，不是自動更新或持續即時訂閱。輸入指令才重新讀取。

[Firestore 看板查詢](../../backend/internal/business/attendance/internal/adapter/firestore/board.go)

## 請假紀錄與歷史編號

- Firestore：channels/{channel}/leaveLaunches/{tokenHash} 保存群組與到期；channels/{channel}/users/{userHash}/leaveRequests/{requestKeyHash} 保存伺服器以 google/uuid 產生的 UUID v4 申請編號、群組、token雜湊、假別、UTC起訖、理由及建立時間。原始 token 不寫入假單文件；交易再次確認連結有效，重試不建立第二筆。

- 最近紀錄在本人子集合依 createdAt 排序，最多顯示 20 筆，沿用單欄索引，無須回填或新增環境變數。超出顯示範圍的登記仍保留。現行未設定自動刪除。目標將請假理由歸入個資保存政策，依雇用地法源與用途核准上限；去重紀錄另按允許重送窗口決定。禁止沿用治理稽核的期限。[保存參數](model/delivery_plan.md#環境參數的放行條件)

- 新申請的 API id 為 UUID v4；文件路徑保留 requestKeyHash 以維持原子防重複。舊資料沒有 id 時仍回傳原文件編號，不改寫歷史資料。UUID 產生失敗時交易不寫入。

[請假保存與查詢](../../backend/internal/business/attendance/internal/adapter/firestore/leave.go)

## 專案歸屬與引用位置

- 四種引用共用 items 文件格式，將來源庫、來源類型、父物件及來源 ID 納入決定性鍵；不同庫的同名識別可獨立收錄。

| 位置               | Project 路徑                                                             |
| ------------------ | ------------------------------------------------------------------------ |
| HTTP               | /api/v1/owners/{ownerType}/{ownerId}/projects/{id}                       |
| Firestore 個人專案 | channels/{channelId}/users/{userId}/projects/{projectId}                 |
| Firestore 組織專案 | channels/{channelId}/organizations/{organizationId}/projects/{projectId} |

專案路徑的 ownerType 為 user 或 organization。兩者可以有相同 UUID；伺服器依明示類型選擇集合、查驗本人或組織成員資格。跨擁有者複製時，copyFrom 同樣攜帶來源類型。

- Project 文件保存 ownerId；沒有初始來源時，對外回應省略 defaultRepositoryId。同一擁有者底下的 projectCreationScopes 保存建立收據，Project 底下的 linkedRepositories 保存庫連結；每筆引用以 sourceRepositoryId 定位來源。

[專案儲存實作](../../backend/internal/business/project/internal/adapter/firestore/store.go)

## 資格與聊天室文件

以下文件皆位於同一 channel。Organization 的現任 Owner 存於 `resourceMembershipStates/{encode("organization", organizationId)}.ownerUserId`。成員資格另存在 `memberships/{encode(kind, id, user)}`，欄位包含有效狀態、角色、版本與世代。Team 文件鍵是業務 Team ID；`teamLineGroups/{groupId}` 保存外部聊天室觀測與團隊連結。資格判定與撤權行為見[成員治理](authorization.md#權威與狀態)。[資格保存](../../backend/internal/business/membership/internal/adapter/firestore/qualification.go) · [Team 觀測](../../backend/internal/business/team/internal/adapter/firestore/line_observation.go)

| 用途                 | 文件與欄位                                                                                                                                                                                                                                                               |
| -------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| 聊天室設定人與申請   | `channels/{channelId}/lineGroupSetupOperators/{groupId}` 保存一次指定；`operatorChanges/{requestId}` 記錄營運異動與驗證工單；`bindingRequests/{requestId}` 保存申請者、目標種類及 ID、建立時間、核准者與其指定版本。過期申請不能授權；稽核及申請文件不因消耗指定而消失。 |
| 儲存庫 LINE 群組綁定 | `channels/{channelId}/repositoryLineBindings/{digest(groupId)}`；保存 `groupId`、`repositoryId`、狀態及最後事件。它是 Group 與 Repository 關係的唯一權威來源，Repository 文件不重複保存 GroupID。                                                                        |

## 標籤名稱與建立收據

- 資料位於既有 channels/{channelId}/repositories/{repositoryId} 下的 labels/{id}；labelNames/{hash} 保存名稱唯一綁定，labelCreationReceipts/{hash} 保存本空間、本人及建立鍵的收據。建立以同一交易保存標籤、名稱綁定與收據，所有讀取先於寫入。 Bot 離群停用互動綁定；標籤隨庫保存，寫入交易依庫權判定。錯誤只公開領域分類，SDK 原因保留在 adapter 私有值。

[標籤交易](../../backend/internal/business/label/internal/adapter/firestore/labels.go)

## 治理資料的相容切換

下表是目標切換契約。前述 Firestore 欄位描述現行資料；讀取器應按 scope 的切換世代選擇權威來源，不能同時對新舊 grant 取聯集。

| 舊表示                                               | 目標權威與映射                                                                                                         | 切換失敗時的行為                                                                                         |
| ---------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------- |
| resourceMembershipStates.ownerUserId（組織治理狀態） | 固定 OrganizationID 與 memberId 核實有效關係，寫入有版本的 Owner 集合，保留 createdBy。全數比對現任 Owner 的治理能力。 | 缺少有效 Owner 列入治理復原；不以建立者或企業 Manager 補權。舊單人移轉遇多人集合回 409。                 |
| Issue.assigneeId                                     | 未設定／空字串為空集合，有效舊 ID 映射單元素。曾離職者的歷史關係維持可辨識，停用身分不因此有任何讀權。                 | 無法解析的舊 ID 保留受限歷史並列異常，不配對同名人。集合寫入讀現行版本；舊全量更新若可能覆蓋多人則拒絕。 |
| Repository.discoverable                              | 只表示舊查詢摘要同意。切換使 visibility=private；保留曾同意的證據，D04 的正式發布另記 actor、時點、版本與欄位範圍。    | 任何衝突維持受限讀取，不能以舊索引或快取授權。                                                           |
| ACTIVE 與 LINE 綁定／觀察狀態                        | 原有效庫映 active；LINE 群中斷只影響外部連接。已封存、已刪除、移轉或還原需有明確的新生命週期事實。                     | 未知或損壞狀態不推測成 active 或 deleted，不清除資料，移入對帳清單。                                     |
| Membership、Repository 稽核或現有收據                | 來源保有防重責任；Audit Log 接收明確 scope 與事件識別，回填時保留原始事件時間、原結果及未知欄位。                      | 無法證明的歷史事件不合成「成功」。校驗數量及事件鍵，重播不延長查詢期或還原舊權限。                       |

只要任一支援版本仍會寫舊結構，切換前用同一交易同時維護可無損表示的欄位，或將該 scope 保持舊寫／新讀比對。具新集合、角色或可見性後不允許舊 writer 以空值覆寫權威狀態。[回填、回退及放行](model/delivery_plan.md#環境參數的放行條件)
