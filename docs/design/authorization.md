# 授權設計

授權回答「哪個可信 actor 可以對哪個 resource 執行哪個 action」。身分驗證只建立 actor，不代表擁有資源權限。

## 決策輸入

| 輸入      | 說明                                                      |
| --------- | --------------------------------------------------------- |
| Actor     | 經 LINE、Session 或服務身分驗證的操作者                   |
| Resource  | 具體資源及其 organization、team、group、repository 等歸屬 |
| Action    | 具名讀取、建立、修改、審核、停用或其他操作                |
| Context   | 當前狀態、版本、時間、channel 與環境                      |
| Authority | 成員關係、擁有權、審核資格或服務帳戶允許範圍              |
| Policy    | 業務規則；與「有沒有權」分開判斷                          |

## 決策流程

```mermaid
flowchart LR
  A["驗證 Actor"] --> R["載入 Resource 與歸屬"]
  R --> Z{"Authority 涵蓋 Action？"}
  Z -->|否| Deny["拒絕"]
  Z -->|是| P{"Policy 與狀態允許？"}
  P -->|否| Deny
  P -->|是| Apply["執行並保存結果"]
```

後端是決策點。前端可依已知能力改善 UI，但不得以隱藏按鈕、route guard、LINE profile 或客戶端角色作為安全控制。

## 一致性

若權限、資源狀態與寫入必須針對同一版本判斷，adapter 應在同一 Firestore transaction 內讀取並提交。外部 LINE 資格無法納入 Firestore 原子快照時，必須說明觀察時點、失敗方式與可接受風險。

出勤等明確依 LINE 群組資格授權的操作使用本次請求取得的 LINE 成員查詢結果，查詢失敗時拒絕操作。成功查詢至 Firestore 提交之間可能發生撤權，包含交易重試所花的時間；LINE 查詢的 timeout 只限制查詢時間。產品若要求撤權與寫入具備相同提交順序，資格須由能參與該交易的權威來源提供。

## 聊天室連結授權

