# 公共清单契约

`github.com/winezer0/scago/inventory` 拥有与平台无关的模型、确定性身份、来源绑定、合并、图引用校验和 JSON 保存读回。`github.com/winezer0/scago/sbom` 拥有 CycloneDX JSON/XML、SPDX JSON/Tag-Value 导入与 CycloneDX JSON 导出。`github.com/winezer0/scago/versionaudit` 提供共享声明解析、版本比较、具体版本校验、显式端点候选和目录缓存工具；`github.com/winezer0/scago/versionaudit/mavenversion` 提供 Maven 原生硬约束解析、满足性判断和普通版本偏好。依赖方向为 Maven 子包调用通用包，通用包不依赖子包。原生图遍历、版本目录配置、审计策略、漏洞匹配、数据库、权限和任务调度由调用方负责。

内部格式为 `scago-inventory-json`，`schema_version` 为 `1.6`，Result 信封使用相同版本。`Unmarshal` 拒绝其他版本、悬空引用、跨图关系和超出图预算的输入；HTTP/CLI 适配器还须限制原始字节数。拒绝读取或重新发布 1.0/1.1/1.2/1.3/1.4/1.5，不提供自动转换，当前消费需重新分析；本轮保留历史 scago 原始产物，冻结 OpenSCA/MurphySec 结果仍按各自契约保存。标准 SBOM 经过导入转换进入该格式，不使用平台专属属性作为事实。

## 身份标识

由 inventory 生成的组件、节点、声明、关系、查询和决策标识，使用类型前缀及 SHA-256 摘要前 64 位；哈希部分固定为 16 个小写十六进制字符。标识是不透明引用，调用方不应从哈希内容推导业务属性。`Normalize` 保留已有非空标识，合并相同身份的重复组件观察；冲突标识留给校验器拒绝。`WithOrigin` 会按绑定后的来源重新生成标识，并同步更新图和声明引用。声明身份包含包变换起点 `subject_purl`，决策身份包含值类型；省略值类型与显式 version 的含义和生成标识一致。`Result.scope` 在未投影的结果中省略。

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
| `Graph` | 独立解析图的执行来源、入口、模块、场景及生产者原始引用；实例必须引用存在的 `graph_id` |
| `Node` | 一次依赖实例；模块、框架、发行版、架构等上下文与原始引用不因组件合并而丢失 |
| `Relation` | 独立图内的有向关系；关联具体声明，禁止从包级投影恢复来源路径 |
| `Declaration` | 每次声明的版本、原始/生效作用域、可选性、条件和排除；未知可选性为 `nil` |
| `Decision` | 覆盖、替换与版本仲裁的原值、生效值、适用上下文和原生证据；不能由适配器猜测 |
| `Reference` / `Location` | 分析器、运行、输入快照、原节点/边和可用文件位置；坐标缺失保持未知，已知坐标明确基数、单位及端点语义 |
| `Origin` / `ToolDeclarations` | 平台实际执行来源与输入文档自称工具分开，导入工具不能冒充实际执行分析器 |
| `Result` / `Results` | 每个来源最新发布结果及覆盖状态；保留独立图，`Merge` 生成供扫描的整合清单 |

`Graph` 是实例路径的边界，`entry/module/scenario` 是公共字段，对应同名 Context 键，不绑定 Maven。原生引擎可用 `Graph.OriginalRef` 区分同入口的独立图；它不是目标条件，未知场景不得编造为已知 OS/profile。`Relation` 两端必须属于同一图；节点、声明和决策中已提供的同名上下文必须与其图一致。`WithOrigin` 同步重绑定图、节点及全部下游引用；不同运行或配置的图不能因 PURL 相同而合并。Go 内存构造可省略图字段，由 `Normalize` 从公共上下文构造默认图；已提供的错误图引用不会被修复，读取 1.3 JSON 时也不会补猜已有节点的缺失归属或直接性。

`Node.directness` 为 `direct/transitive/unknown`。Maven 显式发布实例直接性；普通构造可从项目根依赖路径取得直接/传递证据，无路径证据保持 unknown。`Component.Direct` 只作聚合摘要，不能把 false 当成已知传递依赖。`ForScope(DirectOnly: true)` 保留 unknown 并产生 `directness_unknown` 覆盖诊断，因此不会把未知依赖静默删成 complete 空结果。

