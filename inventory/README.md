# 公共清单契约

`github.com/winezer0/scago/inventory` 拥有与平台无关的模型、确定性身份、来源绑定、合并、图引用校验和 JSON 保存读回。`github.com/winezer0/scago/sbom` 拥有 CycloneDX JSON/XML、SPDX JSON/Tag-Value 导入与 CycloneDX JSON 导出。`github.com/winezer0/scago/versionaudit` 提供共享声明解析、版本比较、具体版本校验、显式端点候选和目录缓存工具；`github.com/winezer0/scago/versionaudit/mavenversion` 提供 Maven 原生硬约束解析、满足性判断和普通版本偏好。依赖方向为 Maven 子包调用通用包，通用包不依赖子包。原生图遍历、版本目录配置、审计策略、漏洞匹配、数据库、权限和任务调度由调用方负责。

内部格式为 `scago-inventory-json`，`schema_version` 为 `1.0`。`Unmarshal` 拒绝未知版本、悬空引用和超出图预算的输入；HTTP/CLI 适配器还须限制原始字节数。标准 SBOM 经过导入转换进入该格式，不使用平台专属属性作为事实。

## 身份标识

由 inventory 生成的组件、节点、声明、关系、查询和决策标识，使用类型前缀及 SHA-256 摘要前 128 位；哈希部分固定为 32 个小写十六进制字符。标识是不透明引用，调用方不应从哈希内容推导业务属性。`Normalize` 原样保留已有非空标识；`WithOrigin` 会按绑定后的来源重新生成标识，并同步更新图和声明引用。JSON 结构未变化，`schema_version` 仍为 `1.0`。

```go
parsed, err := sbom.Parse(data, "", "", 50000, 200000)
if err != nil {
    return err
}
origin := inventory.Origin{
    Kind: inventory.OriginImport, AnalyzerID: inventory.OriginImport,
    RunID: runID, InputSnapshot: snapshotDigest,
}
document := inventory.WithOrigin(parsed.Document, origin)
encoded, err := inventory.Marshal(document)
```

示例中的 `data`、运行引用及输入摘要由调用方提供。保存 `encoded` 可完整恢复清单；需要对外标准 BOM 时调用 `sbom.MarshalCycloneDX(document)`。

| 对象 | 责任与身份 |
|---|---|
| `Component` | PURL（保留 qualifiers）与匹配上下文定义组件；无 PURL 时使用来源及原始引用，不仅按名称合并 |
| `Node` | 一次依赖实例；模块、框架、发行版、架构等上下文与原始引用不因组件合并而丢失 |
| `Relation` | 独立图内的有向关系；关联具体声明，禁止从包级投影恢复来源路径 |
| `Declaration` | 每次声明的版本、原始/生效作用域、可选性、条件和排除；未知可选性为 `nil` |
| `Decision` | 覆盖、替换与版本仲裁的原值、生效值、适用上下文和原生证据；不能由适配器猜测 |
| `Reference` / `Location` | 分析器、运行、输入快照、原节点/边和可用文件位置；坐标缺失保持未知，已知坐标明确基数、单位及端点语义 |
| `Origin` / `ToolDeclarations` | 平台实际执行来源与输入文档自称工具分开，导入工具不能冒充实际执行分析器 |
| `Result` / `Results` | 每个来源最新发布结果及覆盖状态；保留独立图，`Merge` 生成供扫描的整合清单 |

`ComponentID`、`QueryID` 和实例 ID 分开。相同 PURL 的不同框架或发行版不能因漏洞查询目标类似而错误合并。`Merge` 按来源键排序，保留冲突声明和证据；失败来源不贡献事实，仍贡献诊断。`edges` 是包级便利投影，`nodes`/`relations` 是路径权威来源。

标准 CycloneDX 输出只承诺标准事实与可表达的依赖图往返。使用标准 tools、evidence identity 与 occurrences 表达可表达的来源；声明范围、仲裁过程、候选审计和完整坐标通过内部 JSON、平台 API/报告提供。不会写入或解释旧的 `tanspec:*` 属性。

13 类生态身份与限定符回归位于 `sbom/ecosystem_test.go`。导入能力不等于生态解析、范围解释或版本目录能力；这些能力由消费项目逐项登记。