建立並連結 Team 時，交易核對父資源管理資格、一次性聊天室設定人指定、連線及占用狀態。連結既有 Team 或 Repository 時，資源管理者提交；聊天室側由指定設定人同意，提交前查驗設定人仍是群員。分人核准時，交易核對申請期限、指定版本、目標資源及最近更新時間，再提交連結、消耗指定並保存收據。現任資源管理者可在 Bot 離群後解除。[申請與收據](data_model.md) · [分人操作流程](line_interaction_model.md#分人核准與解除)

## 拒絕與記錄

未登入、無權限、狀態不允許與版本衝突是不同結果，應映射為穩定錯誤 code。稽核依風險記錄 actor reference、resource、action、時間與結果，不記錄 token 或完整敏感 payload。

## 團隊資格世代

- 須有有效的 Team `member` 或 `maintainer` 關係。成員關係記錄的上層類型、資源 ID 與世代須符合管理歸屬指定的有效 Organization 或 Enterprise 資格。查詢沿用呼叫端的 Firestore 交易。上層撤權使衍生 Team 資格失效，重新加入後也須重新授予。[資格讀取實作](../../backend/internal/business/membership/adapter/firestore/qualification.go) · [世代判定](../../backend/internal/business/membership/domain/qualification.go)

## 組織邀請的接受與重送

1. A 建立組織後，向官方帳號傳送 `邀請加入 <組織 ID>`。Bot 建立邀請後回傳可直接轉傳的指令。
2. A 私下把 `接受邀請 <邀請碼>` 傳給 B。B 開啟自己的官方帳號私聊，送出該指令即可加入。有效期為 24 小時。A 也可傳送 `撤銷邀請 <邀請碼>`。
3. LINE Adapter 使用已驗簽私聊事件的 Actor 與事件 ID。Membership Application 核對目前 Owner、效期和接受資格。Firestore Adapter 在同一交易消耗邀請、寫入稽核並更新成員資格。Organization Owner 移轉在原交易中遞增 Owner 版本。

邀請碼依渠道、Actor 與事件 ID 經服務端密鑰產生；同一發邀事件可重建同一邀請碼，儲存只保留摘要。接受結果以同一已驗簽事件重送為準。Bot 在交易提交後才回覆。接受流程更新同渠道的 `memberships` 文件。Organization Owner 從 `resourceMembershipStates` 讀取，並須持有有效的組織資格。

[邀請處理](../../backend/internal/business/membership/adapter/line/invitations.go)

## 標籤分類與改名

分類操作只更新同庫的標籤引用，以及 Issue 可選的里程碑。Go 重新核驗操作者資格、資源歸屬與版本。只有分類權的操作者若同時修改正文或問題狀態，整筆拒絕。Discussion 沿用同一套標籤規則。

授權改名時保留 Label ID；新名稱仍需在同庫唯一，名稱綁定與標籤在同一交易更新。以原建立鍵重送原請求，應取回同一 ID 與目前名稱。改名不需要逐筆更新 Issue 或 Discussion。Organization-owned Repository 依組織可見資格授權分類及改名；個人 Repository 僅限本人。改名須提交讀到的原名稱，名稱過期回 409。

[標籤契約](../../api/contract/repository/labels.yaml) · [改名及重送案例](../../backend/internal/business/repository/adapter/firestore/labels_test.go)

## 企業自助開通資格

開通資格由服務端配置於同一渠道下的 `enterpriseEntitlements/{SHA-256(userId)}`（文件鍵使用專案 firestorekey.Digest）。設定 `enabled: true` 提供一次企業開通資格。建立成功後由後端保存 enterpriseId；缺少資格時直接呼叫建立 API 也回 403。頁面使用 OpenAPI 生成的型別，顯示後端回傳的清單與管理操作。

[企業開通交易](../../backend/internal/business/enterprise/adapter/firestore/store.go)

## 組織偏好與 Owner 移轉

後端用例負責清單、排序、預設值、授權與偏好保存；HTTP adapter 轉成生成的 DTO。後續組織資源請求須明確帶目標 organizationId，後端逐次核對資源歸屬與操作權限。切換選單只更新個人偏好。

組織頁的「設定」提供 Owner 移轉。畫面從 People 名單選擇接任者，確認後以 `memberId` 呼叫 `PUT /api/v1/organizations/{organizationId}/owner`，成功回 204 並重讀名單與側欄。後端在指定組織的交易內解析成員代碼。請求以組織範圍內的成員代碼指定接任者。

[組織契約](../../api/contract/organization/context.yaml)

## P1-A1 資源治理分析

以 P0 正式 Membership 為資格權威。逐項操作沿用[七要素矩陣](business_capability_model.md#七要素用例矩陣)、[資格治理矩陣](membership_governance.md#操作矩陣)及[契約清冊](../../api/contract/capabilities.json)。本輪涵蓋十個指定領域及 Team 的 Group 讀取投影，共 85 個 operationId，其中 69 個列有消費端。LINE 私聊邀請、事件觀察及首次綁庫另按事件入口核對，沒有對應 HTTP operationId。

### 關係與決策邊界

| 關係        | 資料與操作語意                                                                                                                                    |
| ----------- | ------------------------------------------------------------------------------------------------------------------------------------------------- |
| Ownership   | Organization 的唯一 Owner、Enterprise 的有效 Owner 角色、Repository 的 typed owner、Project 的 Owner 範圍各自決定歸屬。企業連結組織不繼承內容權。 |
| Membership  | 有效關係回答能否參與指定範圍。Team 另核上層資格世代；候選清單與偏好只供查詢。                                                                     |
| Management  | Team 的管理上層決定誰可啟用及管理；組織 Owner 移轉與企業角色異動各有治理規則。                                                                    |
| Creator     | 保存建立事實。Project、Object、Milestone 目前也比對建立者以允許編輯；原建立者退出後，共用資源缺少可接手的編輯路徑。                               |
| Maintainer  | Team 有正式維護角色。該資格只在目前有效上層內成立，不能沿 Team 指派推導庫管理資格。                                                               |
| Assignment  | Enterprise Team 指派給組織，提供組織內的團隊視圖；解除指派只改該組合。                                                                            |
| Binding     | LINE groupId 識別聊天室入口。明確建庫時指定所有者；群組事件只更新觀測，連結或解除須經資源管理資格驗證。                                           |
| Containment | Repository 收納 Object、Issue、Discussion；Project 收納 Item；新 Journal 由主庫約束發表。子資源仍有各自的修改政策。                               |
| Reference   | Project Item 引用來源、Journal 保存當下名稱、Issue／Discussion 引用分類。只有來源授權允許時才顯示受限資料。                                       |

### 現況差距與最小實作順序

1. **Repository 現行授權矩陣（P1-A2）。** Read 開放給個人庫本人或有效組織成員。Contribute 沿用同一資格範圍，內容交易重新核對庫歸屬；新增、套用及改名標籤屬協作，里程碑建立與引用亦屬協作。正文、里程碑編輯及 Project 操作另受原領域規則限制。Manage 涵蓋地址設定，僅個人庫本人或具有效資格的現任組織 Owner 可提交。畫面以庫歸屬及既有組織名單的 isOwner 顯示編輯器；每次地址交易重新讀取目前庫、正式 Owner 與有效資格，再檢查預期版本。拒絕回 404 且不寫入。[讀寫用例](../../backend/internal/business/repository/application/repository.go) · [交易測試](../../backend/internal/business/repository/adapter/firestore/store_test.go)
2. **讓共用工作可交接。** 組織 Project、Object、Milestone 先加入「建立者離開、現任 Owner 接手、原建立者重試」案例。建議在提交時由現任組織 Owner 接手維護，保留 CreatorID 原值。個人庫維持本人權限；Issue、Discussion 與 Comment 正文維持作者語意。公開內容的分類與正文在單一修改請求內分別判斷。[專案](../../backend/internal/business/project/domain/entity/project.go) · [物件](../../backend/internal/business/object/domain/policy/edit.go) · [里程碑](../../backend/internal/business/repository/domain/entity/milestones/milestone.go) · [討論](../../backend/internal/business/discussion/domain/entity/discussion.go)
3. **分清首次綁定與建立意圖。** 群組事件只記錄連線與水位。建立者明選合法 Owner；連結時須有資源管理權及目前群組設定人的同意。設定人須仍在群內；多人分工時使用指向同一資源且未過期的申請。解除由目前管理者執行。[綁定交易](../../backend/internal/business/repository/adapter/firestore/governance.go)
4. **最後處理跨資源撤權。** AddReference 在 Application 檢查 CanEdit、取得來源授權，再呼叫 ChangeReference；交易內再次檢查專案編輯資格有其必要。以「來源資格於預查後撤銷」測試來源與目的地是否同時受保護，再決定需移入交易的讀取。已發表 Journal 保持不可變；顯示參照時維持既有遮蔽。沿用領域用例與交易，不新增資格集合。[引用用例](../../backend/internal/business/project/application/references.go) · [引用交易](../../backend/internal/business/project/adapter/firestore/references.go) · [日誌遮蔽測試](../../backend/internal/business/journal/adapter/firestore/store_test.go)
