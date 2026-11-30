# DDD 與六邊形架構參考

本目錄提供通用設計方法。案例與圖表為假設性示例，專案現況請查[設計文件](../../design/)與[架構邊界](../../architecture/boundaries.md)。[工程規範](../../standards/engineering.md)說明本庫工程約束。

## 按問題查閱

| 要回答的問題                           | 入口                                     |
| -------------------------------------- | ---------------------------------------- |
| 誰擁有詞義與業務決策？                 | [戰略設計](strategic_design.md)          |
| 外部事實從哪裡來？誰承擔契約變更？     | [上下文整合](context_integration.md)     |
| 要追蹤身分、表達值，還是封裝建立？     | [領域模型](domain_model.md)              |
| 哪些狀態在一次成功異動後必須共同成立？ | [聚合與不變條件](aggregate.md)           |
| 誰可以做、現在能否做、拒絕表示什麼？   | [領域規則](domain_rules.md)              |
| 誰協調操作、保存與回應？               | [用例與應用服務](application_service.md) |
| 技術如何接入？程式碼依賴誰？           | [六邊形架構](hexagonal_architecture.md)  |
| 如何處理競爭、部分失敗及重送？         | [一致性與保存](consistency.md)           |
| 哪些已提交的事實值得發布？             | [領域事件](domain_event.md)              |
| 簡單方案無法滿足哪些已證實的需求？     | [進階模式](advanced_patterns.md)         |
| 如何證明規則、交易與邊界成立？         | [測試](testing.md)                       |

## 從領域探索到六邊形架構

以「員工補正一筆班次」為例，前五步釐清問題、語言與合作邊界，後兩步把業務決策落到程式。測試或業務訪談若揭露不同語意，可以回頭修正前面的判斷。

| 階段                                        | 在補正案例要回答的問題                                                                 | 可核對的產出                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| ------------------------------------------- | -------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1. Domain Discovery（領域探索）             | 誰提出補正？何時生效？                                                                 | 以 [EventStorming](strategic_design.md#eventstorming-領域探索) 探索申請、取消、審核與結果，核對成功與拒絕案例。                                                                                                                                                                                                                                                                                                                                     |
| 2. Subdomain Classification（子域分類）     | 哪些能力構成產品優勢？哪些是支援或可採購的能力？                                       | 列出分類理由及尚待產品驗證的假設。                                                                                                                                                                                                                                                                                                                                                                                                                  |
| 3. Bounded Context Design（限界上下文設計） | 誰提供可信身分？誰決定此人能否核准這筆班次？                                           | 畫出身分與出勤的責任邊界，列明各自擁有的規則。                                                                                                                                                                                                                                                                                                                                                                                                      |
| 4. Ubiquitous Language（通用語言）          | 「補正申請」「審核決定」「生效紀錄」分別指什麼？                                       | 用相同詞彙描述介面、領域行為與驗收案例。                                                                                                                                                                                                                                                                                                                                                                                                            |
| 5. Context Mapping（上下文映射）            | 出勤接收哪些身分事實？變更會影響哪一方？                                               | 畫出有方向及契約標籤的 Context Map，記錄整合方式。                                                                                                                                                                                                                                                                                                                                                                                                  |
| 6. Tactical Design（戰術設計）              | 哪個 Entity 有穩定身分？哪些值按內容相等？哪些規則需要同時成立？複雜物件如何完整建立？ | 區分 [Entity](domain_model.md#實體entity) 與 [Value Object](domain_model.md#值物件value-object)，依 [Invariant](aggregate.md#不變條件invariant) 評估 [Aggregate](aggregate.md#聚合與聚合根aggregate--aggregate-root) 邊界；選擇 [Factory](domain_model.md#工廠factory)、[Repository](consistency.md#儲存庫模式repository)、[Domain Service](domain_rules.md#領域服務domain-service) 與必要的 [Domain Event](domain_event.md#領域事件domain-event)。 |
| 7. Hexagonal Architecture（六邊形架構）     | 哪一層執行用例？如何在最新資料上做決策並原子寫回？                                     | 以 [Application Service](application_service.md#應用服務application-service) 協調用例，依[六邊形架構](hexagonal_architecture.md#六邊形架構hexagonal-architecture)定義 Port／Adapter 與依賴方向，並明列[一致性](consistency.md#一致性與交易consistency)、併發及重送的驗收需求。                                                                                                                                                                      |

完成各階段後依[模型審查](../../workflows/refactoring.md#領域模型審查)核對規則擁有者、反例、公開契約與設計驗收證據。

## 設計圖解

[上下文圖](context_integration.md#上下文映射圖context-map)標明契約影響方向，[聚合圖](aggregate.md#聚合與聚合根aggregate--aggregate-root)標明異動入口及身分引用，[六邊形架構圖](hexagonal_architecture.md#執行流程與程式依賴)分開描述執行與程式碼依賴。用圖回答具體問題，先標註範圍、箭頭語意及現況或示例。
