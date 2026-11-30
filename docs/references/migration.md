# 參考文件遷移

此表記錄原始頁面在整併後的入口。原始內容可在基準提交 `b1d21c982ac4e3c09358f42c6dbb399c7d9c0656` 查閱。

| 原始文件                                       | 處理           | 現行位置                                                                                                          |
| ---------------------------------------------- | -------------- | ----------------------------------------------------------------------------------------------------------------- |
| `ddd_hexagonal/README.md`                      | 整合重複說明   | [DDD 與六邊形架構參考](ddd_hexagonal/README.md#readme)                                                            |
| `ddd_hexagonal/adapter.md`                     | 整合重複說明   | [轉接器（Adapter）](ddd_hexagonal/hexagonal_architecture.md#adapter)                                              |
| `ddd_hexagonal/aggregate.md`                   | 遷移至主題章節 | [聚合與聚合根（Aggregate / Aggregate Root）](ddd_hexagonal/aggregate.md#aggregate)                                |
| `ddd_hexagonal/aggregate_root.md`              | 整合重複說明   | [聚合根（Aggregate Root）](ddd_hexagonal/aggregate.md#aggregate-root)                                             |
| `ddd_hexagonal/anti_corruption_layer.md`       | 遷移至主題章節 | [防腐層（Anti Corruption Layer）](ddd_hexagonal/context_integration.md#anti-corruption-layer)                     |
| `ddd_hexagonal/application_service.md`         | 遷移至主題章節 | [應用服務（Application Service）](ddd_hexagonal/application_service.md#application-service)                       |
| `ddd_hexagonal/architecture_testing.md`        | 遷移至主題章節 | [架構測試（Architecture Testing）](ddd_hexagonal/testing.md#architecture-testing)                                 |
| `ddd_hexagonal/bounded_context.md`             | 遷移至主題章節 | [限界上下文（Bounded Context）](ddd_hexagonal/strategic_design.md#bounded-context)                                |
| `ddd_hexagonal/bounded_context_integration.md` | 遷移至主題章節 | [限界上下文整合（Bounded Context Integration）](ddd_hexagonal/context_integration.md#bounded-context-integration) |
| `ddd_hexagonal/command.md`                     | 遷移至主題章節 | [命令（Command）](ddd_hexagonal/application_service.md#command)                                                   |
| `ddd_hexagonal/composition_root.md`            | 遷移至主題章節 | [組裝根（Composition Root）](ddd_hexagonal/hexagonal_architecture.md#composition-root)                            |
| `ddd_hexagonal/consistency.md`                 | 遷移至主題章節 | [一致性與交易（Consistency）](ddd_hexagonal/consistency.md#consistency)                                           |
| `ddd_hexagonal/context_map.md`                 | 遷移至主題章節 | [上下文映射圖（Context Map）](ddd_hexagonal/context_integration.md#context-map)                                   |
| `ddd_hexagonal/context_mapping.md`             | 遷移至主題章節 | [上下文映射（Context Mapping）](ddd_hexagonal/context_integration.md#context-mapping)                             |
| `ddd_hexagonal/context_mapping_patterns.md`    | 遷移至主題章節 | [上下文整合模式（Context Mapping Patterns）](ddd_hexagonal/context_integration.md#context-mapping-patterns)       |
| `ddd_hexagonal/core_subdomain.md`              | 遷移至主題章節 | [核心子域（Core Subdomain）](ddd_hexagonal/strategic_design.md#core-subdomain)                                    |
| `ddd_hexagonal/cqrs.md`                        | 遷移至主題章節 | [讀寫職責分離（CQRS）](ddd_hexagonal/advanced_patterns.md#cqrs)                                                   |
| `ddd_hexagonal/dependency_inversion.md`        | 遷移至主題章節 | [依賴反轉（Dependency Inversion）](ddd_hexagonal/hexagonal_architecture.md#dependency-inversion)                  |
| `ddd_hexagonal/dependency_rule.md`             | 整合重複說明   | [依賴規則（Dependency Rule）](ddd_hexagonal/hexagonal_architecture.md#dependency-rule)                            |
| `ddd_hexagonal/design_diagrams.md`             | 整合重複說明   | [DDD 與六邊形架構圖解](ddd_hexagonal/README.md#design-diagrams)                                                   |
| `ddd_hexagonal/design_guide.md`                | 整合重複說明   | [DDD 設計](ddd_hexagonal/README.md#design-guide)                                                                  |
| `ddd_hexagonal/design_process.md`              | 遷移至主題章節 | [從領域探索到六邊形架構](ddd_hexagonal/README.md#design-process)                                                  |
| `ddd_hexagonal/domain.md`                      | 遷移至主題章節 | [領域（Domain）](ddd_hexagonal/strategic_design.md#domain)                                                        |
| `ddd_hexagonal/domain_authorization.md`        | 遷移至主題章節 | [領域授權與業務規則](ddd_hexagonal/domain_rules.md#domain-authorization)                                          |
| `ddd_hexagonal/domain_command.md`              | 遷移至主題章節 | [領域命令（Domain Command）](ddd_hexagonal/application_service.md#domain-command)                                 |
| `ddd_hexagonal/domain_contract.md`             | 遷移至主題章節 | [上下文公開契約](ddd_hexagonal/context_integration.md#domain-contract)                                            |
| `ddd_hexagonal/domain_error.md`                | 遷移至主題章節 | [領域錯誤（Domain Error）](ddd_hexagonal/domain_rules.md#domain-error)                                            |
| `ddd_hexagonal/domain_event.md`                | 遷移至主題章節 | [領域事件（Domain Event）](ddd_hexagonal/domain_event.md#domain-event)                                            |
| `ddd_hexagonal/domain_event_handler.md`        | 整合重複說明   | [領域事件處理器（Domain Event Handler）](ddd_hexagonal/domain_event.md#domain-event-handler)                      |
| `ddd_hexagonal/domain_model.md`                | 遷移至主題章節 | [領域模型（Domain Model）](ddd_hexagonal/domain_model.md#domain-model)                                            |
| `ddd_hexagonal/domain_model_review.md`         | 遷移至主題章節 | [領域模型審查](ddd_hexagonal/README.md#domain-model-review)                                                       |
| `ddd_hexagonal/domain_modeling.md`             | 遷移至主題章節 | [領域建模（Domain Modeling）](ddd_hexagonal/domain_model.md#domain-modeling)                                      |
| `ddd_hexagonal/domain_policy.md`               | 遷移至主題章節 | [領域政策（Domain Policy）](ddd_hexagonal/domain_rules.md#domain-policy)                                          |
| `ddd_hexagonal/domain_primitive.md`            | 遷移至主題章節 | [領域基本型別（Domain Primitive）](ddd_hexagonal/domain_model.md#domain-primitive)                                |
| `ddd_hexagonal/domain_service.md`              | 遷移至主題章節 | [領域服務（Domain Service）](ddd_hexagonal/domain_rules.md#domain-service)                                        |
| `ddd_hexagonal/domain_testing.md`              | 遷移至主題章節 | [領域測試（Domain Testing）](ddd_hexagonal/testing.md#domain-testing)                                             |
| `ddd_hexagonal/driven_adapter.md`              | 遷移至主題章節 | [出站轉接器（Driven Adapter）](ddd_hexagonal/hexagonal_architecture.md#driven-adapter)                            |
| `ddd_hexagonal/driven_port.md`                 | 遷移至主題章節 | [出站埠（Driven Port）](ddd_hexagonal/hexagonal_architecture.md#driven-port)                                      |
| `ddd_hexagonal/driving_adapter.md`             | 遷移至主題章節 | [入站轉接器（Driving Adapter）](ddd_hexagonal/hexagonal_architecture.md#driving-adapter)                          |
| `ddd_hexagonal/driving_port.md`                | 遷移至主題章節 | [入站埠（Driving Port）](ddd_hexagonal/hexagonal_architecture.md#driving-port)                                    |
| `ddd_hexagonal/entity.md`                      | 遷移至主題章節 | [實體（Entity）](ddd_hexagonal/domain_model.md#entity)                                                            |
| `ddd_hexagonal/event_sourcing.md`              | 遷移至主題章節 | [事件溯源（Event Sourcing）](ddd_hexagonal/advanced_patterns.md#event-sourcing)                                   |
| `ddd_hexagonal/eventstorming.md`               | 遷移至主題章節 | [EventStorming 領域探索](ddd_hexagonal/strategic_design.md#eventstorming)                                         |
| `ddd_hexagonal/eventual_consistency.md`        | 遷移至主題章節 | [最終一致性（Eventual Consistency）](ddd_hexagonal/consistency.md#eventual-consistency)                           |
| `ddd_hexagonal/factory.md`                     | 遷移至主題章節 | [工廠（Factory）](ddd_hexagonal/domain_model.md#factory)                                                          |
| `ddd_hexagonal/generic_subdomain.md`           | 遷移至主題章節 | [通用子域（Generic Subdomain）](ddd_hexagonal/strategic_design.md#generic-subdomain)                              |
| `ddd_hexagonal/hexagonal_architecture.md`      | 遷移至主題章節 | [六邊形架構（Hexagonal Architecture）](ddd_hexagonal/hexagonal_architecture.md#hexagonal-architecture)            |
| `ddd_hexagonal/idempotency.md`                 | 遷移至主題章節 | [冪等（Idempotency）](ddd_hexagonal/consistency.md#idempotency)                                                   |
| `ddd_hexagonal/identity.md`                    | 遷移至主題章節 | [識別（Identity）](ddd_hexagonal/domain_model.md#identity)                                                        |
| `ddd_hexagonal/integration_event.md`           | 遷移至主題章節 | [整合事件（Integration Event）](ddd_hexagonal/domain_event.md#integration-event)                                  |
| `ddd_hexagonal/invariant.md`                   | 遷移至主題章節 | [不變條件（Invariant）](ddd_hexagonal/aggregate.md#invariant)                                                     |
| `ddd_hexagonal/model_evolution.md`             | 遷移至主題章節 | [契約與模型演進](ddd_hexagonal/context_integration.md#model-evolution)                                            |
| `ddd_hexagonal/optimistic_concurrency.md`      | 遷移至主題章節 | [樂觀並行控制（Optimistic Concurrency）](ddd_hexagonal/consistency.md#optimistic-concurrency)                     |
| `ddd_hexagonal/outbox_pattern.md`              | 遷移至主題章節 | [交易式待送紀錄（Transactional Outbox）](ddd_hexagonal/domain_event.md#outbox-pattern)                            |
| `ddd_hexagonal/port.md`                        | 整合重複說明   | [埠（Port）](ddd_hexagonal/hexagonal_architecture.md#port)                                                        |
| `ddd_hexagonal/process_manager.md`             | 遷移至主題章節 | [流程管理器（Process Manager）](ddd_hexagonal/advanced_patterns.md#process-manager)                               |
| `ddd_hexagonal/query.md`                       | 遷移至主題章節 | [查詢（Query）](ddd_hexagonal/application_service.md#query)                                                       |
| `ddd_hexagonal/repository.md`                  | 遷移至主題章節 | [儲存庫模式（Repository）](ddd_hexagonal/consistency.md#repository)                                               |
| `ddd_hexagonal/saga.md`                        | 遷移至主題章節 | [Saga：跨交易流程與補償](ddd_hexagonal/advanced_patterns.md#saga)                                                 |
| `ddd_hexagonal/specification.md`               | 遷移至主題章節 | [規格物件（Specification）](ddd_hexagonal/domain_rules.md#specification)                                          |
| `ddd_hexagonal/state_machine.md`               | 遷移至主題章節 | [領域狀態機](ddd_hexagonal/domain_rules.md#state-machine)                                                         |
| `ddd_hexagonal/subdomain.md`                   | 遷移至主題章節 | [子域（Subdomain）](ddd_hexagonal/strategic_design.md#subdomain)                                                  |
| `ddd_hexagonal/supporting_subdomain.md`        | 遷移至主題章節 | [支援子域（Supporting Subdomain）](ddd_hexagonal/strategic_design.md#supporting-subdomain)                        |
| `ddd_hexagonal/transaction.md`                 | 整合重複說明   | [交易（Transaction）](ddd_hexagonal/consistency.md#transaction)                                                   |
| `ddd_hexagonal/ubiquitous_language.md`         | 遷移至主題章節 | [通用語言（Ubiquitous Language）](ddd_hexagonal/strategic_design.md#ubiquitous-language)                          |
| `ddd_hexagonal/unit_of_work.md`                | 整合重複說明   | [工作單元（Unit Of Work）](ddd_hexagonal/consistency.md#unit-of-work)                                             |
| `ddd_hexagonal/upstream_downstream.md`         | 遷移至主題章節 | [上游／下游（Upstream / Downstream）](ddd_hexagonal/context_integration.md#upstream-downstream)                   |
| `ddd_hexagonal/use_case.md`                    | 遷移至主題章節 | [用例（Use Case）](ddd_hexagonal/application_service.md#use-case)                                                 |
| `ddd_hexagonal/value_object.md`                | 遷移至主題章節 | [值物件（Value Object）](ddd_hexagonal/domain_model.md#value-object)                                              |
| `external_systems.md`                          | 保留獨立入口   | [external_systems](external_systems.md)                                                                           |
| `line_commands.md`                             | 保留獨立入口   | [line_commands](line_commands.md)                                                                                 |
