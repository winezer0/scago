# scago 能力对比差异表

更新：2027-01-01。Maven 对比沿用 scago 增强实现 `cc8b3b6`，原基线为 `646e550`；专项核对 OpenSCA `main 78c11d3`、MurphySec `main 9d48de5` 的 Maven 配置、命令执行、回退、资源及结果发布链路。npm 锁图及无锁声明已推送至 `9d2e6f3`；源码项目发现、方案 C 安装读取、托管入口及后续修正已本地合并至 main `3dcca71`，尚未推送或发布。`sca-npm-source` 分支及工作区已清理；原安装实验 `8ae2d1d`、历史备份及真实输入保留。

scago 使用正式 processkit v0.3.0，本轮增强合并主分支，不新增 scago 发布 tag，未对接 TanSpec。表中资源隔离结论针对引擎内置能力；调用方另设容器、环境或工作目录不等同于引擎已经提供对应契约。

“是否需要优化”仅评价 scago 相对两外部引擎、在当前源码扫描范围内的功能缺口。Maven 依据 main 已合并实现；npm 锁图历史全仓与真实 v1／v3 验收通过，后续无锁／源码／安装能力另经定向验收，不混称同一轮全仓结果。方案 C 默认优先 npm 锁、无锁时读取已有 node_modules，否则保留清单；不执行安装或 build，不将安装器列为追赶目标。“暂不需要”不代表结果等价或所有场景已验收。

**Maven 能力对比**

