# Maven 解析能力

`maven` 负责 Maven 模型和依赖图，复用 `inventory`、`mavenrepo` 与已有版本语义，不依赖 OpenSCA、MurphySec 或 TanSpec。只分析组件，不执行项目构建或漏洞匹配。

## 入口与职责

- `Parse(ctx, bytes, Options)`：读取原始 POM，保留字段存在性与表达式，无文件和网络访问。
- `Scan(ctx, bytes, Options)`：只投影直接声明；依赖版本保持未知，有依赖时明确返回 partial。
- `Repository.ResolvePOM(ctx, Artifact)`：从显式来源获取并校验一个描述文件，支持 SNAPSHOT、回退和分类诊断，不代表闭包解析。
- `Resolve(ctx, sources fs.FS, ResolveOptions)`：从调用方提供的源码快照解析 parent、继承、属性、profile、BOM、模块、传递依赖、scope、optional、exclusions 和版本仲裁。已知组件在描述文件缺失时保留，未知内容形成覆盖诊断。

```go
fetch := mavenrepo.HTTPFetcher(client)
settings := mavenrepo.Settings{Repositories: []mavenrepo.Repository{
    {ID: "public", URL: "https://repo.maven.apache.org/maven2/"},
}}
result, err := maven.Resolve(ctx, sourceSnapshot, maven.ResolveOptions{
    Repository: maven.Repository{Settings: settings, Fetch: fetch},
    Environment: inventory.MavenEnvironment{JDK: "17"},
})
```

