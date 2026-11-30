# 里程碑

Milestone 模組透過 Repository 的讀取契約取得庫範圍，寫入時在同一交易重查協作資格。以同庫 MilestoneID 定位資源，新建里程碑以平台 UserID 記錄 CreatorID。驗收涵蓋建立者仍有庫權時可修改、撤權後遭拒。[現行里程碑交易](../../backend/internal/business/milestone/adapter/firestore/milestones.go)

Repository 內的里程碑集合工作項目並呈現進度。Milestone 以渠道、RepositoryID、MilestoneID 定位，獨立保存標題、說明、可選曆日期限、建立者與版本。Project 組織跨資源工作；Issue 擁有自己的單一可選 milestone 引用。

有效庫協作者可列舉、建立及引用；更新另限建立者。建立為 open，可完成或重開。到期與進度均不自動切換狀態。建立與變更歷史表達誰在何時提交有效版本，與收據同屬 Milestone。有效變更及歷史原子提交，無變化不增加版本。[欄位與重送規則](state_transition.md#里程碑更新與進度計算)

Issue 分類命令在同一提交核對目標庫與里程碑；查詢端依 Issue 提供的同庫分組計數呈現 completed／全部，全部包含 open、in-progress、completed。零分母顯示尚無事項。Issue 提供各狀態計數，Milestone 的領域模型推導總數與完成數。進度不反寫里程碑。驗收包含移出事項後分母下降、跨庫指派零寫入、兩人同版更新至多一次成功，以及原建立者退出後不可藉建立歷史繼續編輯。[公開契約](../../api/contract/repository/milestones.yaml)