| 能力 | scago（main） | OpenSCA | MurphySec | 是否需要优化 |
|---|---|---|---|---|
| parent／BOM、属性、profile | 支持，并保留条件探索与来源证据 | 支持，有目标环境及条件分支 | 支持，有目标环境及条件分支 | 暂不需要：已覆盖同类核心能力，按实际差异继续回归 |
| 传递依赖、仲裁、scope、optional、排除 | 支持 | 支持 | 支持 | 暂不需要：未发现需要追赶的明确能力缺口 |
| 多模块／多入口 | 按入口隔离 reactor，记录发现、选择和未探索状态 | 有 reactor 选择及本地 GAV 关联 | 有模块发现、选择及 reactor 推断 | 暂不需要：已有入口隔离与 reactor 状态表达 |
| relocation 坐标迁移 | 已实现迁移链、身份仲裁和证据查询 | 未见同等静态闭环及验收 | 未见同等静态闭环及验收 | 暂不需要：scago 已有迁移闭环，未发现旧引擎的额外能力 |
| 扩展影响 | 已审阅部分 bundle、os-maven-plugin 语义；未知保持缺口 | 未见同等静态扩展能力层 | 未见同等静态扩展能力层 | 暂不需要：未发现旧引擎可补齐的同类能力；未知扩展继续报告缺口 |
| 原生解析 | effective POM＋选中树＋详细树 | dependency-plugin 选中树＋详细树 | depgraph-plugin 选中图＋详细图 | 暂不需要：已有有效模型和双树采集；继续以实际结果差异验收 |
| 模式选择 | mavenanalysis 统一 static／native／auto，默认 static，执行许可独立；保留旧入口兼容 | Build off／auto／on；默认尝试原生，off 跳过命令；另有禁用原生／静态的解析器选项 | Build off／auto／on；off 直接备用静态解析，其他模式先探测 Maven；on 失败保留候选并报告构建要求未满足 | 暂不需要：已支持三种模式及独立执行许可 |
| 失败回退与已知事实 | auto 在许可、工具或目标不适用时选择静态；执行失败且没有可用图／组件／声明时才回退；保留原生 partial，不拼接两模式图 | 保留可读的选中树，详细树失败时报告路径缺口；仅对无原生图的 POM 静态解析，同一任务可含不同 POM 的原生／静态结果 | 保留已采集模块和选中依赖；原生依赖映射为空才备用静态解析，不用静态图补齐已有原生映射；任务取消直接返回 | 暂不需要：已有事实保留及保守回退边界，不需照搬按 POM 混用结果 |
| 配置与运行边界 | 默认不发现宿主配置；可显式开启发现或进程环境继承；全局 settings 发现使用所选 Maven 安装根 | 支持任务 Maven、settings、仓库、profile 和属性配置；未指定 settings 时发现宿主用户及 Maven 安装配置 | 支持任务 Maven／JDK、settings 和附加命令参数；默认发现用户及 Maven 安装配置，并按 Maven 语义处理项目 settings | 暂不需要：显式发现与继承已兼顾使用场景，保留当前默认值 |
| 项目启动配置 | 原生读取 .mvn 文件；统一静态单 POM 入口保守支持每行一个 -P／-D，任务属性优先，未建模项报告缺口 | 原生命令在 POM 所在目录执行，启动配置交给所选 Maven；静态解析未读取 .mvn/maven.config 或 jvm.config，profile／属性由任务配置提供 | 原生命令在项目目录执行，启动配置交给所选 Maven；静态解析未读取 maven.config 或 jvm.config，支持显式附加 -P／-D 参数；另有 .mvn/settings.xml 处理 | 暂不需要：已有受限静态读取；旧引擎未提供更完整的静态支持 |
| 命令进程环境 | 新统一入口默认完整替换，区分缺失与空值；Windows 要求显式非空 SYSTEMROOT，缺失／空值预检报错；旧低层 API／CLI 保留继承兼容 | exec.CommandContext 未设置 Env，继承宿主环境；无任务级完整环境替换选项 | processkit 继承宿主环境，仅在配置时覆盖 JAVA_HOME；无任务级完整环境替换选项 | 暂不需要：已支持完整替换及继承兼容，正式依赖已交付 |
| 基础环境装配 | 显式 PrepareEnvironment 使用批准的 PATH 目录；Windows 系统目录取自明确配置或系统 API；分析入口不自动调用，无需提权 | 可显式配置 MavenCommand，否则按宿主 PATH 查找；无独立的白名单基础环境装配 API | 可显式配置 MavenCommand／JavaHome，否则按宿主 PATH 查找；无独立的白名单基础环境装配 API | 暂不需要：已有显式装配入口，无需改为隐式读取宿主 |
| HOME、JVM 与临时目录 | 私有 HOME／USERPROFILE、settings、TEMP／TMP／TMPDIR 及 JVM java.io.tmpdir；支持显式 HOME 快照与受控内存／证书库选项，结束后清理 | 为依赖树 JSON 创建临时目录并清理；未内建私有 HOME、JVM user.home／java.io.tmpdir 或启动配置隔离，沿用 Maven／宿主设置 | 临时目录预留唯一图文件名，图输出后按本轮文件名清理；未内建私有 HOME、JVM user.home／java.io.tmpdir 或启动配置隔离 | 暂不需要：已有私有资源及受控选项 |
| 源码与仓库资源 | 默认私有副本及临时仓库，可用只读种子；可显式借用独占源码、使用持久仓库分区和内核排他租约；记录源码复核，不删除外部资源 | 本地目录输入直接在调用方源码执行；原生本地仓库可由 LocalRepository／settings 指定；无内置源码快照复核、独占借用或仓库租约 | 本地目录输入直接在调用方源码执行，图写入模块 target；原生仓库可经 settings／附加 -Dmaven.repo.local 指定；无内置源码复核、独占借用或仓库租约 | 暂不需要：已兼顾私有副本、显式借用及租约管理 |
| 仓库缓存分区 | 租户／授权／策略、路由与凭据、环境等共同分区；无统一镜像时再按源码快照隔离；容量淘汰由调用方管理 | 静态元数据使用 dependencycache，解析缓存区分仓库／凭据上下文；原生 Maven 仓库按配置路径使用，无上述租户／源码分区及排他租约 | 静态元数据使用 dependencycache，POM 缓存区分仓库顺序及策略；原生 Maven 仓库按配置路径使用，无上述租户／源码分区及排他租约 | 暂不需要：已有分区与租约；容量管理继续由调用方负责 |
| 尝试记录与结果契约 | inventory schema 1.6 不变；独立 scago-maven-analysis/1 报告保存模式、许可、选择原因、每次完整 Result、资源指标并校验读回 | InventoryResult 发布共享 Result，保留任务／节点诊断和生产者错误；无独立的逐模式完整 Result 与资源指标报告 | InventoryResult 发布共享 Result，保留警告和错误；原生模块另有 ScanStrategy，无独立的逐模式完整 Result 与资源指标报告 | 暂不需要：已有共享 Result 及独立尝试报告 |

