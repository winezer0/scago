# scago 能力对比差异表

更新：2026-12-31。scago 按 `sca` 分支候选 `cc8b3b6` 更新，基线为 `main 646e550`；本次专项核对 OpenSCA `main 78c11d3`、MurphySec `main 9d48de5` 的 Maven 配置、命令执行、回退、资源及结果发布链路。

scago 候选依赖 processkit `sca 00f0da7`，尚未合并或发布，未对接 TanSpec。表中资源隔离结论针对引擎内置能力；调用方另设容器、环境或工作目录不等同于引擎已经提供对应契约。

“是否需要优化”仅评价 scago 相对两外部引擎的功能缺口，以当前 sca 候选为准；“暂不需要”表示本次未发现需要追赶的明确差距，不代表结果完全等价或验收已覆盖所有场景。

**Maven 能力对比**

| 能力 | scago（sca 分支候选） | OpenSCA | MurphySec | 是否需要优化 |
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
| 命令进程环境 | 新统一入口默认完整替换，区分缺失与空值；Windows 要求显式非空 SYSTEMROOT，缺失／空值预检报错；旧低层 API／CLI 保留继承兼容 | exec.CommandContext 未设置 Env，继承宿主环境；无任务级完整环境替换选项 | processkit 继承宿主环境，仅在配置时覆盖 JAVA_HOME；无任务级完整环境替换选项 | 暂不需要：候选已支持完整替换及继承兼容，待正式依赖交付 |
| 基础环境装配 | 显式 PrepareEnvironment 使用批准的 PATH 目录；Windows 系统目录取自明确配置或系统 API；分析入口不自动调用，无需提权 | 可显式配置 MavenCommand，否则按宿主 PATH 查找；无独立的白名单基础环境装配 API | 可显式配置 MavenCommand／JavaHome，否则按宿主 PATH 查找；无独立的白名单基础环境装配 API | 暂不需要：已有显式装配入口，无需改为隐式读取宿主 |
| HOME、JVM 与临时目录 | 私有 HOME／USERPROFILE、settings、TEMP／TMP／TMPDIR 及 JVM java.io.tmpdir；支持显式 HOME 快照与受控内存／证书库选项，结束后清理 | 为依赖树 JSON 创建临时目录并清理；未内建私有 HOME、JVM user.home／java.io.tmpdir 或启动配置隔离，沿用 Maven／宿主设置 | 临时目录预留唯一图文件名，图输出后按本轮文件名清理；未内建私有 HOME、JVM user.home／java.io.tmpdir 或启动配置隔离 | 暂不需要：候选已有私有资源及受控选项 |
| 源码与仓库资源 | 默认私有副本及临时仓库，可用只读种子；可显式借用独占源码、使用持久仓库分区和内核排他租约；记录源码复核，不删除外部资源 | 本地目录输入直接在调用方源码执行；原生本地仓库可由 LocalRepository／settings 指定；无内置源码快照复核、独占借用或仓库租约 | 本地目录输入直接在调用方源码执行，图写入模块 target；原生仓库可经 settings／附加 -Dmaven.repo.local 指定；无内置源码复核、独占借用或仓库租约 | 暂不需要：已兼顾私有副本、显式借用及租约管理 |
| 仓库缓存分区 | 租户／授权／策略、路由与凭据、环境等共同分区；无统一镜像时再按源码快照隔离；容量淘汰由调用方管理 | 静态元数据使用 dependencycache，解析缓存区分仓库／凭据上下文；原生 Maven 仓库按配置路径使用，无上述租户／源码分区及排他租约 | 静态元数据使用 dependencycache，POM 缓存区分仓库顺序及策略；原生 Maven 仓库按配置路径使用，无上述租户／源码分区及排他租约 | 暂不需要：候选已有分区与租约；容量管理继续由调用方负责 |
| 尝试记录与结果契约 | inventory schema 1.6 不变；独立 scago-maven-analysis/1 报告保存模式、许可、选择原因、每次完整 Result、资源指标并校验读回 | InventoryResult 发布共享 Result，保留任务／节点诊断和生产者错误；无独立的逐模式完整 Result 与资源指标报告 | InventoryResult 发布共享 Result，保留警告和错误；原生模块另有 ScanStrategy，无独立的逐模式完整 Result 与资源指标报告 | 暂不需要：已有共享 Result 及独立尝试报告 |

三者的原生解析器都已处理“共享依赖只显示在 test 路径下”等问题。实现入口见 [scago 能力矩阵](C:/ISEC/Deving/scago/maven/README.md:374)、[sca 分支编排说明](C:/ISEC/Deving/worktrees/scago-sca/mavenanalysis/README.md)、[OpenSCA 原生解析](C:/ISEC/Deving/OpenSCA/opensca/sca/java/maven_dynamic.go:17)、[MurphySec 双图采集](C:/ISEC/Deving/murphysec/module/maven/plugin_scan.go:19)。

