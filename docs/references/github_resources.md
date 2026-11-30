# GitHub 資源與授權對照

查閱日期為 2026-11-30。產品文件描述可觀察行為，REST 和 GraphQL 描述公開契約。本表只作設計依據。

| GitHub 公開模型                                                                                                                                                                                                                                                    | 本專案採用範圍                              |
| ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ------------------------------------------- |
| User 具有帳號 ID 與登入名稱，Repository owner 可為 User 或 Organization。[REST Users](https://docs.github.com/en/rest/users/users)                                                                                                                                 | 採穩定內部 ID，外部身分另行綁定。           |
| Enterprise 與 Organization 各有角色；Team 對特定庫取得存取權，Repository 提供分級權限。[權限文件](https://docs.github.com/en/organizations/managing-user-access-to-your-organizations-repositories/managing-repository-roles/repository-roles-for-an-organization) | 角色須帶 Scope；不照搬 GitHub 角色清單。    |
| Project 管理權與其中來源項目的可見性分開。[Projects 存取控制](https://docs.github.com/en/issues/planning-and-tracking-with-projects/managing-your-project/managing-access-to-your-projects)                                                                        | 查來源資料必須重新驗權。                    |
| Milestone 由庫定位，可關聯 Issue 和 PR，呈現期限及完成比例。[REST](https://docs.github.com/en/rest/issues/milestones)                                                                                                                                              | 本庫只以 Issue 計數，沿用既有狀態值。       |
| Label 定義隸屬庫，具有名稱、顏色與描述，另有套用至 Issue 的操作。[REST](https://docs.github.com/en/rest/issues/labels)                                                                                                                                             | 定義與 Assignment 分別寫入，引用穩定 ID。   |
| Wiki 提供庫內頁面及修訂歷史。[產品文件](https://docs.github.com/en/communities/documenting-your-project-with-wikis/about-wikis)                                                                                                                                    | 採 Page 與 Revision，儲存引擎由本專案決定。 |

GitHub MCP 讀取 github/docs 的 About milestones；REST 列舉 github/docs 的 labels；GraphQL 查詢同庫的 owner 類型、labels 與 milestones 下的 closed issue 數。這些查詢驗證外部資源導航，不揭示服務或交易邊界。[GraphQL 物件](https://docs.github.com/en/graphql/reference/objects)
