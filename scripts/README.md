# 独立迁移验收工具

这些脚本属于开发验收侧，不是 scago 运行依赖，不反向导入旧引擎。

## 冻结旧 CLI

`freeze_baselines.py` 固定本批旧引擎提交，检查工作树干净且没有模块替换，禁用 Go workspace，用只读模块模式构建 CLI。全部成功后才发布新的产物目录，其中包含两个二进制和带摘要的 `manifest.json`；已有目录拒绝覆盖。

从 scago 仓库根目录执行，路径按本机布局替换：

```powershell
python -B scripts/freeze_baselines.py --opensca-root C:/ISEC/Deving/opensca --murphysec-root C:/ISEC/Deving/murphysec --output C:/ISEC/Deving/worktrees/scago-baselines/initial-20261228
python -B -m unittest discover -s scripts -p test_freeze_baselines.py -v
```

正式开发环境中的命令代理按使用者规范添加。产物放在仓库外，不提交二进制；需要重新构建时选择新目录，不覆盖历史基线。若源工作树后续移动到其他提交，应从固定提交建立干净的独立工作树，再传入脚本。

当前记录构建提交、Go 模块文件摘要、平台、工具链、编译参数与二进制摘要。该步骤只建立构建基线，不证明解析结果正确。

## 独立进程回放

`run_scans.py` 校验冻结包提交与二进制摘要，为每个引擎复制同一输入到独立目录，使用独立 HOME、空本地 Maven 仓库及缓存，关闭构建。默认只采集离线输入；显式同时提供公共仓库和目标环境时，启用仓库响应记录。offline 和镜像设置是引擎参数约束，没有提供操作系统级网络沙箱。

```powershell
go build -o C:/ISEC/Deving/worktrees/scago-baselines/scago-candidate.exe ./cmd/scago
python -B scripts/run_scans.py --baseline-bundle C:/ISEC/Deving/worktrees/scago-baselines/initial-20261228 --source testdata/maven_direct --output C:/ISEC/Deving/worktrees/scago-baselines/capture-new --candidate C:/ISEC/Deving/worktrees/scago-baselines/scago-candidate.exe
python -B -m unittest discover -s scripts -p "test_*.py" -v
```

输出目录必须是源码目录之外的新目录。保存输入清单及摘要、每个进程的命令/退出码/二进制摘要/执行状态、原始清单和日志，以及原始与复制源码是否变化。离线 `report.json` 保持 schema_version 2，在线使用 3，增加原公共仓库、目标环境和元数据 manifest 摘要，不计算跨引擎等价性。缺失产物、超时、日志超限、退出码与产物状态不匹配或摘要变化均判为无效执行，不作为空依赖成功。默认进程超时 60 秒、日志 8 MiB；源码单文件 64 MiB、总计 512 MiB、最多 50000 文件，拒绝链接和 junction，排除 `.git`。

在线示例（environment.json 显式写入 `{"jdk":"17","os":{"name":"Linux","arch":"amd64"}}`）：

```powershell
python -B scripts/run_scans.py --baseline-bundle C:/ISEC/Deving/worktrees/scago-baselines/initial-20261228 --source C:/ISEC/Deving/scago-acceptance-20261228/guava --output C:/ISEC/Deving/scago-acceptance-20261228/capture-new --candidate C:/ISEC/Deving/scago-acceptance-20261228/scago-maven-verified.exe --repository https://maven.aliyun.com/repository/central --maven-environment C:/ISEC/Deving/scago-acceptance-20261228/environment.json --timeout 600
```

`maven_capture.py` 在本机临时端口转发到显式匿名 HTTP(S) 公共仓库，三引擎使用同一目标环境和镜像地址。每个资源首次接受的 200/404/410 状态、实际响应字节和 SHA-256 固定在本次采集目录，后续引擎得到相同正文；瞬时失败、正文不完整和超限不冻结，保留请求尝试。单资源 64 MiB、请求 30 秒。资源文件用摘要命名，不以远程路径拼接磁盘路径。每个项目单独建快照，不复用使用者本地 Maven 仓库，不把未请求资源声称为完整仓库快照。此记录器只属于验收工具，不是 scago 的本地仓库实现；不运行项目、Maven 或扩展。