`Document.resolution` 是可选的通用上下文，公共字段为 policy/fingerprint/source_path/limits；可选 `resolution.maven` 保存 Maven 专属输入，其 environment 直接使用 MavenEnvironment。非 Maven 或上游未提供时不填 Maven 对象，也不从空值推断已关闭网络或没有限制。Maven 解析的有效配置包括：版本化策略、目标 OS/JDK/profile、属性名、显式仓库/镜像、限制、来源能力及配置指纹。属性值和仓库凭据不写入该上下文，实际值参与 SHA-256 指纹；禁止在保存/重读时附带属性明文。`Origin.ConfigFingerprint` 缺省使用该指纹，调用方已提供的执行指纹保持原值。回调仅记录是否提供，不能从指纹推断回调实现相同，宿主可另绑定更强执行身份。范围投影深拷贝并保留上下文；`Merge` 不合成多来源解析配置，权威上下文保存在各独立 Result。标准 CycloneDX 导出不承诺保留图归属、直接性未知或完整解析上下文。

`ComponentID`、`QueryID` 和实例 ID 分开。相同 PURL 的不同框架或发行版不能因漏洞查询目标类似而错误合并。`Merge` 按来源键排序，保留冲突声明和证据；失败来源不贡献事实，仍贡献诊断。`edges` 是包级便利投影，`nodes`/`relations` 是路径权威来源。

## 类型化目标事实与工具用途

目标输入统一使用 MavenEnvironment；jvm_bitness 仅接受 32/64，0/省略为未知，不由 arch 推断。linux_release 由调用者提供：nil/省略表示未知，{"id":""} 表示明确没有可用发行版；非空 ID 的发行版自身也是 like。version_id 缺失/null 为未知，version_absent:true 为明确没有版本字段，version_id:"" 是字段存在但为空，不能同时声明存在和不存在。id_like:null/缺失为未知，id_like:[] 为观察后确认没有额外 like。序列化保留这些区别；Clone、Equal、输入校验、解析上下文及配置指纹使用同一份类型契约。

Node.purpose 为 dependency / build_tool，省略表示用途未知。用途属于实例，不进入 ComponentID/QueryID，同包普通依赖与工具实例可以共存。默认 ForMatching 保留所有身份完整的工具候选；只有 Result.ForScope(Scope{ExcludeTools:true}) 排除工具实例和仅归属于这些实例的诊断，普通/未知用途及共享普通路径仍保留。用途不等同于 BOM 生产者工具，也不证明工具在生产环境部署。

标准 CycloneDX 可在组件上携带可选 scago:purpose，导出按实例保留用途；导入仅识别上述已知值。普通第三方文档无需该属性；未知值不用于过滤。用途丢失后仍保留默认候选，只是不能据此排除工具。标准格式仍不承诺完整保留图归属、条件和诊断，完整审计记录使用 scago-json。

## 结果发布与审计范围

Maven 仓库模式新增可选 `Document.analysis`，两种内部 JSON 均保留，单入口保持省略。它描述本次分析边界：`mode=workspace`、根路径、发现是否完整、输入路径/角色/原因/摘要/声明方，以及各独立入口的状态、已构建模型的模块和诊断码。`inputs[].selections` 按入口记录 active/conditional/inactive/unexplored、原因和完成场景的条件，选择与源文件解析成功分开；`projects[].selection_complete` 是目标探索和相关模块边界完整性，不代表传递图完整。inactive 必须有完整选择边界及排除条件，unexplored 不能携带完成的选中证据。声明方仅表示结构归属，不等于已激活，也不授权跨 reactor 源码替代。`Normalize` 深拷贝这些集合，`Unmarshal` 和结果发布校验拒绝不存在的声明方、无状态的入口、重复输入/入口/选择、无效状态、没有完整边界支撑的 inactive，以及未发现/未选中的模块引用。

发现未完成、入口失败或存在 unexplored 输入时不能发布整体 complete。`ForScope` 保留各入口原始完整解析状态；仅依赖诊断可被合法范围投影消除，发现失败、入口失败和未知输入选择始终影响覆盖。确定未激活的输入只产生信息级诊断，不降低覆盖。共享模块可在一个入口 inactive、另一个入口 active，不允许据前者全局排除模块。`Merge` 不拼接不同分析器的发现计划，权威边界留在独立 Result；标准 CycloneDX 只导出标准事实，不承诺保留 `analysis`。同一个组件可同时出现在源项目和被消费角色中，应通过节点角色及路径核对，不能用 `components` 的减少推断丢失依赖。

`selections.reason` 的具体原因由生态解析器拥有；Maven 的禁用、条件不匹配、默认抑制和上级未选中规则见其 README，公共契约不再实现 profile 判断。Maven relocation 复用 `DecisionReplacement`，通过 `value_kind=package` 表达每步 PURL，关联生效节点、原始声明和描述文件证据；不在公共查询中重做 Maven 选择规则。