三者的原生解析器都已处理“共享依赖只显示在 test 路径下”等问题。实现入口见 [scago 能力矩阵](C:/ISEC/Deving/scago/maven/README.md:374)、[Maven 编排说明](C:/ISEC/Deving/scago/mavenanalysis/README.md)、[OpenSCA 原生解析](C:/ISEC/Deving/OpenSCA/opensca/sca/java/maven_dynamic.go:17)、[MurphySec 双图采集](C:/ISEC/Deving/murphysec/module/maven/plugin_scan.go:19)。

专项依据：[OpenSCA 按 POM 回退](C:/ISEC/Deving/OpenSCA/opensca/sca/java/sca.go:89)、[宿主 settings 发现](C:/ISEC/Deving/OpenSCA/opensca/sca/java/settings_loading.go:41)、[命令环境与工作目录](C:/ISEC/Deving/OpenSCA/opensca/sca/java/maven_dynamic.go:104)、[结果发布](C:/ISEC/Deving/OpenSCA/opensca/inventory.go:12)；[MurphySec 回退边界](C:/ISEC/Deving/murphysec/module/maven/maven.go:57)、[项目 settings 与参数](C:/ISEC/Deving/murphysec/module/maven/settings_inputs.go:33)、[命令环境](C:/ISEC/Deving/murphysec/module/maven/mvn_graph_cmd.go:83)、[仓库缓存键](C:/ISEC/Deving/murphysec/module/maven/repository_context.go:48)、[结果发布](C:/ISEC/Deving/murphysec/sca/inventory.go:34)。静态元数据缓存与原生 Maven 本地仓库是不同资源；原生启动配置的实际解释取决于调用方选定的 Maven 启动器，不能推定静态解析已处理同样配置。

**npm 能力对比**

