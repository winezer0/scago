# scago 能力对比差异表

更新：2026-12-31。scago 按 `sca` 分支候选 `cc8b3b6` 更新，基线为 `main 646e550`；OpenSCA、MurphySec 沿用已核对的 `main 78c11d3`／`main 9d48de5`。

scago 候选依赖 processkit `sca 00f0da7`，尚未合并或发布，未对接 TanSpec。表中“未专项核对”表示尚未确认对应能力，不能据此认定其他引擎不支持。

**Maven 能力对比**

| 能力 | scago（sca 分支候选） | OpenSCA | MurphySec |
|---|---|---|---|
| parent／BOM、属性、profile | 支持，并保留条件探索与来源证据 | 支持，有目标环境及条件分支 | 支持，有目标环境及条件分支 |
| 传递依赖、仲裁、scope、optional、排除 | 支持 | 支持 | 支持 |
| 多模块／多入口 | 按入口隔离 reactor，记录发现、选择和未探索状态 | 有 reactor 选择及本地 GAV 关联 | 有模块发现、选择及 reactor 推断 |
| relocation 坐标迁移 | 已实现迁移链、身份仲裁和证据查询 | 未见同等静态闭环及验收 | 未见同等静态闭环及验收 |
| 扩展影响 | 已审阅部分 bundle、os-maven-plugin 语义；未知保持缺口 | 未见同等静态扩展能力层 | 未见同等静态扩展能力层 |
| 原生解析 | effective POM＋选中树＋详细树 | dependency-plugin 选中树＋详细树 | depgraph-plugin 选中图＋详细图 |
| 模式选择 | mavenanalysis 统一 static／native／auto，默认 static，执行许可独立；保留旧入口兼容 | 可先尝试原生，再静态解析未成功的 POM | 原生不可用时走备用静态解析 |
| 失败回退与已知事实 | auto 在许可、工具或目标不适用时选择静态；执行失败且没有可用图／组件／声明时才回退；保留原生 partial，不拼接两模式图 | 原生失败后静态解析未成功的 POM；事实保留及混合边界未专项核对 | 原生不可用时备用静态解析；事实保留及混合边界未专项核对 |
| 配置与运行边界 | 默认不发现宿主配置；可显式开启发现或进程环境继承；全局 settings 发现使用所选 Maven 安装根 | 支持任务配置及宿主配置读取 | 支持任务配置及宿主配置读取 |
| 项目启动配置 | 原生读取 .mvn 文件；统一静态单 POM 入口保守支持每行一个 -P／-D，任务属性优先，未建模项报告缺口 | 未专项核对 | 未专项核对 |
| 命令进程环境 | 新统一入口默认完整替换，区分缺失与空值；Windows 要求显式非空 SYSTEMROOT，缺失／空值预检报错；旧低层 API／CLI 保留继承兼容 | 未专项核对完整替换语义 | 未专项核对完整替换语义 |
| 基础环境装配 | 显式 PrepareEnvironment 使用批准的 PATH 目录；Windows 系统目录取自明确配置或系统 API；分析入口不自动调用，无需提权 | 未专项核对 | 未专项核对 |
| HOME、JVM 与临时目录 | 私有 HOME／USERPROFILE、settings、TEMP／TMP／TMPDIR 及 JVM java.io.tmpdir；支持显式 HOME 快照与受控内存／证书库选项，结束后清理 | 未专项核对上述私有资源契约 | 未专项核对上述私有资源契约 |
| 源码与仓库资源 | 默认私有副本及临时仓库，可用只读种子；可显式借用独占源码、使用持久仓库分区和内核排他租约；记录源码复核，不删除外部资源 | 未专项核对借用、持久分区及租约契约 | 未专项核对借用、持久分区及租约契约 |
| 仓库缓存分区 | 租户／授权／策略、路由与凭据、环境等共同分区；无统一镜像时再按源码快照隔离；容量淘汰由调用方管理 | 未专项核对 | 未专项核对 |
| 尝试记录与结果契约 | inventory schema 1.6 不变；独立 scago-maven-analysis/1 报告保存模式、许可、选择原因、每次完整 Result、资源指标并校验读回 | 支持共享 Result；独立尝试报告未专项核对 | 支持共享 Result；独立尝试报告未专项核对 |

