# 企業

Enterprise 管理企業治理範圍及旗下組織。Organization 可獨立存在，也可加入一個企業。

## 操作與責任邊界

企業管理者可將企業管理的 Team 指派給旗下組織。交易核對 Team 與目標組織的企業歸屬，依組織及 Team 的組合鍵處理重送。

[領域規則](#領域規則) · [開通資格](authorization.md#企業自助開通資格) · [操作矩陣](authorization.md#操作矩陣)

## 契約與驗證入口

[HTTP 契約](../../api/contract/enterprise/enterprises.yaml) · [實作與測試](../../backend/internal/business/enterprise/adapter/firestore/)

## 領域規則

| 資料或操作                   | 規則與驗收條件                                                                                                                                                      |
| ---------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `enterprises/{enterpriseId}` | 企業集中管理旗下組織與 Enterprise Team。Organization 可獨立存在，加入企業後以 enterpriseId 指向一個 Enterprise。                                                    |
| 指派企業 Team                | 具企業 Team 指派權的管理者指定旗下 Organization。後端核對 Team 的管理企業與目標組織的企業相同，再依組織與 Team 的組合鍵寫入；跨企業一律拒絕，重送不產生第二份名單。 |
| 移除指派                     | 刪除指定組織的指派。依賴這筆指派的授權即失效，其他組織的指派與企業成員名單維持有效。                                                                                |

直接成員角色異動與最後一位 Owner 的保護條件見[資格治理矩陣](authorization.md#操作矩陣)。

[Enterprise 實作](../../backend/internal/business/enterprise/)