| 能力 | scago（本地 main，新增能力尚未推送／发布） | OpenSCA | MurphySec | 是否需要优化 |
|---|---|---|---|---|
| package-lock v1／v2／v3 | 主分支支持v1／v2／v3；v1安装树及requires复用同一图；公开固定提交的真实v1保留验收通过，peer／optional元数据缺口保持partial | 支持 | 支持 | 暂不需要：已补v1安装图和真实输入验收；不将元数据未知计为完整，更广npm版本继续验收 |
| 仅有锁文件、缺少 package.json | 支持显式锁文件入口；v1缺少清单时保留事实及可验证关系，根直接性／范围未知，不制造根边；真实v1隐藏清单复验通过，v2／v3清单一致性规则不变 | 支持 | 支持 | 暂不需要：已有lock-only路径；未知保持partial，DirectOnly保留未知路径事实；清单损坏也保留已知事实 |
| workspace／link | 按锁表保留项目／消费实例；源码发现支持受限 workspace glob 并记录 owner，锁未覆盖成员独立保留；安装观察逐段核验快照内相对链接，区分安装／真实／清单路径，不据源码包名伪造连边 | 锁表 importer 保留项目及依赖；祖先 workspace 简单匹配用于 override 根归属，不抑制扫描目录内独立清单 | 祖先 workspace glob 命中后跳过独立成员目录，根锁按 importer 读取成员 | 暂不需追加同类实现：真实 monorepo 的根 workspace 成员与四个独立锁项目已验；复杂真实 glob、安装链接仍需其他样本，受限模式外继续保留缺口 |
| 源码目录与多项目发现 | 在明确快照根内有界发现独立嵌套项目，根无清单也支持，复用锁／安装／清单及 Analysis。npmworkspace.Analyze 托管原生目录资源，Resolve 保留调用方 FS 入口；安装清单不当成独立源码项目，其他源码链接不跟随；原单文件入口保留 | 递归收集依赖文件，按目录组织独立 JS 项目；跳过 VCS 等目录，npm／pnpm／Yarn 另有选择规则 | 递归目录检查且 npm 支持嵌套项目，受深度／忽略规则限制；workspace 成员另判断 | 暂不需要：同类发现及目录调用入口已合并；不需为对齐而改 CLI 或接入 TanSpec |
| 嵌套安装、提升、多版本 | 支持锁表路径查找及实际安装清单读取，两者共用图构建器，保留不同版本、消费路径及作用域包 | 按安装路径查找和区分 | 按安装路径区分实例，已有 SDK 回归 | 暂不需追加同类实现：真实安装树636个物理位置已逐项核验，关系限额仍保留；不据一个普通目录样本宣称覆盖所有安装布局 |
| 实际 node_modules 读取与来源选择 | 默认锁优先，无锁读取同级已有安装，均无则保留声明；坏锁入口仍 failed，可读清单独立保留声明，整体 partial，不采用其他锁或安装版本；锁排除的安装目录不打开。Analyze 托管受约束且支持链接核验的 FS；显式 npminstalled 仍可独立使用，孤立事实范围未知，链接／字节／元数据限额受控。打开前以既有 Lstat 核验最终清单为普通文件、安装表及包路径为目录，拒绝特殊文件及其链接目标，保留已知事实 | 目录发现会收集实际安装清单；项目解析优先锁，无锁用安装清单／同名源码事实，否则保留未知声明；已有坏锁单独标记，不自动安装 | 默认 inspector 忽略 node_modules；静态锁表祖先查找不是磁盘读取；允许构建时可生成锁 | 读取、坏锁声明保留及特殊文件阻塞缺口已补齐；原真实目录602个匹配身份，索引漂移不丢事实。暂不需安装器，复杂真实链接布局仍待补样，不据此声称与 OpenSCA 等价 |
| 共享后代、循环引用 | 按安装路径及作用域建实例，保留生产共享后代和闭环边；范围投影按父边保留声明／诊断；关系限额保留已知事实 | 有图遍历实现 | 有专门的共享图、循环及不同安装实例回归 | 暂不需要：已补共享直接／传递实例、范围和限额保留回归；旧引擎发布异常单独保留 |
| alias | 保存声明名、真实组件名及安装路径；缺失真实名时仅作一致推导，冲突保持未知 | 使用锁记录中的真实包名 | 当前保留安装别名 | 暂不需要：已处理两引擎身份差异，不照搬安装别名身份 |
| optional／peer | optional 优先级保留原声明；optional peer 信息与必需 peer 缺口分别记录，缺失诊断随声明 owner／范围投影 | 区分 optional peer，并报告缺失的非 optional peer | 处理 optional／peer，但允许未安装 peer 被跳过 | 暂不需要：已补开发／直接范围归属及共享路径回归 |
| 无锁文件 | 单清单入口保留四类声明、alias、优先级及范围诊断；组合入口默认已有安装才发布观察版本，否则保留未知声明。安装缺项／坏项保留缺口；没有安装或 build 行为 | 从 node_modules／已扫描的同名项目清单取事实；否则版本未知、保留声明，并非该路径自动查询 registry | 允许构建时可执行 `npm i --package-lock-only`，禁用或失败后保留清单声明；已有坏锁解析错误与缺锁分开 | 暂不需追加版本推断：已补安装事实与纯声明两路径；不以同名源码项目代替安装证据，不在坏锁时静默降级 |
| overrides | 主分支复用公共规则观察，并区分版本不符／表达式不支持等诊断；不声称规则改变选中版本或证明原要求满足 | 使用共享工具记录规则 | 使用共享工具记录规则 | 暂不需要：观察能力已接入；分类增强用于说明缺口，不将规则观察升级为已生效证明 |