记录器同时支持 `GET` 和 `HEAD`，共用已接受的状态、正文摘要与响应头；`HEAD` 返回正文长度但不发送正文。Maven 检查其他仓库 ID 缓存工件时会使用 `HEAD`，不能将记录器自身的 501 当成仓库缺失。客户端取消或 Windows 中止连接不撤销已接受的记录；真正的上游读取失败仍保留失败并允许重试。回归命令为 `python -B -m unittest discover -s scripts -p test_maven_capture.py`。

未传 `--candidate` 时 mode 为 `baseline_capture`，只采集两旧引擎；传入后为 `candidate_capture`，同时采集候选产物。脚本退出 0 表示采集有效，2 表示执行、输入或快照校验失败。每个扫描器自己的退出码仍原样保存：1 可以是有效部分结果，3 可以是有效空结果。三方状态不同也不自动判定解析错误。

回放不修改原始字段、路径、ID、诊断或来源证据，不生成自动差异结论。验收时结合原始产物、源码调用链和人工确定的预期，分析版本、实例、声明、决策及诊断。组件数量或退出状态一致不能代替正确性验证。

每个引擎按自身固定契约校验：冻结 OpenSCA/MurphySec 输出 schema 1.0，当前 scago 候选输出 schema 1.6。记录 `inventory_schema_version`，不改写旧产物版本，不用新读取器猜测旧结果；错误或不匹配版本判为无效采集。脚本回归覆盖三引擎与 1.0/1.1/1.2/1.3/1.4/1.5/1.6/未知版本的组合，继续保留新采集的原始产物。升级 1.3 本轮按明确选择保留历史原始产物；历史清理只发生在此前 1.2 阶段，见实施记录。本轮不改写或删除旧二进制、结果、源码和仓库响应。

首批 Maven 直接声明及空项目回放保留了原始证据。后续四个固定公共完整源码项目已完成三引擎在线采集，保留目录为 `C:/ISEC/Deving/scago-acceptance-20261228/engines-<项目>-maven-verified`。实际身份核对、构建专用 profile、辅助项目根边界及共享后代关系差异见 `implementation-notes.md`。这不代表整个 Maven 生态、所有声明证据或平台接入已经验收完成。

初始基线为 OpenSCA `9700b232afe41ad22131ae6df6fc81069d66d0b6`、MurphySec `beabd55cf62d2e55bbcd67b021bc7ce775e7dbd1`。基线变更应作为显式审查的修改保留历史，不自动跟随最新分支。

新增 Gson、Jackson Databind、Commons Collections 的最终采集位于 `C:/ISEC/Deving/scago-acceptance-20261228/engines-<项目>-maven-aliases-final`，使用上述原冻结旧 CLI 和最终候选 `scago-maven-aliases-final.exe`。三项目共九次进程执行均有效，源目录保持不变；前期 `maven-aliases` 采集也保留，不覆盖历史。身份、版本、图表达和 partial 差异的人工结论及摘要见实施记录。

OS 会话转换阶段的历史采集为 `engines-<项目>-os-session-final`，候选 `scago-os-session-final.exe`；schema 1.2 的先前采集继续保留，不能把历史候选状态当作当前结论。三项目九次独立执行均有效，Gson/Jackson/Collections 的 scago 均为 complete；外部组件身份及覆盖差异见实施记录。原生 Maven 合成验证位于 `native-oracle-3.9.9/os-session/verified-final`，独立保存 Maven tree、scago Result、命令和日志，不运行真实项目构建，不生成自动差异结论。