SDK 原生结果通过 `inventory.NewResult(document, inventory.Execution{Status: ..., Error: ..., Diagnostics: ...})` 发布；它复用 Result 的归一化、引用校验和状态规则，不反向引用引擎。Status 省略表示生产者未声明覆盖，即使扫描无 error 也发布 partial，并附 analysis_coverage_unknown；不能把旧引擎缺少元数据当成完整分析。Error 被保留为任务执行诊断：有事实为 partial，无事实为 failed；返回的 Go error 仅表示契约无法发布，调用方仍可从引擎原 API 获取执行 error。范围投影不会消除未知覆盖或任务执行失败。

OpenSCA 的 `TaskResult.InventoryResult(limits)` 与 MurphySec 的 `Result.InventoryResult()` 在各自仓库将当前原生对象直接适配为该信封；原有 `Inventory` 仍负责仅 Document 的转换，两者共用映射逻辑。不同引擎的 Result 分别保存；平台绑定实际 RunID/输入摘要后再按需 Merge，不先合并包再重建路径。旧 JSON 不能通过新接口自动升级。

缺省状态规则由 `Result.Normalize()` 统一拥有：直接构造 Go Result、NewResult、json.Marshal、ForScope 和 Result 的 CycloneDX 导出均将空 Status 视为覆盖未知，保留 partial 与 analysis_coverage_unknown，重复归一化不重复累计诊断。生产者确认覆盖后必须显式填写 StatusComplete；Maven 的 Scan、Resolve、ResolveWorkspace 已在各自范围内明确声明，实际覆盖缺口仍将其降为 partial。此行为改变了此前直接 Normalize 空状态自动 complete 的未发布草稿规则。已存储 JSON 缺少 status 仍是无效合同，读取端不补造生产者声明。

生态解析器统一返回 `inventory.Result`。`result.Normalize()` 补齐缺失的 schema/来源、归一化事实和诊断并校验；来源或 schema 已有冲突时返回错误，不擅自重新绑定。需要改变执行来源时先显式调用 `WithOrigin`。`result.Validate()` 校验已经发布的结果；组件、实例、声明、关系、决策标识必须唯一，显式引用还必须属于正确的组件和实例，诊断中已知的模块归属必须一致。单纯指向一个存在的标识不代表关联正确。

- `complete`：在已声明的输入和分析范围内，没有报告覆盖缺失。解析器必须为未支持的阶段、未探索的条件、缺失元数据和资源上限产生诊断，不能仅凭 POM 读取成功声明完整。
- `partial`：保留可确认的依赖事实及缺失原因。归一化会把携带覆盖缺失的 `complete` 降为 `partial`；普通 `CoverageNone` 提示不会导致部分失败。没有解释的显式 `partial` 保守保留。
- `failed`：没有可发布的依赖事实；已取得事实的分析应使用 `partial`。配置错误、非法根输入和任务取消仍由解析 API 的 `error` 返回。

`Result.Diagnostics` 保存任务级诊断，`Document.Diagnostics` 保存与事实一起保留的诊断。`AllDiagnostics()` 返回去除完全相同记录的联合视图；不会把相同的聚合次数再累加一次。归一化后相同记录优先留在 Document，两个层级的引用都经过校验。归属不明的问题始终保守保留。

`json.Marshal(result)` 输出经过归一化和校验的结果信封；`json.Unmarshal(data, &result)` 拒绝未知 schema、悬空/错误归属和伪造的完整状态，失败时不改写已有接收值。原有 `inventory.Marshal/Unmarshal` 继续处理 Document。调用方在读取 JSON 前仍须限制原始字节数；`Merge` 是聚合操作，发布边界应先校验各来源的 Result。

`result.ForScope(inventory.Scope{ExcludeDev: true, DirectOnly: true})` 返回独立的审计视图：

- 按模块实例和项目根关系过滤，不能用聚合组件的 `Direct` 判断所有实例。共享依赖的生产路径及其后代继续保留。
- 同步过滤关系、声明、决策和有明确归属的诊断；任务执行问题与未知归属保留。缺少某一条路径不证明其他独立路径也被排除。
- `scope` 随结果保存读回；窄范围中的 `complete` 不代表全量完整。连续投影只会收窄范围，要恢复全量视图必须使用最初保留的 Result。
- 归一化和投影独立持有嵌套 map、条件、排除、可选布尔值、位置坐标及原生证据，修改视图不改变原结果。诊断仅保留部分实例时，无法可靠拆分的原始次数置为未知，不编造次数。