两个旧引擎的 overrides 都保留为**未核验规则**，没有证明规则实际改变了选中版本。scago 的 `npmsource` 则负责来源身份及受限本地归档读取，不会自行安装或解析依赖图。

安装读取源码依据：[OpenSCA 收集安装清单及项目选择](C:/ISEC/Deving/OpenSCA/opensca/sca/javascript/sca.go:57)、[祖先安装查找](C:/ISEC/Deving/OpenSCA/opensca/sca/javascript/npm.go:146)、[MurphySec 默认忽略](C:/ISEC/Deving/murphysec/inspector/auto_scan_ignore:1)。OpenSCA 的收集阶段与锁解析阶段分别描述；scago 在锁已选定时直接排除安装读取，避免把不参与结果的磁盘状态当成必要输入。

本轮以同输入独立采集核验两个差异，旧引擎解析器保持不变：

- **alias 身份不同**：OpenSCA 将 `safe-lodash → lodash` 发布为真实包身份；MurphySec 当前测试明确保留 `string-width-cjs` 等别名。应分别保存声明名、真实组件名和安装路径。[OpenSCA 测试](C:/ISEC/Deving/OpenSCA/opensca/sca/javascript/lockfile_test.go:116)、[MurphySec 实现](C:/ISEC/Deving/murphysec/module/npm/lockfile_v3.go:111)。
- **peer 覆盖判断不同**：OpenSCA 读取 `peerDependenciesMeta.optional`；MurphySec 当前锁模型没有该字段，缺失 peer 可被跳过。两者不能直接视为相同覆盖语义。

另外，两旧引擎已有独立的 pnpm、Yarn 实现；这些能力应与 npm package-lock 分开统计。

主分支已实现 npm v1／v2／v3 锁文件图、无锁清单声明及源码／安装观察编排，具体边界见 [npmlock](../npmlock/README.md)、[npmmanifest](../npmmanifest/README.md) 和 [npmworkspace](../npmworkspace/README.md)。锁文件事实不等于磁盘实际安装；只有清单不能证明具体选中版本。pnpm／Yarn 锁仍未实施。Maven 继续针对明确缺口增强；共享 Result 契约并不代表三者解析能力和结果等价。

以下为历史阶段验收和交付记录，其中“候选”“未合并”描述对应当时状态；当前交付状态以本文开头为准。

历史验收：两旧引擎 npm 包、三者 Maven 定向测试及 MurphySec npm SDK 图回归通过。本次补核在 Windows、GOWORK=off 下重跑 OpenSCA java／opensca、MurphySec maven／sca 四包的相关定向测试，通过原生选中事实保留、当前轮图清理、配置优先级、缓存上下文及 Result／JSON 回读断言。命令相关测试使用受控夹具；宿主环境继承、私有资源与启动配置边界依据源码核对，本次未新增真实 Maven／跨平台运行，不重跑 npm、全仓或 race。

本轮实现验收：Windows／Linux 相关包、最低 Go 版本检查、vet 及真实 Maven／JVM 冷热缓存验收通过；Linux 以 UID 1000 运行。未执行全仓／race、Maven 4 或公共项目全集，macOS 仅交叉编译。完整记录见 [实施说明](C:/ISEC/Deving/scago/implementation-notes.md)。

交付状态：processkit v0.3.0 已发布；scago 升级正式模块并完成 GOWORK=off 定向验收后合并主分支，本轮临时工作区及 sca 分支清理。scago 未新增发布 tag；TanSpec 接入等待用户后续改造完成后另行确认。

npm 候选验收：Windows Go1.25.5／Linux Go1.26.4（UID1000），npmlock、inventory、
npmsource 各 364 项测试及子测试通过事件、零跳过；对应覆盖率 94.2%／88.3%／90.4%，
两平台相关 vet 和 Windows npmlock 构建通过。该轮公共核心未改动，完整 Result 的 JSON
回读、八种范围投影及 matching 消费实例已验；不执行全仓／race，不修改旧引擎或 TanSpec。