schema 1.3/v7 最新采集使用 scago-maven-schema13-v7.exe，目录 engines-{netty-tcnative,spring-cloud-openfeign}-schema13-v7-{known,os-unknown}。known 为三方共有的 JDK17/Linux/amd64；os-unknown 只提供 JDK17。采集契约要求显式 JDK，且只允许冻结引擎已支持的共有字段，不能把新增 JVM/Linux 字段传给旧读取器冒充对齐。全未知 {} 被采集前校验拒绝，未生成有效三方产物；九项目全未知及新增类型事实另由候选 CLI 验收，不放宽既有采集合同。四次采集共十二个独立执行均有效，原始结果与身份/诊断差异见 implementation-notes。

## 源码工作区 SDK 契约联验

`test_sdk_consumers.py` 使用临时 Go workspace 组合三个显式检出的源码模块，校验 module 身份并选择最高 Go 指令。仅运行共享契约及两个 SDK/输出调用链的相关包测试与 vet，使用 readonly 模块模式；不写入仓库 go.work、不改 go.mod/go.sum、不发布版本、不计算引擎等价性。源分支需要包含本轮 InventoryResult 及图适配，不能传入冻结旧 CLI 的源码冒充新契约。此联验与历史冻结基线采集分开。

```powershell
python -B scripts/test_sdk_consumers.py --opensca-root C:/ISEC/Deving/worktrees/opensca-sdk-contract --murphysec-root C:/ISEC/Deving/worktrees/murphysec-sdk-contract
python -B -m unittest discover -s scripts -p test_sdk_consumers_test.py -v
```

临时workspace用于源码契约联验，与正式依赖固定分开；v0.1.10对应schema1.6及Go1.25.5要求，消费者更新版本须独立验收，不能把本地replace或不存在的版本提交到模块文件。TanSpec平台持久化、漏洞查询和整体分析SDK接入仍属后续任务。

## 公共项目的可保留验收证据

原九项目18组由cmd/scago/TestPublicTargetEnvironmentProjects执行，Commons Text／Maven Resolver的4组由TestPublicCompletionProjects执行，合计11项目22组。当前默认读取仓库内[testdata/maven_projects依赖输入](../testdata/maven_projects/README.md)，显式设置SCAGO_PUBLIC_MAVEN_REPO才开启公网测试；无需原机器路径或完整上游源码。SCAGO_PUBLIC_MAVEN_SOURCES仅用于原九项目可选完整干净检出覆盖，SCAGO_PUBLIC_MAVEN_COMPLETION_SOURCES单独覆盖两补充项目。每日回归核验样本摘要，并使用真实JUnit输入和受控仓库验证迁移后的CLI。样本不携带公共响应快照。

可选 SCAGO_PUBLIC_MAVEN_EVIDENCE 指定证据根目录；必须位于各项目输入之外。每个项目/目标创建独立且尚不存在的目录，保存 environment.json、execution.json（命令、退出码、日志、来源提交）、result.json及八种审计视图／标准导出。没有该变量时沿用测试临时目录，不增加产品 CLI 配置或默认额外输出。不覆盖旧目录；复跑使用新的证据根目录。

本轮证据位于 C:/ISEC/Deving/scago-acceptance-20261228/status-contract-20261229；public/ 保留九项目两目标的完整 JSON/标准投影，engines-{gson,spring-cloud-openfeign,netty-tcnative}-{explicit,os-unknown} 保留冻结旧 CLI 与新候选的六次独立采集。共有目标只使用冻结引擎支持的 JDK17 和 OS 字段，全未知 {} 与新类型事实仍仅在候选矩阵中验证。实际差异和验收边界见 implementation-notes。

## Maven v9 探索与资源验收

