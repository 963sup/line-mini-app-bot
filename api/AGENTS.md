# API module guidance

- 依[API 規範](../docs/standards/api.md)修改 `contract/`，使用儲存庫現有的產生與檢查命令。
- 共用錯誤格式讀取[傳輸 schema](contract/common/transport.yaml)；業務操作讀取[資源模型](../docs/design/resource_model.md)。