后续缺陷修正：关系预算与锁事实保留分开；inventory 沿用 schema 1.6，补充独立声明的 owner／scope 投影及诊断声明引用优先。Windows Go1.25.5／Linux Go1.26.4 四个相关包各 501 项测试及子测试通过、零跳过，相关 vet／构建通过；Maven／CLI 相关范围回归通过。用户提供的真实锁快照复验：常规 510 候选／800 关系不变，MaxRelations=1 保留全部 510 候选和 801 声明、仅 1 关系且 partial；直接视图 complete、33 候选。原始项目留在独立验收目录，未纳入公共夹具。

P0／P1 专项补核：修正共享直接目标的传递声明／范围诊断残留、bundled 诊断归属、optional 覆盖前的清单差异漏报，以及旧 DeclaredVersion 摘要在 JSON 规范化时恢复已排除声明；未知归属告警继续保留。Windows／Linux 四相关包各平台合计542项测试及子测试通过、零跳过，含显式真实快照验收；相关 vet、构建及 Maven／CLI 范围回归通过。完整图仍为510候选／800关系；直接视图为33候选／33关系，移除原视图中的9条已知传递父边。默认夹具和可选真实目录复用项目内验收入口，未提供真实目录时明确跳过，不计为通过。

同一合成输入的 v2／v3、lock-only 和缺失 peer 四组，分别使用三个独立 SDK 采集。
OpenSCA 在前三组的 Result 发布阶段因关系引用缺失声明被拒绝，保留未校验映射与日志，
不能计为合法结果通过或宣称三方图等价；缺失 peer 小输入可正常发布。具体身份、
workspace 未知版本、实例和状态差异见 [输入与验收记录](../testdata/npm_projects/README.md)。
这是新发现的外部引擎遗留问题，本轮不扩大修复范围；scago 候选与 MurphySec 的
采集结果已通过共享契约校验。npm 本轮收口不新增发布 tag，也不接入 TanSpec。

合并前全仓验收（32b4020）：Windows Go1.25.5 为15包／2138项，Linux Go1.26.4（UID1000）为15包／2135项测试及子测试通过事件，零失败；两平台 vet、构建和模块校验通过，GOWORK=off。真实 npm 快照已显式启用。可选 Maven 原生命令／公网／oracle 等未配置输入的用例及 Windows 链接权限用例有跳过，不计为通过；未运行 race 或 npm 安装。原真实项目身份、安装路径及801条声明保持不变。

sca-npm-hardening 候选：复用既有 semver，诊断代码／公共 API／schema 均不变；Context 增加要求核验分类、原始表达式与已知选中版本。真实快照18项范围缺口确认为17项 version_mismatch、1项 constraint_unsupported（latest）；17项涉及的包名也出现在 overrides 中，但不能据此证明规则应用，整体仍 partial。六组 v2／v3 快照均覆盖完整／限额、八范围、JSON 及 CycloneDX 回读；保留标准格式不能替代完整审计的边界。Windows／Linux四相关包各572项测试及子测试通过、零跳过；相关vet、构建、模块校验通过，npmlock覆盖率95.2%。本候选未重跑全仓／race或可选Maven外部验收，未对接TanSpec。

后续v1候选按用户选择A实施：缺少清单保留锁事实及可验证关系，根直接性和范围未知；不把顶层提升记录或dev标志当根声明。v1／v2／v3等价合成安装图身份及关系一致；v1缺少peer／optional元数据，状态保留partial。两平台四相关包各577项测试及子测试通过、零失败／跳过，npmlock覆盖率95.1%；相关vet、构建、模块校验及受控Maven／CLI范围回归通过。既有真实v3项目仍510候选／568实例／800关系，直接视图complete、33候选／33关系。未验真实v1项目、npm安装器、可选Maven外部环境或全仓／race；整体独立分析SDK成熟度仍未达标，不发布新tag或接入TanSpec。