当前最终候选为外部 maven-resources-20261229/reuse-validation-v9/scago-maven-v9.exe（schema 1.4）。reuse-validation-v9 保存两项目六种配置、优化前后各两轮共 24 次独立 CLI 结果、源码/二进制摘要和 390 份冻结响应；只剔除生成时间核查本引擎结果稳定性，没有新增跨引擎比较器。metadata-control-v9 与 evidence-reuse-profile-v9 分别保存四组采样，alloc_space 是累计分配，不能当作峰值内存。

public-final-v9 保存九项目 18 组、既有公共单入口/目录/扩展项目和 Ant 的最终日志及 Result/标准导出。frozen-engines-final-v9 保存 Gson、Netty、OpenFeign ×明确 JDK17/Linux/amd64或仅 JDK17六次独立采集、共18次有效执行；旧引擎仍使用 initial-20261228 的不可变二进制和 schema 1.0，候选为1.4。未知 OS 不等于完全未知环境，未给冻结引擎传入它们不支持的新目标字段。每份 report、metadata manifest 和原始结果保留，人工差异及接受边界见 implementation-notes。本轮没有覆盖或删除任何历史产物。

## 跨平台 Maven 启动验收

CI的contracts作业覆盖Go1.25.5／stable × Windows／Linux，使用实际选中工具链，不自动升级。仅运行Maven与共享契约的十个相关包以及验收脚本测试，包并发2；没有全仓／race。真实Maven作业需手动开启workflow_dispatch.native_maven，只运行已审查的合成项目。

修改工作流后，提交前执行`go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.7 -shellcheck= -pyflakes= .github/workflows/ci.yml`，校验Actions表达式上下文和作业语义；普通YAML解析不能代替此检查。CI的Linux最低Go作业复用同一命令。外部shellcheck／pyflakes不属于此语义检查范围。

新增默认关闭的workflow_dispatch.public_maven：Windows／Linux、Go1.25.5，运行项目内11项目22组环境及原语义／workspace用例，只做静态解析。public_maven_repository显式选择匿名公共仓库，默认Central；需要镜像时可填写https://maven.aliyun.com/repository/central/。作业以实际退出码判定成败，保留结果与失败日志14天，不将限流或partial当作通过，也不冻结响应。此作业不启动Maven；本地验收通过不代表远端作业已执行。

prepare_maven.py --output <新目录> 下载并核验固定 Maven3.9.9，拒绝已有目录；发行包地址、SHA512 和下载／解压边界统一归该脚本所有。它只用于开发与 CI，不给 SDK 增加运行时依赖，也不会自动安装系统 Maven 或执行 Wrapper。验收使用：

    python -B scripts/prepare_maven.py --output /absolute/task/tools
    export SCAGO_MAVEN_LAUNCH_HOME=/absolute/task/tools/apache-maven-3.9.9
    export SCAGO_MAVEN_LAUNCH_JAVA=/absolute/jdk/bin/java
    go test -p=2 -mod=readonly ./internal/mavenlaunch ./mavenexec ./cmd/scago -run '^(TestWindowsJavaArgumentsIntegration|TestStandardMavenProjectConfigurationIntegration|TestStandardMavenCLIStartupIntegration)$' -v -count=1 -timeout=10m

Windows 使用对应绝对路径及 java.exe。测试包含项目配置、工具回退、含空格路径、属性透传和配置优先级；首次运行会从 Central 下载固定检查插件，后续 SDK 子场景在本次私有仓库离线重放。

重复验收可显式设置 `SCAGO_MAVEN_LAUNCH_REPOSITORY` 为已完整采集的检查插件仓库；SDK 复制该只读种子并加入合成依赖，SDK 与 CLI 均离线运行。原生测试同时验证开发路径先出现的共享依赖、运行时路径恢复及冲突淘汰版本隔离；可用 `SCAGO_MAVEN_COMMAND_ORACLE_OUTPUT` 保留逐次命令和原始双树。不设置仓库时仍按首次在线验收执行，不自动读取本机 Maven 仓库。