`Decision.value_kind` 区分 `version` 与 `package`：前者的 original/effective 是原始版本表达式与最终版本，后者是包变换步骤的 PURL（包括版本及 qualifiers）。Go 调用方省略值类型时按 version 解释，归一化时补齐；相同的隐式/显式版本决策可以正常去重。不从冒号或名称猜测类型；未知类型与非法包 PURL 在保存/读回时拒绝。包排除决策允许 effective 为空。

`DeclarationResolutions` 同时查询普通组件、项目组件和独立声明的显式决策，返回最终 `Version/PURL/ComponentID/NodeID` 和关联 `DecisionIDs`。包变换必须从附属声明的 `SubjectPURL` 出发，将所有步骤连成唯一、无环的路径并到达该声明关联的生效组件；数组顺序不表示步骤顺序。版本仲裁与最终组件版本也必须一致。重复声明/节点/组件身份、断链、分叉、循环或不一致结果标记 `Conflict`，清空生效身份和版本，仍保留原始决策供解释，不把中间坐标冒充最终版本。排除结果同样不声称生效身份。

独立声明的 NodeID 表示 owner，不能拿 owner 的身份充当依赖；独立声明只返回明确的版本/排除信息。缺少实例图的既有 Go 版本决策仍可查询版本，但不会补造组件身份。未关联的规则观察不会冒充已生效的解析结果；共享节点有多个父实例且缺少显式声明关联时，归一化不猜测所属父边。

范围投影按独立声明的作用域及 owner 路径过滤：项目 owner 的要求属于直接声明，已有已知依赖路径的非项目 owner 的要求属于传递声明；owner 或路径未知时保留。缺失项诊断应引用 DeclarationRef，不能只引用始终保留的项目 owner。诊断同时提供声明和节点引用时，以更具体的声明归属判断是否保留。

组件附属声明按 Relation.DeclarationIDs 归属原始父边。共享目标实例仍直接可达，不代表每条入边声明都属于直接范围；DirectOnly 移除已知传递父边及仅归属这些边的声明／诊断／决策。父路径未知的边，以及无法定位父边的声明保守保留；不会仅凭目标仍存在把已排除路径的诊断保留下来。完整 Result 保持原图，投影视图不能用来恢复全部依赖路径。

过滤声明时同步重算包级 DeclaredVersion 摘要；没有剩余声明则清空摘要，避免 JSON 规范化从兼容摘要重新生成已排除的声明。仅剩一致表达式时才汇总该值，冲突保持空值；选中版本不受影响。

`PackageEdges` 从实例图生成便利投影。`Normalize` 保留旧格式已提供的包级边，包括无法映射到实例的原始引用；不能据此重建或证明某个来源的路径。`ForMatching` 只选择身份完整、有版本且生态可识别的依赖，不再默认排除 development-only；任务明确排除开发依赖时先调用 `Result.ForScope(Scope{ExcludeDev: true})`。这是匹配视图的行为变化，消费方须显式传递审计范围。存在实例图时同步裁剪图和决策，并清理被移除的诊断引用。

标准 CycloneDX 输出只承诺标准事实与可表达的依赖图往返。使用标准 tools、evidence identity 与 occurrences 表达可表达的来源；声明范围、仲裁过程、候选审计和完整坐标通过内部 JSON、平台 API/报告提供。不会写入或解释旧的 `tanspec:*` 属性。

有实例图时，`ForMatching` 按实例角色选择候选：纯项目根不参与匹配；同身份存在依赖实例时，从统一事实中恢复其版本化候选，包括 reactor 消费实例以及来源未知的依赖实例。不根据模型来自源码还是仓库推断审计资格，也不声称组件实际部署。先调用 `Result.ForScope` 后再生成候选，已排除的消费实例不会被同身份项目根恢复。根的去版本展示使用独立组件引用，保留消费实例原有版本、ID、声明、条件和路径；不同源版本可共享去版本的根展示事实，其图实例仍各自独立。无实例图时维持原有包级根排除兼容行为，不凭 PURL 构造消费证据。

此项修复改变匹配候选范围，不改变完整 Document 的事实归类，不新增来源字段或查询入口。schema 1.6 标记按实例角色保留候选的语义保证；即使字段结构相同，1.5 结果也不能视为具备该保证。消费方应使用 `ForMatching` 的结果，不应以 `Document.Components` 直接代替审计候选；组件事实可能存于 `ProjectComponents`。标准导出分别保留根及消费实例的 `bom-ref`，普通第三方 SBOM 无需增加扩展。

