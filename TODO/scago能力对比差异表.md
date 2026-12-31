# scago 能力对比差异表

更新：2026-12-31。下文先保留 main 基线能力对比，再记录本轮 `sca` 分支候选增强。
候选代码尚未合并或发布，依赖 processkit 的配套 `sca` 分支；**未对接、未修改 TanSpec**。


已确认两点关键差异：三者都支持 Maven 静态解析和原生命令，但 scago 将两种模式显式分开，另外两者有原生解析失败后回退静态解析的流程。npm 方面，OpenSCA、MurphySec 都已支持 package-lock v1／v2／v3 和 workspace 依赖；scago 目前还没有锁文件图入口。


npm 复验已通过，也核实了两处值得纳入 scago 设计的差异：OpenSCA 按锁记录中的真实包名处理 alias，MurphySec 当前保留安装别名；OpenSCA 区分 optional peer 并报告缺失的非 optional peer，MurphySec 允许未安装的 peer 被跳过。新增解析器需要分别保留声明名、真实身份和安装实例。


当前差异很明确：**Maven 三者都有静态与原生解析，scago 在静态语义、证据和边界管理上更系统；npm 则是 OpenSCA、MurphySec 已有解析流程，scago 尚缺锁文件图。**

以下依据本机二开仓库当前 `main`：scago `646e550`、OpenSCA `78c11d3`、MurphySec `9d48de5`。

**Maven 能力对比（main 基线）**

| 能力 | scago | OpenSCA | MurphySec |
|---|---|---|---|
| parent／BOM、属性、profile | 支持，并保留条件探索与来源证据 | 支持，有目标环境及条件分支 | 支持，有目标环境及条件分支 |
| 传递依赖、仲裁、scope、optional、排除 | 支持 | 支持 | 支持 |
| 多模块／多入口 | 按入口隔离 reactor，记录发现、选择和未探索状态 | 有 reactor 选择及本地 GAV 关联 | 有模块发现、选择及 reactor 推断 |
| relocation 坐标迁移 | 已实现迁移链、身份仲裁和证据查询 | 未见同等静态闭环及验收 | 未见同等静态闭环及验收 |
| 扩展影响 | 已审阅部分 bundle、os-maven-plugin 语义；未知保持缺口 | 未见同等静态扩展能力层 | 未见同等静态扩展能力层 |
| 原生解析 | effective POM＋选中树＋详细树 | dependency-plugin 选中树＋详细树 | depgraph-plugin 选中图＋详细图 |
| 模式选择 | 静态与命令入口显式分开 | 可先尝试原生，再静态解析未成功的 POM | 原生不可用时走备用静态解析 |
| 配置与运行边界 | 默认不发现宿主配置；命令使用私有源码、HOME、settings、仓库 | 支持任务配置及宿主配置读取 | 支持任务配置及宿主配置读取 |

三者的原生解析器都已处理“共享依赖只显示在 test 路径下”等问题，不能再将旧引擎视为简单读取一棵树。实现入口见 [scago 能力矩阵](C:/ISEC/Deving/scago/maven/README.md:374)、[OpenSCA 原生解析](C:/ISEC/Deving/OpenSCA/opensca/sca/java/maven_dynamic.go:17)、[MurphySec 双图采集](C:/ISEC/Deving/murphysec/module/maven/plugin_scan.go:19)。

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

## sca 分支本轮增强