低层 `maven.Resolve` 不添加中央仓库，不发现主机 settings、本地仓库或构建环境。SDK 与 CLI 可共同使用 `mavenconfig.Prepare` 装配默认 Central、显式 settings、镜像、凭据、代理和只读本地来源；`DiscoverHost` 默认关闭。可选 `Local` 回调优先，缺失或无效时继续显式 `LocalRepository` FS，再依离线/路由配置决定是否远程读取。支持本地时间戳 SNAPSHOT 元数据；范围版本仅使用实际版本目录、已发布目录或 reactor 事实，不能把漏洞审计候选当作实际版本。装配与资源所有权示例见[根 README](../README.md#go-使用方式)。

多模块独立仲裁；同一组件可以对应多个模块实例。原始版本与 scope、可选性、排除和来源记录保留在逐声明证据中；选择结果通过 decision 关联。未知行列不伪造。条件图完成后同步重建声明 ID 与图引用，远程声明的摘要对应原始响应字节。公共结果、序列化和范围规则见 [inventory 契约](../inventory/README.md)。

继承按插值后的 group/artifact/type/classifier 合并，保留子声明的原始版本和 scope，同时继承缺省版本、scope、optional 与排除。子模型管理项优先于继承项，直接管理项优先于导入 BOM，同级 BOM 首项优先；BOM 属性在 BOM 自身上下文求值。

管理表先确定匹配键，普通管理版本推迟到实际采用时读取条件属性；显式版本不触发被覆盖管理版本的分支。物理身份别名发生冲突时仍须求值，以保留首个非空版本及排除合并语义，尚未承诺消除所有未使用条目的探索。BOM 导入版本仍须在加载前求值，导入项保留定义 BOM 的属性上下文，继承项使用消费子模型的属性。默认 profile 只有属性时按实际读取延迟判定抑制；含依赖、模块等直接效果时仍完整探索。远程 parent/BOM/依赖描述文件的 modules 不选择本地源码，源码聚合项目的 modules 则继续保留独立条件和选择边界。

复用仅限本次扫描已经接受的原始来源与现有版本目录；有效模型、管理版本求值和 OS 会话仍属于各自目标假设，不跨场景或扫描缓存。延迟求值沿用原有字段证据与模型插值 → 会话转换顺序，不按组件集合相同合并图。针对性回归见 condition_influence_test.go、condition_management_test.go、condition_isolation_test.go；实测结果见实施记录。

插值逐字段保留实际读取的属性定义及其快照，嵌套变量同时保留中间定义；父 POM、BOM 和激活 profile 的来源不会退化为引用变量的子 POM。继承和管理只转移实际采用字段的证据，已被子声明或用户属性覆盖的定义不冒充最终来源。声明、版本决策、非传播声明及 relocation 步骤都携带相关证据；用户属性仅记录配置来源与指纹，不在配置上下文中回显属性值。

解析顺序为选中模型/reactor 构造、会话扩展准备、模块策略生成、依赖描述和图仲裁。扩展证明与诊断在会话准备阶段取得，模块上下文独立拥有制品处理器和物理管理表；`buildGraph` 不再改写有效模型，仲裁重试不重复扩展准备。核心扩展及已确认的会话影响按入口/场景记录。已验证的 os-maven-plugin 在所有选中模型完成后统一转换依赖字段；组件属性缺口与模块选择完整性分开，未知扩展仍保持原有保守边界。

`Resolve` 在分支前冻结显式环境和仓库设置，默认值生效后计算配置指纹。两种内部 JSON 都保存 `Document.resolution`，通用上下文不绑定生态，Maven 专属输入位于可选 `resolution.maven`，目标事实位于 `resolution.maven.environment`，复用 `MavenEnvironment`。回调只记录是否存在，凭据和属性值仅参与指纹；调用方自有 `Origin.ConfigFingerprint` 不被覆盖。每个模块/场景发布明确 `Graph` 与 `Node.graph_id/directness`，公共校验会拒绝跨入口、模块或场景误连；结果仍由 inventory 包统一保存、重读和投影。

模型继承和管理注入使用声明的 type/classifier；进入依赖图前再转换为实际扩展名/classifier，避免将 `test-jar` 和 `jar + tests` 当作两个冲突身份。内置处理覆盖 test-jar、java-source、javadoc、ejb-client、ejb 和 maven-plugin；显式 classifier 优先。管理项顺序固定，物理身份别名使用首个非空版本/scope并合并排除，保留参与管理的来源。原始类型通过声明 context 保留，项目 packaging 通过根节点 context 保留。

Reactor 先发现激活模块及其有效坐标，再解析 BOM 和传递图；若源码父模型提供模块路径属性，重新发现直到索引稳定，最多 32 轮。模块在前、兄弟 BOM 在后也能解析；两个源码模块 GAV 相同时明确报告 `mvn_reactor_ambiguous`，保留各模块自己的图和消费者已知声明，不按发现顺序借用任一模块的后代。索引未稳定时保留部分结果及预算诊断。

## CLI

```powershell
go run ./cmd/scago -path C:\projects\example -format scago-json -out result.json
go run ./cmd/scago -path C:\projects\example -repo https://maven.aliyun.com/repository/central -exclude-dev -format scago-json
```

`-path` 接受项目目录或 POM 文件：目录默认发现全部 POM 并逐入口独立解析，不要求根目录有 `pom.xml`；显式文件只解析该入口。模块和相对 parent 文件必须位于源码根内，使用 `os.Root` 限制链接越界。纯声明需求继续调用 SDK `Scan`。

| 参数 | 行为 |
|---|---|
| `-path` | 目录默认完整发现并逐入口解析；POM 文件显式选择单入口 |
| `-repo URL` | 可重复，按顺序尝试；指定后替换默认 Maven Central |
| `-maven-environment FILE` | 有大小限制、拒绝未知字段的目标环境 JSON；不使用扫描宿主 JDK/OS |
| `-allow-project-repositories` | 显式允许 POM 声明的其他仓库，默认关闭 |
| `-maven-settings FILE` | 显式用户 settings；来源以原始字节摘要记录，凭据不公开 |
| `-maven-global-settings FILE` | 显式安装级 settings |
| `-maven-project-settings FILE` | 显式项目 settings；不能提供本机路径、代理或凭据，也不能扩大管理员凭据授权来源 |
| `-maven-local-repository DIR` | 显式只读本地仓库，不执行 Maven |
| `-maven-discover-host` | 主动开启安装/用户 settings 和默认本地仓库发现；默认关闭 |
| `-maven-offline` | 只使用 reactor 与显式/主动发现的本地来源 |
| `-timeout 10m` | 任务总预算 |
| `-request-timeout 30s` | 单个远程资源预算；两次尝试共用此预算 |
| `-max-bytes 4194304` | 每个源码输入（POM、Wrapper JAR/配置）大小，最多 64 MiB；远程 POM 使用 SDK 默认 4 MiB |
| `-max-scenario-attempts 0` | 每次独立条件探索默认 128 次尝试；负数拒绝 |
| `-max-completed-scenarios 0` | 每次独立探索默认 16 个完成场景；场景可含多个模块图 |
| `-max-read-bytes 0` | 整次任务累计消费原始输入，默认 1073741824 字节（1 GiB） |
| `-max-retained-metadata-bytes 0` | 整次任务保留元数据逻辑字节，默认 536870912（512 MiB），不是堆内存 |
| `-max-models 0` | 整次分析的不同源码路径、GAV/仓库配置请求数；默认 10000，计入在途和失败请求 |
| `-max-model-depth 0` | parent/BOM 构建栈及模块嵌套层级，包含根；默认 128 |
| `-max-graph-depth 0` | 从各项目根开始的依赖边深度；默认 256，边界处无后代则完整 |
| `-max-nodes 0` | 所有模块、完成条件图累计的原始节点实例；默认 200000 |
| `-max-components 0` | 整次分析不同组件身份，包含项目；默认 50000，共享身份只计一次 |
| `-max-edges 0` | 所有图累计的依赖及不传播声明记录；默认 200000 |
| `-exclude-dev` / `-exclude-tools` / `-direct-only` | 通过统一 `Result.ForScope` 生成范围视图，保留共享生产路径与未知归属 |
| `-format` | 默认 `scago-inventory-json`；也支持完整信封 `scago-json` 和 `cyclonedx-json` |
| `-out FILE` | 新文件，拒绝覆盖；省略时写 stdout |

目标环境文件示例：

```json
{"jdk":"17","jvm_bitness":64,"os":{"name":"Linux","arch":"amd64"},"linux_release":{"id":"ubuntu","version_id":"22.04","id_like":["debian"]},"profiles":["production","!legacy"],"properties":{"revision":"1.0"}}
```

退出码：0 完整且有依赖，1 部分且有依赖，2 输入/配置/取消/输出错误或无有效依赖的部分结果，3 完整且无依赖。缺失 POM、网络失败和资源超时不会丢弃已知组件；整体任务取消不发布未完成结果。建议用完整信封保留状态和范围。

仓库模式下，部分入口失败但仍有有效项目图时返回 1；所有入口均失败返回 2，并保存失败摘要。没有发现 POM 且目录发现完整时返回 3。是否有依赖按被消费的实例判断：某包同时是源项目和依赖时，即使已从 `components` 归入 `project_components`，也不误报无依赖。

## 仓库多入口分析

```powershell
go run ./cmd/scago -path C:\projects\monorepo -format scago-json -out workspace.json
```

SDK 仍调用同一个 `Resolve`，设置 `ResolveOptions.Workspace=true`，`Path` 为空或 `.`，传入代表整个仓库根的 `fs.FS`；SDK 单入口仍以 `pom.xml` 为默认值。CLI 无需 `-workspace` 开关，两种输入都使用 `os.Root`。仓库发现遍历常规 `pom.xml`，跳过 `.git`、`.hg`、`.svn`，不递归跟随符号链接；跳过路径、不可读目录和文件都有分析记录。读取或归属问题先暂存，仅当实际选择需要该输入时发布覆盖诊断，避免未激活 profile 的缺失/损坏模块影响审计；不可读目录等全局发现缺口仍影响覆盖。显式模块还可引用快照内的其他 XML 文件。自定义扩展生成的模块、构建后才产生的 POM 不属于静态发现的完整承诺。

先用原有有效模型及条件分支机制展开普通模块和所有 profile 的模块声明，保留 inactive profile 自身属性、父属性和用户属性。结构归属不激活 profile，不创建依赖事实；XML 可解析但缺少 artifactId 的 POM 仍可声明模块，身份校验失败不能导致其子模块自行成为独立入口。已声明但未选中的模块保持 `unselected`，目录中未被声明的 POM 成为独立入口；循环归属按路径选择确定入口并报告循环，不能把循环的后代误当唯一入口。路径属性无法展开时报告原因，保留独立候选，避免静默漏扫。`${basedir}`、`${project.basedir}`、`${pom.basedir}` 在模块路径中以声明 POM 所在目录解释，两种模式复用同一规则。

每个入口使用自己的 reactor、有效模型、版本仲裁和最近 `.mvn` 调用范围；只共享本次扫描已接受的原始资源和已有资源限制。同 GAV 的另一个独立项目不授权源码替代，仍从显式公共仓库读取依赖；明确的相对 parent 与当前 reactor 内源码引用继续有效。节点及相关记录以 `entry` 区分入口，`module` 保留快照相对路径，条件仍使用 `scenario`。

两种内部 JSON 格式都保留 `Document.analysis`：`inputs` 列出 entry/module/unselected/invalid/excluded、路径、原因、已接受文件字节摘要、声明方和逐入口 `selections`；`projects` 列出入口、原始完整解析状态、成功构建模型的模块、诊断码及 `selection_complete`。选择记录与解析是否成功分开：已选中的缺失/损坏模块仍是 active/conditional，模型深度或图保留上限不能把它改成未激活。单入口不增加该字段。覆盖状态同时考虑发现是否完整、各入口状态及 unexplored 输入；错误配置或整体取消仍返回 error，局部坏 POM 不丢弃其他结果。源项目身份与被依赖角色可以共存，不能仅用外部组件数量衡量覆盖。

模块先由聚合 POM 的普通/激活 profile 模块声明选中。对纳入的 POM，现有有效模型从当前 POM 开始判断 profile，再逐层处理 `<parent>`，随后合并继承内容；父子同名 profile 不自动传播激活，父 POM 的 modules 不继承到子 POM。默认 profile 只受本 POM 的其他激活 profile 抑制；显式禁用优先于显式启用，且不依赖参数顺序。

`activeByDefault` 与其他激活条件并存时，条件不匹配仍可回到默认激活；本层存在其他已激活 profile 时才抑制该默认回退。禁用的默认 profile 不迫使无关属性 profile 展开目标分支。此边界对应 [Maven 3.9.9 ProfileSelector](https://github.com/apache/maven/blob/maven-3.9.9/maven-model-builder/src/main/java/org/apache/maven/model/profile/DefaultProfileSelector.java)。

选择事实直接来自完成的原生解析场景，不增加另一套 profile 判断器：

| `selections.state` | 含义 |
|---|---|
| `active` | 全部目标场景完成，且每个场景均选中此输入；不代表源文件解析成功 |
| `conditional` | 已完成场景提供选中证据，但并非在全部目标域中确定选中；保留选中条件 |
| `inactive` | 目标探索及相关模块边界完整，全部完成场景均不可达；保留排除条件 |
| `unexplored` | 尚无完成场景提供选中证据，也无法证明排除；不能解释为未激活 |

`selection_complete` 只描述选择边界，不承诺传递依赖完整。未知目标 OS、环境变量和文件条件沿用符号探索，不读取扫描宿主；已知不匹配的合取项先否决未知项。默认 `java>=7/v1` 保留无上限 JDK 目标域，Java 99 等未来条件仍能形成分支。探索截断或模型/模块边界不完整时，不能凭“未出现在结果中”记录 inactive。`mvn_module_selection` 是这些事实的信息级视图，包含入口、POM、状态、原因、完成条件及模块声明证据；不会单独降低覆盖。共享模块逐入口保存状态，被其他入口使用时不发布全局 inactive 提示。

确定 inactive 时，`selections.reason` 优先使用原生 profile 选择器记录的具体原因；多条声明路径的原因不一致时保留 `not_reachable_in_target_domain`，诊断展开各路径。

| 原因 | 含义 |
|---|---|
| `profile_explicitly_disabled` | 调用者显式禁用该 profile |
| `profile_not_activated` | 没有条件或显式选择使该 profile 激活 |
| `profile_condition_not_matched` | 当前完成目标中的激活条件不匹配 |
| `default_profile_suppressed` | 默认 profile 被本 POM 的其他激活 profile 抑制，诊断含 `suppressed_by` |
| `owner_module_not_selected` | 声明模块的上级 POM 未选中，诊断继续追溯其阻断原因 |
| `module_path_not_selected_in_target` | 该完成目标未选中这一模块路径，例如条件属性展开到另一条路径 |

原因链仅消费已完成场景的原生选择记录，不再执行激活判断。诊断保留直接模块声明及阻断祖先声明的路径、profile、目标条件、元素位置和摘要。模块选择边界使用 BOM/依赖解析前的源码发现模型，加上最终验证过的项目/核心扩展影响：缺失依赖或导入 BOM 仍使解析 partial，但不单独把已确定排除的模块改成 unexplored。未知 parent、模块路径、扩展和探索截断继续阻止排除证明。

六个新增预算参数的 `0` 表示 SDK 默认值，负数拒绝。预算在一次 `Resolve` 内共享，reactor 重建、模型缓存清理和条件分支不能重置。图预算按合并归一化前的原始记录计量，可能高于最终清单数量；被丢弃的仲裁草稿及未确定条件草稿释放图预留，实际发生的模型读取请求不回退。达到限制后保留已解析的前缀及 `mvn_resolution_limit` 覆盖诊断，不输出完整成功；未知归属的限制不能通过生产范围投影隐藏。

## 坐标迁移

消费依赖时读取描述文件自身的 `distributionManagement/relocation`，省略字段沿用原坐标，属性用当前有效模型展开（可使用激活 profile 的属性），type/classifier 保持不变。迁移链上的全部物理身份参与同一冲突组；不同 classifier/type 保持独立。优先最近路径，同一父实例下选择满足全部硬约束的较高版本，不同父实例的同深度路径保持先声明。目标依赖管理的版本、范围、scope 和 exclusions 继续生效。仅改变版本的迁移不重新覆盖迁移版本。原坐标不作为重复的生效组件，旧描述文件中的依赖不贡献目标闭包。

范围重选后重新核验选中描述文件的迁移，版本选择与完整别名身份在当前模块内共同收敛。只有获胜声明提供后代及路径排除；同一冲突组的直接 scope 保留第一条直接声明并向后传播，符合 Maven JavaScopeSelector。无交集的硬范围保留约束及唯一的未知版本节点，不能被另一条别名恢复成具体版本，不能展开任意旧闭包；其他已知依赖仍保留。相关回归见 `relocation_mediation_test.go`、`relocation_combinations_test.go`，原生 Maven 3.9.9 合成项目验收和失败尝试见实施记录。冲突分组及选择依据为 [ConflictMarker](https://github.com/apache/maven-resolver/blob/maven-resolver-1.9.22/maven-resolver-util/src/main/java/org/eclipse/aether/util/graph/transformer/ConflictMarker.java) 和 [NearestVersionSelector](https://github.com/apache/maven-resolver/blob/maven-resolver-1.9.22/maven-resolver-util/src/main/java/org/eclipse/aether/util/graph/transformer/NearestVersionSelector.java)。

`replacement` 决策以 `value_kind=package` 逐步保留原/目标 PURL（含版本及 qualifiers）、原始声明引用、描述文件快照及迁移元素位置；声明的 `subject_purl` 锚定第一步来源。迁移之间的目标管理，以及最后的版本仲裁，以 package mediation 显式连接；原始版本表达式到最终版本的决策另以 version 表达，二者不会互相覆盖。共享 `DeclarationResolutions` 因此可核验完整路径，并返回与图一致的最终身份和版本。内部 JSON 使用 schema 1.6，见 [公共契约](../inventory/README.md)。声明原始版本和作用域保持原文。父模型读取、BOM 导入和源码 reactor/项目根不自动更换身份；relocation 不从 parent 继承，也不从 profile 的 distributionManagement 注入，符合 [Maven 3.9.9 ModelMerger](https://github.com/apache/maven/blob/maven-3.9.9/maven-model/src/main/java/org/apache/maven/model/merge/ModelMerger.java) 的合并边界。消费规则依据为 [Maven 描述文件读取器](https://github.com/apache/maven/blob/maven-3.9.9/maven-resolver-provider/src/main/java/org/apache/maven/repository/internal/DefaultArtifactDescriptorReader.java)、[依赖收集器](https://github.com/apache/maven-resolver/blob/maven-resolver-1.9.22/maven-resolver-impl/src/main/java/org/eclipse/aether/internal/impl/collect/df/DfDependencyCollector.java) 及 [迁移指南](https://maven.apache.org/guides/mini/guide-relocation.html)。

迁移环、无效/未展开目标、目标缺失或既有模型限制均报告 partial，保留最后可确认身份和其他已知组件，不使用旧依赖闭包冒充成功。每条迁移及目标管理链共享模型深度检查、任务模型准入和原始资源缓存，没有新 CLI 限制参数。无法读取冲突声明的描述文件时，其是否迁移到其他身份仍未知，另一路版本获胜不能消除该覆盖缺口。

身份可直接核验的普通描述文件先作为原始证据读取，只为最终参与展开的版本构建有效模型，避免失败版本引入无关 profile 分支；身份需属性/继承确认或可能包含迁移时仍通过原有效模型链核验。重复的插件 shade relocation 不按坐标迁移的单值字段拒绝。受控回归见 `relocation_test.go`；CLI 两种内部 JSON 均实际保存读回。`TestPublicRelocation` 使用公开的 `ant:ant:1.7.0` 描述文件验证迁移和完整闭包，沿用 `SCAGO_PUBLIC_MAVEN_TEST=1` 显式启用。

## 仓库与边界

仓库获取沿用 `mavenrepo.Settings/Routes/HTTPFetcher` 的镜像、策略和凭据路由。认证重定向受原点约束，错误不输出凭据。SDK/CLI 统一通过 `mavenconfig` 接入显式 settings、镜像、凭据、代理及只读本地仓库；自动发现默认关闭。仓库的 `layout` 与镜像的 `layout/mirrorOfLayouts` 贯穿 settings、SDK 快照、解析上下文及原生 settings XML。镜像先按 ID 和布局选中，再检查最终布局；XML 中省略的镜像字段使用 Maven 的 default 与 default,legacy 默认值，显式空模式匹配全部布局。静态读取支持 default；所需的其他布局形成 `mvn_repository_layout_unsupported`，不按错误路径请求。固定版本可从后续可用仓库恢复；范围版本会保留其他仓库的候选及可能影响选版的覆盖缺口。持久 HTTP 缓存仍由 SDK 调用方通过已有 `dependencycache` 装配。

保持已核实的 OpenSCA SNAPSHOT 顺序：单个仓库内基础 POM → metadata → 选定 POM，再尝试下一仓库。选择无 classifier POM 的最大 updated、同值首项，并支持旧 timestamp/buildNumber 格式；固定时间戳使用基础 SNAPSHOT 目录。两引擎的完整行为仍需独立对照验收。

每个资源默认 30 秒、最多两次尝试，瞬态失败至少间隔 250 ms，遵守 Retry-After 与缓存 cooldown。后续仓库恢复后不保留中途失败。有效正文关闭失败只告警，不丢弃模型。

一次分析内，按最终仓库、资源路径、策略和凭据身份复用已接受的原始 POM（含原始响应摘要），每个条件分支重新构建并校验有效模型。某个已冻结来源在当前分支校验不通过时，沿已有仓库/SNAPSHOT 顺序回退，不重新获取该来源的不同正文。读取失败、无效正文和取消不进入存储；下一次 `Resolve` 使用新会话。有效的已发布版本目录也可复用，合法空目录仍是有效事实；reactor 版本只在当前分支合并。CLI 去掉了对同一原生目录的重复装配。这里保存的是任务输入快照；显式本地 Maven 仓库是独立输入来源，不是持久 HTTP 缓存或跨任务有效模型缓存。

可变 SNAPSHOT 的 metadata 选择只在其选定 POM 被接受后冻结，避免条件分支切换时追到新的时间戳；选定 POM 缺失或无效时仍允许后续尝试恢复。基础 POM → metadata → 选定 POM 的原有顺序保持。

支持 UTF-8（含 BOM）、显式 ASCII 和 ISO-8859-1；后者转换最多扩张两倍，摘要仍取原始字节。拒绝其他编码、DTD、非法 XML、外来命名空间和重复单值字段。默认 POM 限制为 4 MiB、64 层、100000 个元素；模型准入、parent/BOM 与模块深度、依赖图深度、跨模块及条件的节点/组件/记录预算已统一。条件探索仍复用既有最多 128 次尝试、16 个完成目标场景的限制，一个场景可包含多个模块图。累计元数据读取与保留逻辑字节已纳入统一限制；这不代表进程内存上限。

扩展识别覆盖 `<build><extensions>`、已启用的 `<build><plugins><plugin><extensions>` 与源码入口范围内 `.mvn/extensions.xml`。扩展不执行，无法确认的项目/继承/核心扩展影响报告 incomplete，同时保留已解析组件；依赖描述文件及其父模型的构建扩展只保留 `coverage_impact=none` 信息，BOM 的构建配置不导入使用者。这与 [Maven 3.9.9 描述文件读取器](https://github.com/apache/maven/blob/maven-3.9.9/maven-resolver-provider/src/main/java/org/apache/maven/repository/internal/DefaultArtifactDescriptorReader.java) 的插件处理边界一致。每条扩展诊断保留坐标、类型、所属 profile、POM/核心配置路径、元素位置与原始字节 SHA-256。

已实现 `org.apache.felix:maven-bundle-plugin:5.1.8`、`5.1.9` 的声明式 bundle 生命周期/制品处理器适配。只有显式启用、无自定义插件依赖、精确发布 POM **和** JAR 摘要均与已审阅版本一致时，才注册 bundle→jar、无默认 classifier、includesDependencies=false 的语义，并输出 `mvn_extension_modelled` 及声明/POM/JAR 三份证据。这会实际参与依赖身份、管理匹配与仲裁，不是按坐标跳过诊断。未知 packaging 明确报告覆盖不足。

同一能力登记与验证入口还支持以下已审阅实现：`org.apache.maven.scm:maven-scm-manager-plexus:2.0.1` 和 `maven-scm-provider-gitexe:2.0.1` 注册 SCM 服务；`org.kathrynhuxtable.maven.wagon:wagon-gitsite:0.3.1` 注册站点传输；`org.sonatype.plugins:nexus-staging-maven-plugin:1.6.13` 仅改写部署插件执行。它们不注入组件依赖或制品处理器，通过实际字节验证后保留 coverage=none 能力诊断。SCM 证据定位真实 Sisu 索引，其他能力定位 Plexus 注册描述；传输继续由调用方 fetcher 负责。

`kr.motd.maven:os-maven-plugin:1.7.1` 仅在发布 POM/JAR 及注册描述通过精确验证后建模 `afterProjectsRead`。从显式目标 OS/arch 按该版本的规范化规则取得 `os.detected.name`、`os.detected.arch` 和可确定的 `os.detected.classifier`，统一转换所有选中模块的依赖及管理项，包括 groupId/artifactId/version/classifier/systemPath/exclusions；不执行扩展类或构建目标。模型管理注入先于该转换，不能用转换后新匹配的 classifier 补出原本缺失的版本。原始声明、实际属性来源、目标配置与扩展发布证明保留。

转换不修改项目坐标、profile/modules、scope/type/optional，也不重新激活源码 profile。之后读取的远程描述文件使用注入的仓库系统属性，优先级低于该描述文件属性及显式用户属性；远程属性激活也使用这层系统输入。先前作为 parent/BOM 读取的远程有效模型按阶段重建，原始响应继续复用。`classifierWithLikes` 按扩展的特殊规则选择当前入口项目属性，再取用户属性，与普通依赖插值的优先级分开。当前解析策略为 `scago-maven/v13`，内部 JSON 使用 schema 1.6。v13 保留仓库布局及 mirrorOfLayouts，按原生规则选择镜像，并对所需但不支持的布局报告覆盖缺口；v12 增加 settings 条件 profile、显式本地来源及配置来源指纹；v11 的传播资格与按需管理解析仍保留。v9 增加统一的有效探索、累计元数据配置及指纹；v8 按实际采用的管理版本读取条件属性，并区分源码模块与远程描述文件模块；v7 增加类型化目标事实与 Wrapper 实例；v6 修正非特殊 OS family 的 os.name 子串判定，保留缺少目标名称时的未知分支，并补齐 winnt 与 win9x 的区分；原生 Maven 3.9.9 激活器核验见实施记录。

目标输入现支持 JVM bitness、Linux ID/ID_LIKE/VERSION_ID；未知/明确不存在的表达见 [公共契约](../inventory/README.md#类型化目标事实与工具用途)。仅在已验证 OS 会话注入阶段使用这些事实，不反向激活源码 profile；未提供时保持未知，不按 arch 猜 JVM 位数，不读取扫描宿主文件。classifier 后缀按请求 like 的先后顺序选第一个匹配项，较早项未知时不能跳到较晚项猜结果。`os.detected.version` 系列没有进入该扩展的 late 字典。未解属性只有实际保留的依赖仍使用时才产生 `mvn_os_property_unknown`，未使用的管理项、构建工具配置和被省略的传递可选/test 边不因此降低组件覆盖。Maven 在扩展前就会拒绝未解的依赖版本；scago 可继续审计并保留恢复出的依赖，但以 `mvn_model_invalid` 报告 partial，不将其当作原生有效模型。

远程 profile 使用未知检测属性时，复用既有条件探索，分别解析激活和不激活分支，保留各自的图、版本和条件。同一属性条件跨 POM 共用，互斥值不会同时成立；未使用属性和不影响组件及默认 profile 的构建配置不额外分叉。属性判定区分“存在性未知”“确定不存在”“存在但值未知”和“值已知”：参与者发布证明通过且检测未被显式目标拒绝、无其他未建模会话参与者时，才能使用 bitness 存在的保证，因此 `!os.detected.bitness` 确定不激活；可能的 Linux release 则保留存在/不存在条件。源码 profile 仍按注入前阶段判定，显式用户属性及 profile 选择优先。条件覆盖 complete 表示相关分支已探索完成，不表示目标事实已经确定；达到既有探索上限或组件身份仍未解时返回 partial。

显式 OS/arch 不被已审阅检测器接受时，不转换源码模型，记录带目标配置及扩展证据的 `mvn_os_detection_failed`，即使组件没有使用检测属性也返回 partial；远程 profile 的检测属性存在性保持未知，保留审计恢复分支，不冒充原生可执行模型。存在未验证项目/核心扩展时，远程 `os.detected.*` 条件也不从缺失用户值推断为不存在；无扩展、未激活扩展及仅出现在依赖描述文件中的扩展不触发这项会话未知。两类会话阶段切换均重建先前作为 parent/BOM 读取的远程有效模型，复用冻结原始响应，源码 profile/modules 不反向激活。未知扩展仍可能改变其他模型语义，因此保留原有覆盖缺口，不能仅凭条件枚举升级为 complete。回归见 `profile_properties_test.go`、`os_activation_boundaries_test.go` 和 CLI `os_activation_test.go`；原生正反例及边界见实施记录。

受支持扩展的 JAR 只作为有大小、超时、路由与凭据约束的验证输入下载和计算摘要，不解压、不加载、不执行；其 POM 和 JAR 验证复用现有仓库读取链路。验证成功只在本次 Resolve、相同路由/凭据下复用；失败不缓存，清理失败保留有效正文和非覆盖告警。离线、下载失败、摘要不符、未知版本、未知启用标志、自定义插件 classpath 或核心加载形式均保留未知影响，不推断为已支持。审阅对象是发布注册描述及其静态依赖声明，不宣称审阅所有传递字节码或支持通用扩展执行。依据和精确摘要见 [实施记录](../implementation-notes.md)；生命周期配置背景见 [Felix 文档](https://felix.apache.org/documentation/subprojects/apache-felix-maven-bundle-plugin-bnd.html)。

插件继承考虑子级禁用、`inherited=false`、属性求值和已声明插件的 pluginManagement 注入；单独的 pluginManagement 不启用插件。自定义插件依赖标志沿继承和管理保留。注释、空扩展列表、禁用插件和未激活 profile 不产生扩展影响诊断。扩展条件 profile 参与独立分支及默认 profile 抑制。核心配置按最近 `.mvn` 目录查找，只在调用者给定的源码文件系统内向上查找；CLI 的边界为指定项目目录，显式文件则为该文件所在目录，各独立入口分别查找核心配置。核心配置在分支探索前读取一次，沿用 XML 字节、深度、元素和 DTD/命名空间限制，支持无命名空间及 EXTENSIONS 1.0.0/1.1.0、UTF-8 BOM。不可读或非法核心配置保留 partial 和已知图，不加载核心扩展。其他扩展能力、完整 settings 语义及整个生态的等价性仍待验收。

依赖循环包含返回项目根的情况，省略循环边并保留原始声明和原因，不重复生成根实例；同名其他版本不据此判为循环。

## Maven Wrapper 工具

每个入口复用核心扩展的最近 .mvn 边界，仅在调用者源码快照内查找。优先读取随源码提供的 wrapper/maven-wrapper.jar 内 Apache/Takari pom.properties，校验 group/artifact/version 与条目路径；没有 JAR 才读取 maven-wrapper.properties。配置使用 Java properties 语义（含转义、续行、末次声明），禁用属性及环境展开。wrapperUrl 必须给出可识别 Maven 坐标路径；wrapperVersion 表示 Apache maven-wrapper-distribution，与 JAR 组件分开。Maven runtime 的 distributionUrl 或脚本回退值不能冒充 Wrapper 版本。

不执行脚本、不下载 Wrapper、不加载类或提取归档。JAR 读取受源码字节限制；最多 4096 条目，单个元数据最多 64 KiB。自述坐标保留 JAR SHA-256 和条目证据，不证明二进制真实性。损坏、未知版本或冲突元数据保留已知事实及 partial；不猜 group/version，不用下载声明覆盖已存在但身份不明的 JAR。

工具在每个入口/完成场景的项目根下作为 build_tool 直接实例，共享节点/组件/边限制，不参与 POM 版本仲裁或假装具有传递闭包。默认纳入匹配候选；-exclude-tools 明确排除工具及其专属缺口，不能消除全局探索/发现失败。同包仍有普通依赖实例时继续保留该普通路径。

## 测试与实际验收

日常回归不访问公共网络，用受控 HTTP 仓库验证实际 CLI → 路由/版本目录 → 有效模型 → 图 → JSON 保存读回。覆盖远程 parent/BOM、范围选择、仓库恢复、混合 scope、共享后代、可选依赖、模块隔离、超时和禁止读取本地 Maven 仓库。

复杂模型回归见 `complex_models_test.go`：父属性条件回退、插值依赖键与继承管理键、兄弟 BOM、重复 GAV 的两种模块顺序、源码父属性发现嵌套模块、BOM 优先级及属性隔离、BOM 循环、扩展条件分支与默认 profile 抑制、返回根的依赖循环，以及传递 profile 图隔离。CLI 用例另验继承 profile → 源码 BOM → 远程传递图 → 输出文件读回，并拒绝向远程请求源码 BOM。

`budget_test.go`、`session_test.go` 与 CLI 预算测试覆盖跨模块/条件累计、在途 parent、三类递归深度、精确边界、草稿释放、共享组件、缓存凭据隔离、来源冻结及回退重校验、失败/取消恢复和跨任务生命周期。六个 CLI 参数均验证 partial 结果保存读回及负数拒绝。预算导致身份未能求值时报告预算原因；相对 parent 查询受限但有效来源恢复后不留下误报。

```powershell
go test ./cmd/scago ./maven ./mavenrepo ./inventory ./sbom -cover -count=1
go vet ./cmd/scago ./maven ./mavenrepo ./inventory ./sbom
```

外部验收独立启用，网络失败直接报告，不隐藏为跳过：

```powershell
$env:SCAGO_PUBLIC_MAVEN_TEST="1"
# 可选公开镜像；省略时使用 Maven Central。
$env:SCAGO_PUBLIC_MAVEN_REPO="https://maven.aliyun.com/repository/central"
go test ./cmd/scago -run '^TestPublicRepository$' -v -count=1
```

2026-12-28，显式 Aliyun Central 镜像，已发布 POM 验收：JUnit 4.13.2 完整，2 组件/3 关系；Commons Lang 3.14.0 完整，20 组件/33 关系，原先四处依赖构建扩展保留为信息，provided 路径投影仍完整；Guava 33.2.1-jre 完整，6 组件/6 关系，bundle 能力通过实际 POM/JAR 摘要验证。JUnit/Guava 断言完整组件身份集合，Guava 另断言唯一能力诊断及三份证据。Central 先前重试出现 HTTP 429，不能将镜像结果冒称 Central 稳定验收通过。

项目依赖输入验收由 `cmd/scago/public_sources_test.go` 固定来源提交；与上述已发布 POM 用例分别运行。默认直接读取[项目内样本](../testdata/maven_projects/README.md)，保留原POM目录关系、必要配置和Wrapper，不需要完整源码或额外Git检出。测试校验来源和原始文件摘要，输出和环境文件写到临时目录。

以下历史规模使用 POM 范围；当前用例先验证完整工具身份及证据，再显式排除工具核对这些原断言。默认输出新增工具，最新完整规模见本节末尾。

| 目录 / 公共仓库 | 固定提交前缀 | 项目模块 | 组件 / 节点 / 关系 | 结果 |
|---|---|---:|---:|---|
| `junit4` / [junit-team/junit4](https://github.com/junit-team/junit4) | `05fe2a64f591` | 1 | 2 / 3 / 3 | complete |
| `commons-lang` / [apache/commons-lang](https://github.com/apache/commons-lang) | `c8774fa74adb` | 1 | 20 / 21 / 33 | complete |
| `httpcore` / [apache/httpcomponents-core](https://github.com/apache/httpcomponents-core) | `8fd744d10241` | 5 | 22 / 77 / 118 | complete |
| `guava` / [google/guava](https://github.com/google/guava) | `0c33dd12b193` | 6 | 104 / 143 / 259 | complete，保留 bundle packaging 和实际验证证据 |

```powershell
$env:SCAGO_PUBLIC_MAVEN_SOURCES=""
$env:SCAGO_PUBLIC_MAVEN_REPO="https://maven.aliyun.com/repository/central"
go test ./cmd/scago -run '^TestPublicSourceProjects$' -v -count=1
```

上述源码结果均固定目标 JDK 17、Linux/amd64、无额外显式 profile/用户属性，通过真实 CLI 执行路径保存并校验读回。测试核验样本来源提交及原始文件摘要（可选完整检出另核验Git提交和干净状态）、模块身份/版本集合、图边不跨模块/条件、源码 reactor 证据、直接 optional 与传递 scope、路径排除，以及 HttpCore 的同深度先声明版本获胜。Guava 另验 bundle packaging、唯一能力诊断及发布 POM/JAR 证据。数量是已观察的回归基线，不作为唯一正确性依据。原始可执行 CLI 结果保存在上述验收目录、各 checkout 之外。四个项目已完成冻结旧引擎的公共仓库隔离采集，身份、profile 状态和共享图表达差异及边界见 [implementation-notes.md](../implementation-notes.md)。其他扩展和未覆盖 Maven 语义仍保留后续验收。

2026-12-29 同一组固定提交另通过 `TestPublicWorkspaceProjects` 的保存读回：JUnit、Commons Lang、HttpCore 的图规模维持上表；Guava 为 complete，5 个入口、14 个源模块、102 个外部组件、211 个节点、380 条关系。新增入口为 Android reactor 和三个 futures 辅助项目。failureaccess 1.0.2、listenablefuture 9999 的身份同时具备源项目及被依赖实例，外部列表少 2 项不表示丢失依赖；测试要求被消费的 failureaccess 仍引用发布 POM，不能借用独立 futures 源码。Android/JRE 源码及入口/模块/条件边界都有断言。

```powershell
go test ./cmd/scago -run '^TestPublicWorkspaceProjects$' -v -count=1
```

上述网络测试只需显式镜像配置，默认使用仓库内样本；`SCAGO_PUBLIC_MAVEN_SOURCES`仍可选覆盖为原固定提交的完整干净检出。日常 `workspace_test.go` 和 CLI 仓库测试使用内存文件或受控 HTTP，覆盖 inactive profile、父/用户属性、相对和自定义 XML 模块、嵌套独立入口、同 GAV BOM 隔离、共享模块实例、循环及局部失败、读取权限/解析限制、取消、核心扩展调用范围、图保留上限及 JSON 状态拒伪。项目内样本另有每日摘要校验及迁移路径后的真实CLI回归。

2026-12-29 新增 `TestPublicAdditionalProjects`，仍使用相同环境和公开镜像，从 CLI 保存并读回完整 Result：

| 源码目录 / 版本 | 固定提交 | 外部组件 / 节点 / 关系 | 状态 |
|---|---|---|---|
| gson / 2.11.0 | `828a97be0f8d58108b140b77df8dc76b657f4a87` | 58 / 1760 / 2768 | complete |
| jackson-databind / 2.17.2 | `091d968751ef00150d22a788fe7f45b7cdcb337a` | 29 / 120 / 192 | complete |
| commons-collections / 4.4 | `cab58b3a8093a2f6b84f12783a3fb358747310f7` | 5 / 6 / 5 | complete |
| netty-tcnative / 2.0.65.Final | `593db1e4ef822646ee3d209cefcfff021e3d4dba` | 23 / 592 / 712 | complete |
| spring-cloud-openfeign / 4.1.2 | `ebd5c63de661ea839ea9ea7ddc4b90bc231ad48c` | 181 / 510 / 1068 | complete |

Netty tcnative 验证 6 个源码模块、4 个 src.zip 条件场景、已验证 OS 扩展、继承的 optional sources classifier、源码 classes 模块消费及 test-only 工具过滤。其 OS/distro 字段主要属于原生构建配置，不据此宣称已验证任意 native 构建输出。OpenFeign 验证 5 个源码模块、源码 BOM/父管理版本、starter/core/docs 的源码消费、直接 optional 不传播、显式生产范围，以及 Netty 的 linux-x86_64 / osx-x86_64 发布依赖身份。修正 OS family 后仅剩远程 Infinispan jakarta.txt 两个未知文件场景，组件仍为 181 项；不能为追求数量相同保留已被显式 Linux 排除的场景。

Gson 的 7 个源码模块和 16 个目标条件图、Jackson 的 4 个条件图单独保存；未知远程文件激活状态不读取扫描宿主的 JDK 文件。分支来自 Guava 的 src.zip profile：虽然可选/system 声明不传播，仍需保留各条件下的声明事实，也不能忽略其对默认 profile 的抑制。新增受控测试覆盖这两种情况，未按组件集合相同强行合并。Gson 的 OS 变量仅用于 `proto/pom.xml` 的 protoc 构建工具，实际组件图没有未解的 OS 字段；转换与影响检测实现后，16 条原缺口改为带精确证明的已建模信息，112 个独立图及组件事实保持不变。Jackson 的五项扩展各在四个条件图中验证，20 条原缺口也保留已建模信息。Commons Collections 的构建专用未知 profile 保留 coverage=none，依赖图 complete。公开测试断言实际 POM/JAR 摘要、注册描述路径、场景数，以及 Gson reactor、继承管理、protobuf 属性、Jackson 父/BOM 版本变量、Byte Buddy 仲裁和生产范围投影。三方冻结采集及人工差异解释见 `implementation-notes.md`。

`os_session_test.go` 回归跨模块参与者、模型管理与 late 字段边界、属性优先级/来源、缓存模型的阶段隔离、未知目标事实、未使用的管理项及可选/test 边。原生 Maven 3.9.9 的六个正例和一个版本校验反例保存在外部隔离验收目录；它们是明确列出规则的合成验证，不代表执行真实项目构建或支持所有扩展。

```powershell
go test ./cmd/scago -run '^TestPublicAdditionalProjects$' -v -count=1 -timeout=20m
```

公开 SDK 的 `maven_test` 外部包回归见 `sdk_resolution_test.go`、`sdk_workspace_test.go`：覆盖完整/部分结果、逐入口失败隔离、JSON 保存读回、直接依赖投影及其深拷贝、调用取消与后续调用恢复。只通过公开 API 装配源码快照及 HTTP 仓库。


### schema 1.3 双环境验收

TestPublicTargetEnvironmentProjects 对上述九个固定提交逐一执行明确 JDK17/Linux/amd64/JVM64/Ubuntu22.04 和全未知 {} 两种任务环境，经 CLI 保存/读回、图边界、覆盖诊断、匹配候选及 CycloneDX 往返验证。全未知视图必须保留明确环境候选，若具体身份不能确定则保留同组件未知身份及原因；该检查只证明本次明确环境对照，不证明所有 OS/版本组合穷尽。

| 项目（目录模式，含工具） | 默认候选数 | 明确环境 | 全未知环境 |
|---|---:|---|---|
| JUnit | 3 | complete | complete |
| Commons Lang | 20 | complete | complete |
| HttpCore | 22 | complete | complete |
| Guava | 103 | complete | complete |
| Gson | 58 | complete | partial |
| Jackson | 30 | complete | complete |
| Commons Collections | 5 | complete | complete |
| Netty tcnative | 24 | complete | complete |
| OpenFeign | 182 | complete | partial |

Gson/OpenFeign 全未知时触及既有条件探索上限，保留完成分支、已知候选与待决假设，不能标 complete；没有增加或移除该上限。未知事实本身不必然造成 partial：图无影响或有关条件探索完整时可以 complete。JUnit 工具为本地 JAR 的 io.takari:maven-wrapper:0.2.3；Guava/Jackson/Netty/OpenFeign 为 Apache 3.2.0。Jackson 的下载声明优先于脚本内旧回退值。新增工具不会改变原 POM 候选预期。

运行命令（同上公共源码环境变量）：

    go test ./cmd/scago -run '^TestPublic(SourceProjects|WorkspaceProjects|Relocation|AdditionalProjects|TargetEnvironmentProjects)$' -v -count=1 -timeout=20m

实际结果、旧引擎独立采集及差异原因见实施记录。普通 profile、默认抑制、自动 OS/env/JDK、显式启停与未知目标日常回归见 CLI 的 profile_audit_test.go，目标事实和工具边界见 Maven 的 target_facts_test.go、wrapper*_test.go 及 CLI tool_audit_test.go。

### 探索配置与覆盖优先（v9）

SDK 通过 ResolveOptions.Exploration（inventory.MavenExplorationLimits）设置 MaxAttempts/MaxCompleted；CLI 对应 -max-scenario-attempts/-max-completed-scenarios。0 分别采用 128/16，负数拒绝，显式正数不另加隐藏上限。限制统一传入实际依赖解析和工作区模块归属探测；每次独立探索分别计量，完成场景不是完成图数。它们随有效配置保存并影响指纹。增加完成场景上限时也须保证尝试上限足够，达到任一限制而仍有前沿就保持 partial，已经穷尽则允许在精确边界 complete。

本轮以必要覆盖为优先：不通过删除真实条件、候选或路径来节省资源。构造回归证明低上限仍保留确定依赖，提高到 32 后保留全部 5 个条件依赖。冻结 390 份响应、全未知环境、MaxAttempts=512 的独立 CLI 测量：Gson 在完成上限 16 时 partial，32/64 时 complete（58 候选、224 图）；OpenFeign 在 16/32/64 时仍 partial（182 候选，80/160/320 图）。这些测量均没有新增仓库响应，不能把候选相同误当成所有条件路径已覆盖。默认保留 128/16，不把一次样本的完成数当作所有项目的通用值；需要扩大未知环境覆盖时显式提高两项配置，未穷尽仍保持 partial。

SDK ResolveOptions.MetadataLimits（inventory.MavenMetadataLimits）和 CLI 的 -max-read-bytes / -max-retained-metadata-bytes 统一配置累计读取与保留逻辑字节。输入 0 采用 1 GiB / 512 MiB，负数拒绝；有效值保存到 resolution.maven.metadata_limits 并影响指纹。它们是异常保护，九项目 18 组默认配置验收没有触发。当前 Gson/OpenFeign 全未知 partial 仍来自探索前沿，不能归因为新增字节限制。

计量覆盖源码 POM、远程描述文件、版本目录原始 XML、SNAPSHOT 选择元数据、Local/Versions 回调、核心扩展及其校验 JAR、Wrapper 配置和源码 JAR。读取按 SDK 实际收到的正文/输入计，失败与重试累计；缓存命中不重新读取。保留按已接受输入原始大小计，同一任务来源只计一次，未缓存目录不计为保留；原生目录与回调列表分别使用 XML 原始字节/返回字符串 UTF-8 字节总和。不将压缩包内已计原始归档的派生条目再次计量。此值不是网络流量、实际 Go 堆或累计分配量。回调自身 I/O 与内存仍由调用方限制。

流式读取在恰好达到边界时允许最多一个探测字节确认 EOF，该字节计入实际读取量；发现超限后不接受截断数据，也不继续获取新来源，已接受缓存仍可用。达到保留上限时不提交未准入模型，但允许后续更小的有效输入按剩余额度准入。超限报告 mvn_metadata_read_limit / mvn_metadata_retention_limit，保留已经确认的声明、版本、条件和路径；缺失闭包保持未知，不能按“未激活”隐藏，也不自动退回另一种分析模式。任务返回后释放任务元数据存储，结果证据已独立拥有。

复用优化仅改进声明证据的局部构造缓冲和等值比较，保留字段顺序与去重语义，不共享有效模型或跨场景缓冲。冻结 390 份响应，Gson/OpenFeign 的明确、全未知及扩大探索上限各进行优化前后两轮独立 CLI，共 24 次；仅排除生成时间后，六组完整结果摘要各自一致。四组公共项目采样累计分配从 pprof 的 12679.44 MB 降至 11041.71 MB（约 12.9%，非峰值内存），不据一次耗时样本承诺吞吐提升。

最终九项目 18 组 CLI 保存/回读及标准候选往返全部通过；明确目标均 complete，全未知 Gson/OpenFeign partial，其他 complete。Gson、Netty、OpenFeign 的明确 OS/未知 OS 六次冻结三引擎采集全部有效，人工核查的组件、工具、图及诊断差异见 implementation-notes。此前 1.3 和本轮各阶段原始产物均保留。

### schema 1.5 配置阶段的新增公共验收

2026-12-30，配置阶段静态解析策略 `scago-maven/v12` 的原九项目 18 组在原 585 份冻结响应下全部 `complete`；保留上述历史阶段记录，不将旧产物改写为新契约。当前阶段同时增加 `TestPublicCompletionProjects`：

| 源码目录 / 版本 | 固定提交 | 明确环境：候选 / 图 / 节点 / 关系 | 全未知环境：候选 / 图 / 节点 / 关系 |
|---|---|---|---|
| commons-text / 1.12.0 | `2c2d0818b0540c59f055f5174db51d0574af46da` | 29 / 1 / 30 / 46 | 34 / 2 / 59 / 90 |
| maven-resolver / 1.9.22 | `5550317b3b035bed4101caf7615ed1f9926263a9` | 66 / 19 / 307 / 468 | 66 / 19 / 307 / 468 |

四组均 `complete`，共用既有目标环境、源码清洁检查、JSON 保存读回、图归属及 CycloneDX 候选往返断言，另验证以下业务事实：

- Commons Text 的 JDK profile 将 `${graalvm.version}` 从 `22.0.0.2` 改为 `22.3.5`。未知环境保留两个独立条件图和原始表达式；JDK 17 只保留后一分支。排除开发依赖和工具后的生产视图只含 `commons-lang3@3.14.0`。
- Maven Resolver 保留主 reactor 的 18 个 POM，以及集成测试目录中一个独立 `pom.xml`。内置演示仓库的 `.pom` 描述文件不会自动成为入口。验证源码 named-locks 证据、runtime 的 codec 版本、provided 的 javax.inject 以及 Guice → Guava 传递关系，不只断言数量。

两个补充项目的依赖输入现已并入项目内样本，原九项目18组与本节4组合计22组；两种目标均要求complete，网络或解析缺口造成partial时测试如实失败，不修改生产状态。完整检出只作为可选覆盖：

```powershell
$env:SCAGO_PUBLIC_MAVEN_COMPLETION_SOURCES=""
$env:SCAGO_PUBLIC_MAVEN_REPO="https://repo.maven.apache.org/maven2/"
go test ./cmd/scago -run '^TestPublicCompletionProjects$' -v -count=1 -timeout=20m
```

新增两项目已用 176 份经摘要校验的冻结响应完成四组验收及旧引擎独立重放，原始证据位于上述目录的 `completion-frozen-targets2`、`commons-text-frozen-replay` 和 `maven-resolver-frozen-replay`。人工差异说明见 [实施记录](../implementation-notes.md)。这些历史产物验证静态解析和配置阶段；命令执行另见下文的独立验收。

原生树协议另使用 Maven 3.9.9 / dependency-plugin 3.9.0，在审阅过的合成 reactor 上验证；没有运行真实项目构建。三个模块以 `outputType=json`、`appendOutput=true` 输出三个连续 JSON 对象，映射保留 3 图、6 个依赖组件、10 个节点和 7 条实例关系。原生 `optional` 可能沿路径传播，保存的是原生图报告值，不能据此推断原始 POM 显式声明。模块源码路径和未报告的原始版本表达式仍保持未知。

```powershell
$env:SCAGO_MAVEN_NATIVE_TREE_ORACLE="C:\ISEC\Deving\scago-acceptance-20261228\maven-completion-native-tree-3.9-offline\tree.json"
go test ./mavenexec -run '^TestNativePluginTreeOracle$' -v -count=1
```

该测试只读已保留的合成项目原生输出，验证树解析、保存读回和范围投影，不执行 Maven。原生命令、合成源码、冻结响应及前期失败记录保存在同级 `maven-completion-native-tree-3.9*` 目录。在线成功与显式离线复验的原生树字节摘要一致；该历史树读取测试本身不证明命令执行。

显式命令入口现由 `mavenexec.Resolve` 和 CLI `-maven-command` 提供，装配及边界见[根 README](../README.md#go-使用方式)。命令模式复用 `DiscoverWorkspace` 的结构入口与归属规则，实际激活留给 Maven；effective-pom 提供选中 reactor 清单，`${project.file}` 的独立树文件绑定真实模块路径，不按 artifactId 猜路径。缺少/重复/额外树、过滤或 skip、无效模型、原生元数据警告、截断输出、超时和执行失败分别留下诊断，保留已确认候选，不以成功退出代替完整覆盖。`ObserveTools` 复用现有 Wrapper 读取和用途标记，不将静态依赖假设混入原生图。

命令模式调用标准 Maven 启动器，保留并读取项目 `.mvn/maven.config` 和 `.mvn/jvm.config`。显式工具配置优先，否则发现 Maven、由 Maven 选择 Java；settings／本地仓库的自动发现仍需单独开启。以下合成测试主动运行 Maven 3.9.9／JDK 21，首次可能从 Central 下载固定检查插件，后续 SDK 场景使用私有缓存离线回放：

```powershell
$env:SCAGO_MAVEN_LAUNCH_HOME="C:\tools\apache-maven-3.9.9"
$env:SCAGO_MAVEN_LAUNCH_JAVA="C:\tools\jdk21\bin\java.exe"
go test ./internal/mavenlaunch ./mavenexec ./cmd/scago -run '^(TestWindowsJavaArgumentsIntegration|TestStandardMavenProjectConfigurationIntegration|TestStandardMavenCLIStartupIntegration)$' -v -count=1 -timeout=6m
```

断言包括项目配置触发的模块、组件与版本、JVM 属性激活、默认 profile 抑制、工具环境回退、显式 JDK 优先、任务 settings／仓库优先及完整结果读回。Windows 另验证 Java 特殊参数传递；普通定向测试验证 cmd 子进程超时清理。CLI 合成项目无依赖，结果为 complete，沿用空候选退出码 3；不将空候选误判为解析失败。Windows／WSL Linux的实际启动及公共复杂项目验收见实施记录，其他Maven／JDK版本仍需独立验收。

命令默认 10 分钟；每入口原生树正文合计最多 64 MiB、深度最多 256，effective POM 最多 64 MiB，并受公共组件/节点/关系累计上限保护。有效命令限制记录在 `resolution.maven.command`，不冒充静态累计读取/逻辑内存计量。调用方取消返回 ctx 错误；命令自身超时保留输出并报告 partial/failed。普通测试使用显式假 Runner 和实际 processkit 辅助进程；真实合成 SDK/CLI 通过 `SCAGO_MAVEN_COMMAND_ORACLE_*` 环境变量主动启用，产物保存在外部 `maven-completion-command-sdk`，日常测试不自动启动 Maven。


真实公共项目命令验收可显式开启，不作为日常测试前提：

```powershell
$env:SCAGO_PUBLIC_MAVEN_COMMAND_SOURCES=""
$env:SCAGO_PUBLIC_MAVEN_COMMAND="1"
$env:SCAGO_PUBLIC_MAVEN_COMMAND_SETTINGS="C:\tasks\settings.xml"
$env:SCAGO_MAVEN_COMMAND_ORACLE_HOME="C:\tools\apache-maven-3.9.9"
$env:SCAGO_MAVEN_COMMAND_ORACLE_JAVA="C:\tools\jdk21\bin\java.exe"
$env:SCAGO_MAVEN_COMMAND_ORACLE_REPOSITORY="C:\tasks\repository"
$env:SCAGO_MAVEN_COMMAND_ORACLE_OUTPUT="C:\tasks\new-evidence"
go test ./cmd/scago -run '^TestPublicCommandProjects$' -v -count=1 -timeout=45m
```

当前读取项目内JUnit、Commons Lang、HttpCore、Jackson Databind、Commons Collections、Spring Cloud OpenFeign和Commons Text依赖输入，共七项目九组场景；Commons Text分别验证JDK自动激活、显式激活和显式关闭java-11-up，选中GraalVM22.3.5或22.0.0.2。OpenFeign覆盖导入BOM、五模块、osx／linux原生classifier及共享传递路径。可选覆盖目录须包含对应完整固定提交。settings显式提供测试仓库路由，普通测试不会运行Maven。

每组先执行Maven，再以其实际报告的JDK／OS及相同任务settings／profile独立执行静态CLI，两种模式共用明确的版本和关键边断言，各自保存完整结果、八种审计视图及标准候选往返；这不是跨引擎比较器。未报告的目标事实仍保持未知，不以扫描主机配置补齐。实际平台、通过情况和差异见实施记录。`Document.Components`是事实存储分类，不等于`inventory.ForMatching`生成的候选数；例如HttpCore已消费的三个同身份源码模块也参与匹配。

命令解析策略`scago-maven-command/v4`以选中树校正详细路径的版本和作用域：被淘汰的compile路径不能将实际选中的test依赖提升为生产依赖，测试路径也不能提升选中版本的匹配资格。选中树报告多种作用域时分别保留；无法唯一绑定的路径仍为partial并保留已知候选。此规则按模块及含classifier／type的完整身份应用，不影响其他模块消费的版本。`TestPublicOpenFeignCommandIntegration`可在上述显式环境下运行，复用现有SDK命令采集器保存实际双树以排查问题；日常测试不启动Maven。

此前两个项目的64份响应冻结回放属于历史验收，原始产物保留在外部maven-completion-command-public*；当前测试集不依赖该快照。原生与静态的目标上下文和声明证据分别表达；失败原因及验证边界见[实施记录](../implementation-notes.md)。

### 能力与验收边界

另有 [mavenanalysis 编排层](../mavenanalysis/README.md)：统一模式选择和
尝试报告，保留本包及 `mavenexec` 的独立语义。新的默认静态／显式环境、借用源码、
持久仓库均以该说明为准；使用正式 processkit v0.3.0，本轮未新增 scago 发布 tag。

| 能力 | 实现与验收 | 保留边界 |
|---|---|---|
| 静态有效模型、继承/BOM、profile、多入口/模块、传递图及仲裁 | 独立Go入口和CLI；项目内11项目22组环境及受控复杂图回归 | 未知扩展、动态模块、未定版本和未穷尽输入仍允许partial |
| 同身份项目/依赖双角色 | inventory按范围内实例生成候选，保存读回和标准导出回归 | 不以源码来源默认排除消费实例；不证明实际部署 |
| settings、镜像/凭据、代理、本地仓库及SNAPSHOT | 显式配置装配；新增离线/在线、认证镜像经代理及缺失传递元数据组合回归 | 静态只支持default布局；自动发现默认关闭；未知凭据模式不静默绕过 |
| 原生命令 | 显式调用标准Maven；选中树校验详细树，保留路径及失败证据；主动验收入口覆盖七项目九组及同目标静态解析 | 实际JVM/OS，与静态目标分开；缺少原生证据保持未知，插件执行不构成沙箱；实际验收范围见实施记录 |
| 标准SBOM | 普通第三方输入兼容；根/消费实例分开bom-ref，候选往返 | 不承诺恢复全部条件、声明和解析上下文；完整依据为scago-json |

本表只描述Maven及公共清单能力，不代表整个多生态组件分析SDK已经可以替代旧引擎。实际命令、平台、版本和覆盖率以implementation-notes对应验收记录为准。
