# Membership 遷移演練

每次以一個 channel 的一個 Organization 或 Enterprise 為單位。先在隔離的 Firestore Emulator 還原一致快照；執行者應確認匯出範圍包括退出標記、歷史邀請、收據、資源、正式關係及指向該上層的 Team。雜湊文件鍵無法還原身分。來源缺少候選索引欄位時，應由權威紀錄補齊再演練。

## 唯讀計畫

將 channel、kind、id、Firestore updateTime、resource 原始欄位、該資源 relationships、ownerState 及 derivedTeamQualifications 放在同一份 JSON。後三欄須明確提供，既存關係或世代歷史交由人工核對。工具僅接受可直接轉譯的有效 Legacy 資源。新關係鍵須沿用服務端 firestorekey.Encode(kind, id, userId)。

```shell
python3 scripts/db/membership_dry_run.py < snapshot.json > plan.json
python3 scripts/test/test_membership_migration.py
```

規劃輸出保留組織的 Owner 版本，使原有邀請維持同一授予條件。Enterprise 的多位 Owner 與 Manager 分別對映既有權限，重疊身分保留 Owner。組織管理者陣列、未明角色、停用資源、已存在的目標狀態或衍生資格會阻止自動規劃。若舊成員仍有其他獨立資格，需另外比較那些路徑。

## 比較實際授權

在同一快照的兩份 Emulator 資料中保留 Legacy 對照組，在實驗組建立計畫列出的文件並最後切換模式。使用相同的現行程式、Actor、操作、資源和前置狀態跑兩組驗收。每個會寫入的情境使用獨立副本。涵蓋導覽與清單、Owner 移轉、未完成邀請、企業指派、正式 Team 啟用與重新加入、Repository／Project 的讀寫，以及缺席、撤權及停用者。

在執行前固定 cases。每列含 actor、resource、action、state 四個非空字串；before、after 各為同一批列加上布林 allowed。由測試結果產出這兩份決策紀錄。允許的成功操作還應核對寫入範圍、版本、收據數量及重送結果。

```shell
python3 scripts/db/membership_dry_run.py --compare < decisions.json
```

任一額外權限、既有權限損失、少測一列或重複一列都會失敗。測試團隊須覆核 cases 的涵蓋範圍。例如切換後才可正式啟用 Team 時，應列為差異並停止切換。直接角色相等無法證明每項操作等價。

## 切換與恢復條件

1. 保存計畫、來源更新時間、所有驗收結果和檢查點。執行前重驗來源版本、Owner 世代、目標文件不存在、衍生資格及決策一致性。
2. 未來切換執行器須在同一交易內帶前置條件建立關係和 Owner 狀態，更新資源模式並寫完成收據。來源版本改變即停止並重做快照。本階段只提供唯讀工具。
3. 同一計畫重試應先核對完成收據及當前狀態；收據相同且結果相符即可結束。部分目標已存在、文件超過單筆交易限制或內容有異時，停止該資源並保留 Legacy 權威。
4. 切換後若已有正式異動，舊陣列可能過期。恢復時以新快照及稽核重建有效資格，再比較決策；直接翻回舊模式可能恢復已撤銷的權限。

[操作矩陣](../design/business_capability_model.md) · [授權與資格世代](../design/authorization.md)

## 合併前演練證據

基準 c5456390 至 2d218a61 的相容性演練使用合成資料。新版 HTTP 驗收將規劃器輸出的 Organization、Enterprise 關係與 Owner 狀態實際寫入隔離 Emulator，最後帶來源 updateTime 切換模式。模式切換前後，組織 Owner 讀成員名單、選擇組織及查企業詳情皆成功，外部人的名單與詳情請求皆遭拒。企業治理版本查詢由 404 變為 200；允許新增治理操作是產品能力變更，該快照無法通過「所有 Action 決策完全一致」的切換門檻。

| 演練條件                                                  | 實際觀察或阻擋                                                                               |
| --------------------------------------------------------- | -------------------------------------------------------------------------------------------- |
| 未指定 membershipMode 的有效舊資源                        | 兩類資源均可規劃。切換後以正式資料完成既有 HTTP 生命週期案例                                 |
| 既存衍生 Team、removed 關係、索引欄位缺失、互相衝突的關係 | Emulator 快照規劃連續執行兩次均停止，來源資源更新時間一致                                    |
| 缺少 Owner 或組織的舊管理角色無法對映                     | 規劃停止，不自行指派 Owner 或提升管理角色                                                    |
| 部分關係已寫入但尚未切換模式                              | 再執行規劃時偵測到既存資料並停止。尚無可自動接手部分寫入的執行器                             |
| 舊程式與正式模式同時運作                                  | 以 c5456390 原始碼連接 Emulator，同一合法 Owner 切換前可見組織，切換後舊版組織導覽失去該組織 |
| 切換後已有正式異動                                        | 尚無可逆向重建 Legacy 資格、Owner 世代與收據的工具。回復及跨版本混跑仍屬部署阻擋條件         |

隔離測試中的寫入助手只用來生成測試狀態。正式切換仍需一致匯出、完整的操作與身分清冊、帶版本前置條件的執行器，以及已驗證的恢復策略。當前規劃器信任匯出端提供的關係集合；不完整的輸入可能遺漏應當停止的世代歷史。

[Emulator 遷移與 HTTP 驗收](../../backend/internal/business/organization/adapter/http/routes_test.go)
