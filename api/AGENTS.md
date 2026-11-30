# API 契約指引

- 依[API 規範](../docs/standards/api.md)修改 `contract/`，從儲存庫根目錄透過 Node wrapper 執行 `pnpm api:generate` 與 `pnpm api:check`。
- 共用錯誤格式讀取[傳輸 schema](contract/common/transport.yaml)；業務操作讀取[資源模型](../docs/design/resource_model.md)。
