# Audit Log 稽核日誌

## 目標、需求與範圍

### Bounded Context — 單一界限上下文

| 責任面向 | 本領域的界定                               |
| -------- | ------------------------------------------ |
| 設計狀態 | 提案                                       |
| 業務目的 | 讓有稽核權限的人追溯誰對哪項資源做了什麼。 |
| 責任分界 | 稽核紀錄應能區分操作遭拒與資料確實已變更。 |

提案驗收流程：調閱成員異動。

```mermaid
flowchart TD
  input["查詢者、組織範圍與關聯識別碼"] --> decision{"查詢者具該範圍的稽核讀權？"}
  decision -->|是| accept["回傳該操作的行為人、資源與結果"]
  decision -->|否| reject["拒絕查詢並隱藏紀錄內容"]
```

## 主體、資源與所有權

### Ubiquitous Language — 通用語言

| 領域用語 | 在本頁的意思                         |
| -------- | ------------------------------------ |
| 操作者   | 發起動作的身分                       |
| 稽核紀錄 | 包含資源、動作、時間與結果的追溯資料 |
| 操作結果 | 已提交或遭拒的業務結果               |
| 資源範圍 | 查詢者獲准調閱的組織或目標           |

## 操作、流程與授權

調閱成員異動時傳入查詢者、組織範圍與關聯識別碼。

## 業務規則、狀態與例外

判定條件：查詢者具該範圍的稽核讀權？符合時，回傳該操作的行為人、資源與結果；另一條路徑為「拒絕查詢並隱藏紀錄內容」。

## 資料、事件與一致性

以關聯識別碼串起同次操作；保留操作結果，分辨已提交與遭拒。

## 介面、依賴與時序

### Context Mapping — 上下文映射

以下為提案中的合作關係。

箭頭由資料或決策的提供方指向使用方。

```mermaid
flowchart LR
  n0["Identity"]
  n1["Audit Log"]
  n2["Membership"]
  n0 -->|"操作者識別"| n1
  n2 -->|"成員異動結果"| n1
```

| 提供方     | 使用方    | 交換的資料或決策 |
| ---------- | --------- | ---------------- |
| Identity   | Audit Log | 操作者識別       |
| Membership | Audit Log | 成員異動結果     |

[相關領域設計](membership.md)

## 驗收案例與待決事項

以相同輸入分別準備符合與不符合判定條件的案例，核對「回傳該操作的行為人、資源與結果」與「拒絕查詢並隱藏紀錄內容」兩個可觀察結果。

## 第二階段目標：治理紀錄查詢

現況、前置依賴與驗收條件見[開發清單](model/delivery_plan.md)。下列操作為第二階段目標。

來源投遞失敗可依收據與水位補讀。以 (channel,source,eventId) 唯一，分頁綁 scope 與 (time,id)。歷史缺欄位標未知；舊事件重播按原提交時間計，不延長保存。

### D15

**稽核日誌**　來源交易寫成功事實與所屬 scope。Audit Log 投影 actor、action、resource、result、time、requestId。Owner 限本層查詢，企業聚合只含當時且現在均准看的治理事件。拒絕紀錄單列，隱去邀請秘密、正文。

**等價轉譯。** 採可查詢、可歸因的治理事件。線上查詢、長期合規封存、業務收據與備份分開，使清除成本可控，並可獨立驗證刪除與稽核。