| 能力 | main 基线 | sca 分支候选 |
|---|---|---|
| SDK／CLI 模式选择 | maven／mavenexec 独立入口，CLI 布尔开关 | 新增 mavenanalysis 统一 static／native／auto；默认 static，执行许可独立 |
| 自动回退 | scago 未提供统一策略 | 工具不可用或目标不适用时选静态；原生执行失败且没有可用图／组件／声明时才回退 |
| 已知原生事实 | 保留 partial | 继续保留；不以静态结果覆盖已有原生事实，不拼接两模式图 |
| 尝试与最终结果 | 只有单次 Result | 独立版本报告保存请求模式、许可、选择原因、每次 Result 及资源指标；支持校验读回 |
| 宿主配置发现 | 默认关闭 | 继续默认关闭；服务／CI 显式装配，本地按需开启；发现全局配置时使用所选 Maven 安装根 |
| 命令进程环境 | 冻结普通宿主变量，清理启动注入变量 | 新统一入口默认完整替换；保留低层 API 和旧 CLI 开关的继承兼容行为 |
| 基础环境装配 | 由宿主环境提供运行变量 | 显式 PrepareEnvironment 生成平台基础环境；Windows 系统目录来自明确配置或系统 API，PATH 仅含批准目录，分析入口不自动调用 |
| 私有 HOME | 自动建立，不读取宿主 HOME | 保持私有；新增显式 HOME 文件快照和受控 JVM 内存／证书库选项，内容不公开 |
| 私有临时目录 | 启动环境可使用宿主临时目录 | 每次工作区独立 TEMP／TMP／TMPDIR 及 JVM java.io.tmpdir，结束后清理；使用普通用户可写目录，无需提权 |
| 项目启动配置 | 原生 Maven 读取 .mvn 文件 | 原生继续读取；统一静态单 POM 入口保守支持每行一个 -P／-D，任务属性优先；未建模项保留缺口 |
| 源码资源 | 每次全量复制 | 默认复制；可显式租借调用方独占的可丢弃源码目录，记录初始摘要及修改状态 |
| 仓库资源 | 临时仓库，可复制只读种子 | 新增持久可写分区及排他租约；取消／失败释放，进程退出后由内核回收，不删除外部缓存 |
| 缓存分区 | 无持久命令仓库 | 租户／授权／策略、路由及凭据、环境等共同分区；无统一镜像时再按源码快照隔离 |
| 结果兼容 | inventory schema 1.6 | 保持 1.6；新增独立 scago-maven-analysis/1 编排报告，不修改公共图契约 |

实现和调用方法见 [sca 工作区的 mavenanalysis](C:/ISEC/Deving/worktrees/scago-sca/mavenanalysis/README.md)，目前 main 中没有该目录。processkit 增加
`Invocation.ReplaceEnvironment`，保持旧调用默认继承；真正区分缺失变量和空值，
通过现有进程管理覆盖 Windows 以及 Linux／macOS guardian，不在 scago 中重写进程树管理。
Windows 替换模式显式要求非空 SYSTEMROOT，缺失时启动前报错，避免 Go 自动补入宿主值；
Unix 仍允许空环境。共享 ValidateEnvironment 同时用于命令预检与实际启动。

这属于 Maven 生产调用能力增强；OpenSCA、MurphySec 的解析实现没有迁移到 scago。
npm 锁文件图、alias／peer／workspace 的差异仍按上表保留，未在本轮实现。

## 本轮验收与保留边界

- Windows／Linux 的 mavenanalysis、mavenexec、mavenconfig、internal/mavenlaunch、cmd/scago 相关包测试通过；processkit 的 processrunner 包也在两平台通过。
- Go 1.25.5 的上述 scago 相关包测试通过；相关 go vet 通过。
- Maven 3.9.9／JDK 21 在 Windows 和 Linux 的合成项目冷／热缓存验收通过：冷仓库从本地受控镜像读取 539 次，热仓库离线运行且请求为零，源码／仓库复制字节为零。该结果不是大型项目性能基准。
- 已验证宿主变量不会激活项目 profile、项目参数生效、真实 JVM 的证书库路径、独立尝试保存读回、取消释放、竞争等待、进程退出恢复，以及调用方源码／缓存不被删除。
- B 方案已实施：共享环境预检拒绝 Windows 缺失／空值 SYSTEMROOT 及大小写重复键；装配方法使用系统 API，不读取宿主 PATH／SYSTEMROOT。真实子进程逐项比对完整替换环境；真实 JVM 确认私有 HOME／java.io.tmpdir。Linux 真实 Maven 以 UID 1000 执行，无提权操作。
- Darwin/amd64 的 processrunner 和 mavenanalysis 交叉编译通过，仅代表编译兼容。
- 未执行全仓／race，也未补跑公共真实项目全集。Maven 4、macOS 运行时及多生态整体 SDK 准入仍需单独验收；默认私有源码复制仍为完整复制，借用模式当前要求普通文件快照。
- 持久缓存容量由调用方管理；本轮未实现 overlay／reflink。命令执行可信项目配置与插件，私有目录不构成安全沙箱，网络／租户／容器授权仍由运行平台负责。
- 两仓分支保留供审阅，暂不合并或发布。processkit 正式发布并完成 scago 模块升级、GOWORK=off 验收前，本候选须用本地 Go workspace，不能当作独立正式模块交付。

后续优先补 npm 锁文件依赖图；Maven 的未知扩展、动态输入和不确定目标仍允许合理 partial。
是否接入 TanSpec 等待用户后续改造完成后另行确认。