三者的原生解析器都已处理“共享依赖只显示在 test 路径下”等问题。实现入口见 [scago 能力矩阵](C:/ISEC/Deving/scago/maven/README.md:374)、[sca 分支编排说明](C:/ISEC/Deving/worktrees/scago-sca/mavenanalysis/README.md)、[OpenSCA 原生解析](C:/ISEC/Deving/OpenSCA/opensca/sca/java/maven_dynamic.go:17)、[MurphySec 双图采集](C:/ISEC/Deving/murphysec/module/maven/plugin_scan.go:19)。

**npm 能力对比**

| 能力 | scago | OpenSCA | MurphySec |
|---|---|---|---|
| package-lock v1／v2／v3 | 尚无解析器 | 支持 | 支持 |
| 仅有锁文件、缺少 package.json | 尚无入口 | 支持 | 支持 |
| workspace／link | 尚无锁文件图 | 保留 workspace 项目及依赖 | 纳入 workspace 依赖 |
| 嵌套安装、提升、多版本 | 尚无锁文件图 | 按安装路径查找和区分 | 按安装路径区分实例，已有 SDK 回归 |
| 共享后代、循环引用 | 只有公共图契约 | 有图遍历实现 | 有专门的共享图、循环及不同安装实例回归 |
| alias | 尚无完整解析 | 使用锁记录中的真实包名 | 当前保留安装别名 |
| optional／peer | 只有部分公共支撑 | 区分 optional peer，并报告缺失的非 optional peer | 处理 optional／peer，但允许未安装 peer 被跳过 |
| 无锁文件 | 来源身份工具可复用 | 从 node_modules／项目清单取事实；未解析版本保留声明 | 可按构建策略执行 `npm i --package-lock-only`；失败后保留清单声明 |
| overrides | 提供规则观察工具 | 使用共享工具记录规则 | 使用共享工具记录规则 |

两个旧引擎的 overrides 都保留为**未核验规则**，没有证明规则实际改变了选中版本。scago 的 `npmsource` 则负责来源身份及受限本地归档读取，不会自行安装或解析依赖图。

这里有两个需要单独验收的差异：

- **alias 身份不同**：OpenSCA 将 `safe-lodash → lodash` 发布为真实包身份；MurphySec 当前测试明确保留 `string-width-cjs` 等别名。应分别保存声明名、真实组件名和安装路径。[OpenSCA 测试](C:/ISEC/Deving/OpenSCA/opensca/sca/javascript/lockfile_test.go:116)、[MurphySec 实现](C:/ISEC/Deving/murphysec/module/npm/lockfile_v3.go:111)。
- **peer 覆盖判断不同**：OpenSCA 读取 `peerDependenciesMeta.optional`；MurphySec 当前锁模型没有该字段，缺失 peer 可被跳过。两者不能直接视为相同覆盖语义。

另外，两旧引擎已有独立的 pnpm、Yarn 实现；这些能力应与 npm package-lock 分开统计。

据此，前面的增强建议需要收紧为：**优先补 scago 的 npm 锁文件图，吸收两旧引擎已验证的场景，同时重新统一 alias、peer、workspace 和缺失依赖的语义。** Maven 继续针对明确缺口增强；现有三者共享 Result 契约，并不代表解析能力和结果已经等价。

上述为历史源码比对及定向验收：两旧引擎 npm 包、三者 Maven 定向测试及 MurphySec npm SDK 图回归通过。本轮不重跑旧引擎，不据此扩大新能力的验收范围。

候选验收：Windows／Linux 相关包、最低 Go 版本检查、vet 及真实 Maven／JVM 冷热缓存验收通过；Linux 以 UID 1000 运行。未执行全仓／race、Maven 4 或公共项目全集，macOS 仅交叉编译。完整记录见 [实施说明](C:/ISEC/Deving/worktrees/scago-sca/implementation-notes.md)。

交付状态：两个 `sca` 分支保留供审阅，未合并、推送或发布；processkit 正式发布并完成 scago 模块升级、GOWORK=off 验收前，须使用本地 Go workspace 联调。TanSpec 接入等待用户后续改造完成后另行确认。