`GET org/audit-log`、enterprise/audit-log。按時間、操作與 requestId 篩選。[GitHub 產品參照](https://docs.github.com/en/admin/concepts/security-and-compliance/audit-log-for-an-enterprise)

### 已接線的查詢

組織與企業的 Owner 可在 MINI App 的「稽核」頁籤依操作、請求識別碼及時間查詢。API 依時間倒序，相同時間以穩定事件識別分頁。每次請求在同一 Firestore 交易讀取當前 Owner 及稽核來源。組織讀取自己的 Owner、基礎權限、企業關聯、成員與邀請收據，並核對目前與事件發生時的庫歸屬，讀取庫可見性、團隊及個人授權。企業另讀取自己治理的收據，聚合目前有效旗下組織本次掛接以後建立的事實。再次掛接同企業會建立新的起始水位。[查詢契約](../../api/contract/audit/log.yaml) · [讀取交易](../../backend/internal/business/audit/internal/adapter/firestore/query.go) · [企業關聯水位](../../backend/internal/business/organization/internal/adapter/firestore/audit_affiliations.go)

組織基礎權限及企業成員角色的寫入在拒絕時另存最小稽核事實，成功收據與業務狀態維持原交易。企業角色命令重送沿用請求識別碼去重。來源領域仍擁有交易收據。Audit Log 對輸出欄位採白名單，事件 ID 為來源路徑摘要，邀請秘密與完整來源文件不進入回應。線上查詢於事件滿 180 日時截止，游標續讀會重新驗權且重算期限。物理保存、法律保全、合規匯出與備份清除仍須配置政策及驗收。[授權整合測試](../../backend/internal/bootstrap/audit_test.go) · [MINI App 操作驗收](../../backend/internal/bootstrap/testdata/repository_base_permission_browser.py)

### 保存、保全及匯出

GitHub 組織 audit log 提供最近 180 日事件，組織 Owner 可調閱。本產品以此作為線上治理事件的預設查詢期，自事件提交時間按 UTC 計算。Git 操作事件的特殊期限不適用。組織級與企業級各在其權責範圍讀取；拒絕事件保留最小結果碼，禁止記錄憑證或業務正文。[GitHub 組織稽核](https://docs.github.com/en/organizations/keeping-your-organization-secure/managing-security-settings-for-your-organization/reviewing-the-audit-log-for-your-organization)

稽核政策有版本、適用範圍、資料類別、查詢期、刪除期限、法源或契約依據與核准者。需要較長保存的事件透過受控匯出／封存，查詢權與保全權分離。匯出以時間、scope 與水位產生快照，產物加密、限時下載、記錄誰匯出，期限由同份政策指定。Legal hold 須限定事件範圍、理由、核准者及解除條件，阻擋清除但不延長一般查詢權。撤銷 hold 後按原始到期日補清。業務稽核、命令防重、備份及出勤原始資料分開計時；清除稽核不能使歷史請求再度取得寫權。

由服務端套用已核准政策，租戶不能藉延長收據或改前端日期規避到期。缺依法必須的政策時阻止該租戶開放功能；遇到既有資料歸類不明，不執行破壞性清除，隔離並列入治理告警。驗收涵蓋邊界前後、到期後從舊游標／匯出不可再讀、保全中清除不生效、備份復原重套刪除清冊，以及跨組織匯出拒絕。實體清除服務水位與最長延遲依[環境參數驗收](model/delivery_plan.md#環境參數的放行條件)。

### 受控匯出與清除

MINI App 的「匯出 JSON」使用查詢中的時間及篩選欄位。組織或企業 Owner 另須列入該 scope 已核准政策的匯出名單。單次範圍最多 100 筆與 768 KiB；縮小時間區間可分批取得。匯出交易將白名單快照、發起者、政策版次、時間水位及期限寫入該 scope 的 Firestore 匯出文件，使用 Firestore 靜態加密。下載及回應交付前再次核對目前授權、政策、期限，以及來源交易投影是否仍與快照相符。

服務端從 scope 下的 `auditPolicies/export` 讀取核准版次、資料類別 `governance-audit`、依據、核准者、匯出者、下載及保存秒數。正式環境須以獨立 IAM 與核准流程管理政策與保全。維運命令 `purge-audit-export CHANNEL SCOPE_KIND SCOPE_ID EXPORT_ID` 以當前政策比對原始到期日，遇保全文件保留快照。解除保全後可重跑，清除交易同時寫入刪除清冊。復原時須先回復最新清冊再重跑清除。清除作業不異動業務收據。正式保存參數、保全核准與解除程序、備份清冊保存、水位監控與實體清除時效依環境放行條件驗收。[匯出交易](../../backend/internal/business/audit/internal/adapter/firestore/export.go) · [清除交易](../../backend/internal/business/audit/internal/adapter/firestore/retention.go)