专项依据：[OpenSCA 按 POM 回退](C:/ISEC/Deving/OpenSCA/opensca/sca/java/sca.go:89)、[宿主 settings 发现](C:/ISEC/Deving/OpenSCA/opensca/sca/java/settings_loading.go:41)、[命令环境与工作目录](C:/ISEC/Deving/OpenSCA/opensca/sca/java/maven_dynamic.go:104)、[结果发布](C:/ISEC/Deving/OpenSCA/opensca/inventory.go:12)；[MurphySec 回退边界](C:/ISEC/Deving/murphysec/module/maven/maven.go:57)、[项目 settings 与参数](C:/ISEC/Deving/murphysec/module/maven/settings_inputs.go:33)、[命令环境](C:/ISEC/Deving/murphysec/module/maven/mvn_graph_cmd.go:83)、[仓库缓存键](C:/ISEC/Deving/murphysec/module/maven/repository_context.go:48)、[结果发布](C:/ISEC/Deving/murphysec/sca/inventory.go:34)。静态元数据缓存与原生 Maven 本地仓库是不同资源；原生启动配置的实际解释取决于调用方选定的 Maven 启动器，不能推定静态解析已处理同样配置。

**npm 能力对比**

| 能力 | scago | OpenSCA | MurphySec | 是否需要优化 |
|---|---|---|---|---|
| package-lock v1／v2／v3 | 尚无解析器 | 支持 | 支持 | 需要：补齐锁文件解析器及三种格式的差异验收 |
| 仅有锁文件、缺少 package.json | 尚无入口 | 支持 | 支持 | 需要：支持锁文件独立入口，不依赖清单存在 |
| workspace／link | 尚无锁文件图 | 保留 workspace 项目及依赖 | 纳入 workspace 依赖 | 需要：构建 workspace、链接目标及其依赖关系 |
| 嵌套安装、提升、多版本 | 尚无锁文件图 | 按安装路径查找和区分 | 按安装路径区分实例，已有 SDK 回归 | 需要：按安装路径解析依赖并区分不同实例 |
| 共享后代、循环引用 | 只有公共图契约 | 有图遍历实现 | 有专门的共享图、循环及不同安装实例回归 | 需要：在 npm 图中落实共享实例、循环处理及路径验收 |
| alias | 尚无完整解析 | 使用锁记录中的真实包名 | 当前保留安装别名 | 需要：分别保存声明名、真实组件名和安装路径 |
| optional／peer | 只有部分公共支撑 | 区分 optional peer，并报告缺失的非 optional peer | 处理 optional／peer，但允许未安装 peer 被跳过 | 需要：建模 optional peer，并明确缺失依赖的覆盖诊断 |
| 无锁文件 | 来源身份工具可复用 | 从 node_modules／项目清单取事实；未解析版本保留声明 | 可按构建策略执行 `npm i --package-lock-only`；失败后保留清单声明 | 需要：补清单及 node_modules 事实读取，保留未解析声明；安装行为须由显式策略控制 |
| overrides | 提供规则观察工具 | 使用共享工具记录规则 | 使用共享工具记录规则 | 需要接入：npm 解析入口复用规则观察工具；保持未核验语义，不另写规则求解器 |

两个旧引擎的 overrides 都保留为**未核验规则**，没有证明规则实际改变了选中版本。scago 的 `npmsource` 则负责来源身份及受限本地归档读取，不会自行安装或解析依赖图。

这里有两个需要单独验收的差异：

- **alias 身份不同**：OpenSCA 将 `safe-lodash → lodash` 发布为真实包身份；MurphySec 当前测试明确保留 `string-width-cjs` 等别名。应分别保存声明名、真实组件名和安装路径。[OpenSCA 测试](C:/ISEC/Deving/OpenSCA/opensca/sca/javascript/lockfile_test.go:116)、[MurphySec 实现](C:/ISEC/Deving/murphysec/module/npm/lockfile_v3.go:111)。
- **peer 覆盖判断不同**：OpenSCA 读取 `peerDependenciesMeta.optional`；MurphySec 当前锁模型没有该字段，缺失 peer 可被跳过。两者不能直接视为相同覆盖语义。

另外，两旧引擎已有独立的 pnpm、Yarn 实现；这些能力应与 npm package-lock 分开统计。

据此，前面的增强建议需要收紧为：**优先补 scago 的 npm 锁文件图，吸收两旧引擎已验证的场景，同时重新统一 alias、peer、workspace 和缺失依赖的语义。** Maven 继续针对明确缺口增强；现有三者共享 Result 契约，并不代表解析能力和结果已经等价。

历史验收：两旧引擎 npm 包、三者 Maven 定向测试及 MurphySec npm SDK 图回归通过。本次补核在 Windows、GOWORK=off 下重跑 OpenSCA java／opensca、MurphySec maven／sca 四包的相关定向测试，通过原生选中事实保留、当前轮图清理、配置优先级、缓存上下文及 Result／JSON 回读断言。命令相关测试使用受控夹具；宿主环境继承、私有资源与启动配置边界依据源码核对，本次未新增真实 Maven／跨平台运行，不重跑 npm、全仓或 race。

候选验收：Windows／Linux 相关包、最低 Go 版本检查、vet 及真实 Maven／JVM 冷热缓存验收通过；Linux 以 UID 1000 运行。未执行全仓／race、Maven 4 或公共项目全集，macOS 仅交叉编译。完整记录见 [实施说明](C:/ISEC/Deving/worktrees/scago-sca/implementation-notes.md)。

交付状态：两个 `sca` 分支保留供审阅，未合并、推送或发布；processkit 正式发布并完成 scago 模块升级、GOWORK=off 验收前，须使用本地 Go workspace 联调。TanSpec 接入等待用户后续改造完成后另行确认。