`sbom.MarshalCycloneDX(document)` 继续只投影文档，不推断执行状态。`sbom.MarshalCycloneDXResult(result)` 校验 Result 后复用同一投影，增加小型生产者摘要：`scago:analysis-status`、`scago:audit-scope`（Scope JSON）、`scago:projection`（inventory / conditional-candidates）、`scago:full-result-format`，以及存在缺口时的 `scago:incomplete-reasons`（诊断码 JSON 数组）。不把全部 Result 嵌入 properties，不宣称标准格式可恢复条件或执行上下文。完整审计依据仍为 Result JSON；complete 候选汇总也不证明所有组件同时部署。

第三方 CycloneDX JSON/XML 不需要这些扩展。导入时已知摘要及 `opensca:diagnostic/error` 只转换为明确标注的生产者声明诊断，不改变组件、版本、过滤范围或执行来源；partial/failed 声明保留覆盖告警，complete 声明不能证明上游完整。未知扩展不导致组件被拒绝。没有完整性声明只表示无法判断上游覆盖，不能由缺少声明推断原项目无遗漏；平台需分开记录输入解析、上游覆盖和数据库查询覆盖。

13 类生态身份与限定符回归位于 `sbom/ecosystem_test.go`。导入能力不等于生态解析、范围解释或版本目录能力；这些能力由消费项目逐项登记。

此前 1.3 开发阶段统一 SDK 结构时，ResolutionContext 已拒绝未发布的平铺草稿及未知上下文字段，防止环境信息被静默忽略。当前契约为 1.6，旧版本整体拒绝，历史原始产物继续保留，需当前结构时重新分析。完整 Maven 环境位于 `resolution.maven.environment`；这不是旧版 JSON 迁移支持。

### Maven 命令上下文（1.5 引入，当前契约 1.6）

`resolution.maven.mode=command` 与 static 独立。`command` 记录真实 executable、固定插件、Maven/Java 版本、已知 OS、聚合执行退出码及有效 timeout_nanos/max_tree_bytes/max_tree_depth；负数限制拒绝读取。外部引擎未提供的事实可保持未知，不能填入静态假设。命令模式不要求静态探索和累计元数据配置；公共图上限仍记录在 ResolutionContext.Limits。源码 Wrapper 的观察事实可以附着原生图，仍标明声明版本来源和 build_tool 用途，不冒充原生解析版本。当前 schema 为 1.6；命令上下文字段不变，旧版拒绝读取，历史产物保留。

Document 与 Result 的读取、序列化、Result 范围投影和 CycloneDX 导出均拒绝显式声明的旧内部版本。Go 构造阶段可省略版本，由当前契约补齐；这不提供旧 JSON 转换。外层与内层版本必须一致，失败读取不覆盖原接收值。第三方 CycloneDX 的 `specVersion: 1.5` 属于另一协议，仍可正常导入，不能与 scago 内部 schema 混淆。

### Maven 探索与累计元数据配置（1.4）

MavenResolutionContext.Exploration 使用共享 MavenExplorationLimits，记录实际生效的 MaxAttempts、MaxCompleted。零值只允许作为 SDK 输入选择默认值；存储的 Maven 上下文缺少有效正数限制时拒绝读取，不能把旧结果解释为带有新保证。没有 Maven 输入事实的原生引擎可继续不提供 Maven 上下文。限制属于每次独立探索，包括各入口和结构归属探测，不代表全任务完成图总数；多模块场景可以产生多个图。历史原始产物保持原版本，不自动转换或删除。

MavenResolutionContext.MetadataLimits 使用共享 MavenMetadataLimits，记录 MaxReadBytes 和 MaxRetainedBytes；两者缺少、为零或为负时，存储上下文拒绝读取。SDK 输入零值分别采用 1 GiB / 512 MiB，负数拒绝；有效值均影响配置指纹。此前未发布且缺少 metadata_limits 的 1.4 阶段草稿也不能冒充当前完整上下文，历史原始产物保留，需重新分析；这不是旧格式自动迁移。原生引擎没有这些输入时可以省略整个 Maven 上下文。

读取量是 SDK 实际消费的原始正文/回调返回字节，包括失败读取和重试，不是网络流量。为区分恰好 EOF 与截断，流式读取最多多探测一个计入读取量的字节。保留量按任务中已接受原始输入的逻辑大小计，同一缓存来源不重复计量；不是 Go 堆或实际驻留内存。回调内部 I/O 和分配归调用方管理；SDK 只能计量返回数据。详细生命周期与限制后状态见 Maven 文档。