2027-01-01补齐真实v1专项：本机Git获取公开应用示例的固定历史提交，来源及摘要见[验收输入](../testdata/npm_projects/README.md#公开-v1-固定提交验收2027-01-01)。552个原始安装位置、809项requires逐项保留核对通过；有／无清单均454候选，关系限额1不丢失已知事实。已知空图可complete，缺少清单的空图仍partial；元数据缺口随范围内实例保留。Windows／Linux npmlock各147项通过、零失败／跳过，覆盖率94.9%，相关vet通过；原真实v3复验不变。本轮仅补测试和现有文档，未重跑全仓／race或安装器，不据此宣称两旧引擎等价；候选仍待合并验收，不对接TanSpec。

候选244679d合并前收口：差异审查未发现新增阻塞，公共inventory／schema1.6／模块依赖未变。Windows Go1.25.5全仓15包／2178项、Linux Go1.26.4（UID1000）15包／2175项测试及子测试通过，零失败；两平台vet、构建、模块校验及Python各31项通过，显式真实v3参与全仓，真实v1另在两平台复验通过。Windows19项、Linux17项可选外部／平台用例跳过，具体名称和原因见实施记录，不计为通过。未运行race、真实Maven新一轮或安装器等价验收；本轮仅更新既有文档，等待用户确认本地合并与清理，不推送／发布或对接TanSpec。

用户确认A后已本地快进合并至d7449c2，并清理本次sca-npm-hardening分支及工作区；真实输入保留。当前能力已在原表更新，历史候选记录保留。合并后仅同步交付文档，未改受测代码，未推送／发布或对接TanSpec。

后续交付：用户选择将未推送历史分类整理为a1f7f7a（共享结果）、ca3d49d（npm能力与测试）、1bec240（文档），文件树与43a8ff8一致；原历史在backup/npm-before-regroup-20270101-43a8ff8保留。用户另确认推送后，三个提交已同步origin/main，无新tag。

历史无锁P1候选验收：sca-npm-manifest新增显式清单入口，读取边界、字段及声明规则由锁解析提取复用；仅保留声明，不推断依赖安装事实。Windows Go1.25.5／Linux Go1.26.4（UID1000），GOWORK=off，六相关包各593项测试及子测试通过、零失败／跳过，相关vet、构建及模块校验通过；两份真实清单33／11条原始声明全部保留，既有v1／v3锁图不变。仅声明结果的完整审计使用Result JSON，标准SBOM可能无可匹配依赖，不制造节点绕过该边界。该验收阶段未合并、不执行全仓／race或安装器验收；最新收口状态如下。

当前收口：P1已合并，四个分类提交经确认正常推送至origin/main 9d2e6f3，无新tag；之后的新提交仍不推送。源码候选sca-npm-source已按方案C复用原sca-npm-installed 8ae2d1d的共享图及安装观察器，原实验分支保留，边界见[npmworkspace](../npmworkspace/README.md)。旧引擎这一项对比为固定提交源码核对，另有此前OpenSCA清单／安装声明定向用例通过；本轮不重跑它们或证明图等价，不执行安装、不改CLI、不对接TanSpec。

源码候选06d5e35定向验收：Windows Go1.25.5／Linux Go1.26.4（UID1000），GOWORK=off，七相关包分别645／646项测试及子测试通过，零失败；补齐聚合容量专项后，npmworkspace全包分别53／54项通过、覆盖率92.6%。Windows真实链接创建权限用例跳过1项，Linux实际运行通过；模拟链接、根路径、预算、取消、失败隔离、来源重绑定及JSON／八范围均已验。真实v3仍510候选／568实例／800关系，真实v1仍454／579／835，组合入口与原单锁入口对齐；这些项目均非真实monorepo。两平台相关vet、构建（含原Maven CLI）和模块校验通过，未运行全仓、race、npm安装器或旧引擎新一轮采集。新提交保留本地候选，未合并、推送或发布。

方案C候选3d76d7f／7acb86c历史验收：复用原安装观察器与共享图，默认锁优先、无锁读取已有安装、无安装保留声明；坏锁不回退，不执行安装或build。Windows Go1.25.5／Linux Go1.26.4（UID1000），GOWORK=off，8个有测试的相关包分别675／677项通过，零失败；共享npmdata通过解析入口执行。Windows两项原生符号链接权限用例跳过，Linux均实际通过；最终计量调整后受影响四包再次229／231项通过。相关vet、构建及模块校验均通过，真实v1／v3锁回归不变。已验来源选择、锁／安装版本冲突、隔离、缺项、孤立事实、限额、链接、取消、指纹及完整Result／八范围／SBOM回读；当时缺少的真实输入专项已在下轮补齐。当前仅本地候选，原实验及已有成果保留，不推送／发布或对接TanSpec。

2027-01-01补齐真实输入专项：只读本机既有安装目录，独立核对636个实际安装位置／602个匹配身份；安装索引42条磁盘缺失、6个实际位置未索引，均按实际清单处理，关系限额1不丢已知事实。真实monorepo发现17份依赖输入，根及三个嵌套锁项目独立保留，ui由根workspace锁覆盖；另8个仓库测试夹具清单保留，不计为真实业务项目。两份结果合理partial，未证明的消费路径和bundled闭包不伪造完整。Windows／Linux相关8个有测试包分别678／680项测试及子测试通过，零失败；Windows两项链接权限用例跳过，Linux零跳过，相关vet、构建、模块校验通过。Linux只读同一Windows安装目录，不代表Linux原生安装。仅补持续测试及既有文档，未运行全仓／race、安装器等价或旧引擎新一轮采集；来源、摘要及边界见[真实输入](../testdata/npm_projects/README.md#真实安装目录与-monorepo验收2027-01-01)。候选未合并、推送或发布，不对接TanSpec。

2027-01-01托管入口：按确认方案在 npmworkspace 增加 Analyze(ctx, directory, options)，内部打开／关闭 os.Root 并委托原 Resolve，不另建解析门面包或结果类型。空目录拒绝，仅新入口默认 Root="."；输入仍须稳定，不提供自动快照。Windows Go1.25.5／Linux Go1.26.4 相关8个有测试包分别703／705项测试及子测试通过，零失败；Windows两项链接权限用例跳过，Linux均实际通过、零跳过。两平台相关vet、构建及模块校验通过；真实输入、外部包示例、来源顺序、坏锁不降级、限额、取消、关闭错误与事实保留均已核验。未执行全仓／race；本地候选尚未合并、推送、发布或对接TanSpec。

2027-01-01坏锁声明保留：用户选择独立入口方案。坏锁项目继续 failed，已成功读取的同目录清单复用原解析器保留四类依赖和 alias 等原始声明，整体有事实为 partial，不产生依赖选中版本或依赖边，不读取安装或低优先锁。取消／限额及已有 partial 锁不触发该路径；父锁成员与自己的独立声明选择并存。两平台相关8个有测试包分别715／717项测试及子测试通过、零失败，Windows两项链接权限跳过、Linux零跳过；相关vet、构建、模块校验通过，真实输入结果不变。未全仓／race，候选未合并、推送、发布或对接TanSpec。

2027-01-01外部消费与候选审查收口：示例及外部包测试先保存完整 Result，再处理扫描错误；正常、坏锁及混合项目经 JSON 保存／回读、来源重绑定和八范围核验。审查发现的实际 FIFO 阻塞已修复，安装观察复用计量内 Lstat，在 Open 前检查最终类型，特殊输入保留缺口及其他事实。两个公开入口的14组原生正常／FIFO／链接场景均及时返回；Windows／Linux 相关包分别729／736项通过事件，零失败，Windows两项链接权限跳过、Linux零跳过。两平台各40项受控 Maven／CLI 对照及相关 vet、构建、模块校验通过，真实输入结果与摘要不变。未全仓／race、复杂真实链接布局或旧引擎新一轮采集；候选仍未合并、推送、发布或对接 TanSpec。