TestPublicCommandProjects 通过SCAGO_PUBLIC_MAVEN_COMMAND=1显式选择后，读取项目内固定JUnit、Commons Lang、HttpCore、Jackson Databind、Commons Collections、OpenFeign和Commons Text依赖输入，共七项目九组。Commons Text包含JDK自动激活／显式激活／关闭profile，OpenFeign包含BOM及原生classifier。每组以实际Maven报告的JDK／OS和相同任务settings／profile独立执行静态CLI，断言选中版本、关键路径及审计往返，不新增比较器。SCAGO_PUBLIC_MAVEN_COMMAND_SOURCES可覆盖为原固定完整干净检出，SCAGO_MAVEN_COMMAND_ORACLE_*工具／仓库配置继续有效；建议测试timeout=45m。共有环境 JSON 只接受目标 name／arch／version，不接受独立 family 字段，避免候选读取失败后仍将采集视为对齐。

本轮复杂原生验收证据位于 C:/ISEC/Deving/scago-acceptance-20261230/maven-native-matrix-sdwmsf5l；既有maven-closeout-gj2d8atr等历史产物继续保留。实际命令、失败原因与验收范围见 implementation-notes.md 最新记录。主机工具版本及显式命令环境不能等同于静态未知目标假设。

`workflow_dispatch.public_native_maven`默认关闭，独立于既有合成原生命令及公共静态作业。主动开启后使用Go1.25.5、Maven3.9.9、Temurin21，在Windows／Linux执行上述七项目九场景及各自同目标静态解析。`public_maven_repository`同时供公共静态／原生作业选择匿名路由；原生作业通过XML编码生成显式mirrorOf=*的任务settings，使用私有任务仓库，不发现本机配置。检查失败保留真实退出码，始终上传两模式完整结果、范围视图、标准导出及日志14天；不上传仓库缓存，不运行SDK全工作区捕获。作业配置的本地验证不能代替远端Actions实跑，实际交付边界见实施记录。

## 当前正式引擎的独立 Maven 采集

历史冻结基线继续使用其原始 schema1.0，不被当前发布引擎替换。新增 `capture_current_engines.py` 单独采集当前 OpenSCA v3.1.32、MurphySec v3.22.27 与 scago，要求三者输出当前 schema1.6。此入口复用 `run_scans.run_target` 的进程隔离、日志限制、摘要及产物校验，不新增解析器或比较器。

先构建 scago CLI，并准备已审查的正式引擎二进制及共有环境文件，例如 `{"jdk":"17","os":{"name":"Linux","arch":"amd64"}}`。执行：

```powershell
go build -o C:\tools\scago.exe ./cmd/scago
python -B scripts/capture_current_engines.py --opensca C:\tools\opensca-cli.exe --murphysec C:\tools\murphysec.exe --scago C:\tools\scago.exe --environment C:\acceptance\target.json --repository https://repo.maven.apache.org/maven2/ --output C:\acceptance\current-new-run
```

默认选择 JUnit、HttpCore、OpenFeign；可重复 `--project <manifest名称>` 选择项目。输入直接读取仓库内 `testdata/maven_projects`，校验原始依赖文件及来源提交，不获取完整源码。三引擎各用独立副本、HOME 和缓存，禁用 Maven 构建，共用显式目标与匿名实时仓库，不冻结 HTTP 响应。OpenSCA 由 `.inventory.json` 输出后缀选择公共格式，没有 `-format` 参数。更新正式引擎时须显式选择对应版本，不能把历史基线重新标成新版。

输出目录须位于仓库外且尚不存在；保留版本、二进制摘要、来源摘要、退出码、原始清单和进程日志。`captured` 只表示采集有效；合法 partial 原样保留，不能视为解析等价。人工核查组件身份、版本、实例角色、路径及覆盖原因，再复用既有 `TestPublicTargetEnvironmentProjects`、`TestPublicCommandProjects` 验证明确预期和保存读回。当前采集没有统一上游响应快照，不能声称不同执行看到的公网字节完全相同。
