# scago

主分支已收口 [npmlock](npmlock/README.md) 的显式 package-lock v1／v2／v3 静态图、
workspace／alias／路径作用域、要求核验分类及共享 Result 输出。
v1缺失根声明及peer／optional元数据保持partial；锁图已合并并推送，未新增tag，不接入TanSpec。
主分支已合并并推送 [无锁清单声明入口](npmmanifest/README.md)（9d2e6f3），复用公共结果契约，
不推断已安装版本。主分支源码输入仍为 package.json 和 package-lock，不通过安装生成
锁文件。安装目录能力已按方案 C 复用到下述源码候选，原实验分支保留；不混称已合并
或已发布能力。pnpm／Yarn 锁仍未支持。新增 npm 验收见
[项目内夹具](testdata/npm_projects/README.md)，不改变下述 Maven 交付边界。

独立候选分支 `sca-npm-source` 新增 [npm 源码项目发现](npmworkspace/README.md)：
在显式快照根内有界发现独立嵌套项目，记录 workspace 归属，复用锁图／安装快照／清单入口。
普通调用方可直接使用 `npmworkspace.Analyze(ctx, directory, npmworkspace.Options{})`，
库托管目录打开和关闭；高级调用方继续提供稳定 FS 给 `Resolve`，来源选择共用原实现。
默认优先 npm 锁；无锁且已有 node_modules 时观察实际安装，否则保留清单声明。
损坏锁保留失败，可读清单另作独立声明入口，不回退到其他锁或安装版本；
不执行安装或 build；[npminstalled](npminstalled/README.md) 仍可显式单独调用。
只有可用锁结果确实包含的成员才避免重复解析；未覆盖成员保留独立清单。
候选未合并或推送，不改变 Maven CLI、公共 schema 或 TanSpec 接入边界。

新增 [Maven 统一编排入口](mavenanalysis/README.md)，支持显式 static/native/auto
策略、完整环境替换及受控源码／仓库复用。依赖正式 processkit v0.3.0，无需本地
workspace 或 replace；本轮合并不新增 scago 发布 tag，**未接入 TanSpec**。
以下已发布能力和历史验收不因此扩大。

为 SCA 扫描引擎提供可复用的 Go 基础能力。提供公共组件清单、身份与来源证据、SBOM 转换和 Maven 远程依赖元数据缓存，供 OpenSCA、MurphySec 和 TanSpec 共用。

## 项目定位

当前版本提供独立 Maven 解析入口：[`maven`](maven/README.md) 的 `Resolve` 和 `cmd/scago` 已接通远程 parent/BOM、有效模型、多模块、传递依赖图及版本仲裁。CLI 默认使用 Maven Central，可通过重复 `-repo` 指定有序仓库。SDK/CLI 通过 `mavenconfig.Prepare` 共用 settings、镜像、凭据、代理和只读本地仓库装配；默认不发现主机配置，不执行 Maven。JUnit、Commons Lang、HttpCore 5模块及Guava 6模块的固定项目依赖输入验收均为complete。Guava 使用经过精确 POM/JAR 摘要验证的 bundle→JAR 语义适配，保留原始声明和验证证据；未知版本、自定义插件依赖及其他未知扩展仍报告部分覆盖。纯声明入口 `Scan` 仍保留。`versionaudit` 的审计候选不等同于实际解析版本。

当前支持任务显式传入 JVM 位数和 Linux 发行版事实；未提供保持未知，不读取扫描主机。Maven Wrapper 作为 build_tool 实例纳入统一依赖图及默认漏洞候选，只有显式 -exclude-tools 才排除。可从随源码提供的 JAR 自述坐标或明确下载声明取得版本，证据不足时保留未知工具及 partial；不下载或执行 Wrapper，也不声称解析其全部传递闭包。详见 [Maven 规则](maven/README.md)。

独立迁移验收使用冻结旧 CLI、候选 CLI 和 [`scripts`](scripts/README.md) 的进程隔离回放，保留各方原始结果、日志和执行状态。旧引擎继续使用原实现；候选能力通过明确预期的功能测试独立验证，差异结合原始产物和源码人工分析。回放成功只表示产物采集有效，不表示解析正确或新旧等价。当前优先增强 Maven；TanSpec 现阶段仅复用公共数据结构，依赖解析由原生分析器完成。未来独立分析 SDK 须在多生态成熟度达标后另行验收，Maven 完成不能代替整体准入。

以下三引擎历史记录使用新增工具清单前的 POM 范围；当前静态样本为十一项目两环境，原生样本为七项目九场景及同目标静态解析。实际版本、平台和完整结果见实施记录，不将不同阶段产物混为同一验收。

上述四个真实项目已完成同一目标环境、同一公共仓库响应快照下的三引擎独立采集及人工身份核对。JUnit、Commons Lang、HttpCore 的外部组件身份一致；Guava 与 MurphySec 的 104 项身份一致，OpenSCA 的 102 项差异来自辅助 POM 被识别为项目根。profile 覆盖状态和共享图表达差异见 [实施记录](implementation-notes.md)。这些结果不代表整个 Maven 生态或所有逐声明证据已经等价。

新增 Gson 2.11.0、Jackson Databind 2.17.2、Commons Collections 4.4 的固定源码三引擎采集，人工核对外部组件 PURL 和版本分别为 58、29、5 项一致，scago 均为 complete。支持经实际 POM/JAR 验证的 bundle 5.1.9 和 os-maven-plugin 1.7.1 会话依赖转换；特定 SCM、gitsite Wagon 和 Nexus staging 实现经确认不改变组件图。Gson 的 OS 变量只用于 protoc 构建工具，实际组件图没有相关未解字段，原 16 条泛化扩展缺口已消除；缺失目标事实的实际依赖仍报告 partial。条件声明与默认 profile 抑制继续保留，详见 [Maven 验收](maven/README.md)。

`scago` 是独立 Go 库，不依赖 TanSpec 的业务代码、数据库或运行中的服务。`inventory/` 定义清单契约，`sbom/` 负责标准格式转换；两包使用 packageurl-go 归一化身份。`dependencycache/` 仍只依赖 Go 标准库。扫描器将库编译进自己的 CLI 或 SDK，可以独立运行。

公共清单同时承接 scago 与外部原生引擎的 SDK 结果：Document 保存事实，Result 保存状态和诊断；未声明的覆盖保持未知，Maven 上下文可选。外部 SDK 通过 NewResult 发布，各引擎负责原生映射，共享核心不导入引擎。公共清单的接口、证据边界和示例见 [inventory 契约](inventory/README.md)。v0.1.12 提供 schema1.6、Maven 能力及完整结果的来源重绑定；该版本要求 Go1.25.5，拒绝旧内部JSON，不因补丁版本号而承诺旧契约兼容。整体多生态分析SDK接入继续暂缓。

当前结果契约新增统一归一化、状态与引用归属校验、显式审计范围投影及 JSON 保存读回。独立 CLI 的 `-format scago-json` 输出包含状态和诊断的完整 `inventory.Result`；默认 `scago-inventory-json` 继续输出 Document。Maven 的声明解析、单入口解析与目录解析使用同一结果发布逻辑；该契约交付不代表完整 Maven 替代验收已经完成。

Maven CLI 指定项目目录时默认发现全部 POM，各独立入口分别建立 reactor 和依赖图；直接指定 POM 文件时仅解析该入口。未激活 profile 声明的模块保留归属，不能因发现文件而自行成为独立入口。内部 JSON 的 `analysis` 记录发现范围、各入口状态及 POM 的 active/conditional/inactive/unexplored 选择事实，信息级诊断可查看未选中路径、目标条件和声明来源；确定未激活的坏 POM 不降低覆盖，尚未完成探索不能冒充未激活。固定 Guava 仓库模式已验证 5 个入口、14 个源模块完整解析，组件数量变化须结合源项目和被依赖实例角色解释。

Maven 消费依赖时支持 `distributionManagement/relocation`：先确定迁移后的组件身份，再进行版本仲裁和传递解析，保留逐步替换证据。模块诊断可解释显式禁用、条件不匹配、默认 profile 抑制和上级未选中；依赖/BOM 获取失败与模块选择完整性分别记录。规则与边界见 [Maven 文档](maven/README.md)。

重定位链的别名共同参与模块内冲突仲裁，重选版本后核验新描述文件及闭包；获胜声明决定路径排除，第一条直接声明决定直接 scope。互斥硬范围保留未知版本和诊断，不发布任意旧版本的后代。原生 Maven 合成用例、继承/BOM/profile/多模块交叉场景及外部 SDK 调用已加入针对性验收。

内部清单/结果 JSON 当前使用 schema `1.6`：在独立图归属、实例直接性与解析上下文基础上，保留类型化 JVM/Linux 目标事实和实例用途，并记录有效探索和累计元数据限制。1.6 同时标记按实例角色保留审计候选的语义保证：同身份的项目根不排除范围内消费实例。拒绝读取或重新发布 1.0/1.1/1.2/1.3/1.4/1.5，不提供自动转换；按本轮选择保留历史原始产物，需要当前契约时重新分析。`inventory.DeclarationResolutions` 返回核验后的最终组件身份和版本；SDK/CLI 消费方应固定包含该契约的版本，详见 [公共清单契约](inventory/README.md)。

Maven 以必要覆盖优先。探索上限可由 SDK/CLI 配置；整次分析默认允许累计读取 1 GiB、保留原始输入逻辑字节 512 MiB，作为异常保护，不代表进程内存上限。失败读取和重试计入读取量，已接受的原始资源按来源在任务内冻结，复用不重复计量；各条件分支独立构建有效模型。达到限制时保留已确认组件、版本、条件及路径，明确报告 partial；入口尚无有效事实时仍遵守原有失败/退出语义。已有模型、深度和图记录限制继续有效。参数与边界见 [Maven 说明](maven/README.md)。

缓存库负责存储、有效期、完整性校验、并发下载协调和容量淘汰。`mavenrepo` 提供显式仓库路由和受限 HTTP 获取，`maven` 负责描述文件获取语义与覆盖诊断；`mavenconfig` 提供显式 settings 代理装配；自定义传输、缓存及网络授权仍由调用方负责。旧扫描引擎仍使用其原有业务实现，尚未切换至新增 Maven SDK。

## 缓存策略

| 内容 | 有效期 |
|---|---:|
| 成功下载的 release POM | 30 天 |
| 成功下载的 SNAPSHOT POM、版本元数据 | 1 小时 |
| release POM 的 HTTP 404 | 12 小时 |
| SNAPSHOT POM、版本元数据的 HTTP 404 | 5 分钟 |

强制刷新可绕过缓存有效期；已有 ETag 或 Last-Modified 时可以条件请求。认证、连接、TLS、超时及其他 HTTP 错误不持久化；刷新失败不会返回过期的成功内容。

缓存保存依赖元数据。每次扫描仍执行正常解析和漏洞审计。新发布内容可能在有效期内暂未被发现，需要立即识别时使用强制刷新。

## Go 使用方式

要求 Go 1.25.5 或以上；命令模式复用 processkit v0.2.4，最低版本要求同样影响仅导入静态功能的 SDK 使用方。在仓库源码同步后，可通过提交对应的 Go 伪版本或后续版本标签固定依赖；当前不承诺已有 `v0.1.0` 标签。

```sh
go get github.com/winezer0/scago@<已发布的版本或提交伪版本>
```

```go
import (
    "net/http"

    "github.com/winezer0/scago/dependencycache"
)

client := dependencycache.New(&http.Client{}, dependencycache.Config{
    Directory: "/var/cache/sca/maven",
})
// 使用带超时或截止时间的 request；读取后关闭 response.Body。
response, err := client.Do(request)
```

上面的调用片段展示依赖装配；调用方负责处理错误、响应体及请求截止时间。空缓存目录表示关闭持久化。

Maven SDK 与 CLI 使用同一配置装配入口。以下函数接收调用方提供的项目快照；默认使用公共 Central，不读取主机 settings、本地仓库或代理变量：

```go
import (
    "context"
    "errors"
    "io/fs"

    "github.com/winezer0/scago/inventory"
    "github.com/winezer0/scago/maven"
    "github.com/winezer0/scago/mavenconfig"
)

func resolveMaven(ctx context.Context, sources fs.FS, settingsPath string) (result inventory.Result, err error) {
    session, err := mavenconfig.Prepare(ctx, mavenconfig.Config{
        UserSettings: settingsPath, // 留空不读取；凭据不进入公开结果。
        Resolve: maven.ResolveOptions{Workspace: true},
    })
    if err != nil {
        return result, err
    }
    defer func() { err = errors.Join(err, session.Close()) }()
    return maven.Resolve(ctx, sources, session.Options)
}
```

`mavenconfig` 管理自己打开的资源；调用方传入的 FS、Fetch 和客户端保持调用方所有权。显式本地目录通过 `Config.LocalRepository` 提供；内存或自定义 FS 通过 `Resolve.Repository.LocalRepository` 提供，两种显式来源不能同时设置。`DiscoverHost: true` 才开启主机配置发现。低层 `maven.Resolve` 仍不添加默认端点。

显式命令模式使用 `mavenexec.Resolve(ctx, sources, mavenexec.Options{Resolve: session.Options, MavenHome: absoluteMavenHome, JavaExecutable: absoluteJava})`。调用方需将 `session.Options.AllowProjectRepositories` 设为 true，接受原生 Maven 的项目仓库语义。执行固定 help-plugin 3.5.1 与 dependency-plugin 3.9.0 检查目标，不执行构建生命周期；项目核心扩展和插件代码仍可能执行，因此这是明确选择的执行模式。来源 FS 和本地仓库只读，源码、settings 和可写仓库在私有临时目录中装配，返回前清理；进程取消、超时及子进程清理由 processkit 统一负责。两种模式分别返回 `inventory.Result`，不混合图或自动回退。

`MavenHome`、`JavaExecutable` 均可留空：Maven 依次从 `MAVEN_HOME`、`M2_HOME`、PATH 的绝对目录查找；Java 由标准 Maven 使用 `JAVA_HOME`／PATH 选择。显式 `JavaExecutable` 必须指向 JDK 的 `bin/java`（Windows 为 `java.exe`，支持符号链接），据此设置 `JAVA_HOME`；显式无效配置报错，不静默换工具。工具发现与 settings／本地仓库发现分别控制，后者仍默认关闭。

TanSpec、MurphySec 和 OpenSCA 继续按既有边界复用公共数据结构及各自解析能力；scago 的 Maven 分析入口单独验收，整体多生态分析 SDK 的接入另行推进。

命令模式使用实际 Java/JDK/OS，而非模拟静态目标；环境输入只接受显式 profiles/properties，静态目标事实和模型探索限制不能直接传给命令模式。`mavenconfig` 的 Go HTTP 客户端、Fetch/Versions/Local 元数据回调不参与 Maven 的原生网络；命令侧代理、认证、镜像与离线设置来自同一 SettingsDocument，定制元数据应提供 Maven 仓库或 LocalRepository FS。仓库次序遵循原生模型，`-repo` 不隐式屏蔽其 super POM 仓库；需要全量路由时使用显式 mirror。标准 Maven 启动器读取私有源码副本中的 `.mvn/maven.config`、`.mvn/jvm.config`，文件进入源码摘要，不再因文件存在而报告覆盖缺口；源码中的 Wrapper 工具沿用同一观察器保留为审计候选。

命令进程继承实际主机环境并接受 `mavenexec.Options.Environment` 显式覆盖；接受时冻结环境值、清空继承的 Maven/JVM 启动注入变量，仅将其摘要纳入配置指纹，不在公开结果保存环境值。启动时固定私有项目根目录、HOME／USERPROFILE 及 JVM 默认 user.home，禁用主机 Maven RC，并显式指定任务 settings／可写仓库。`resolution.maven.command.executable` 记录选中的 Maven 启动器；命令策略为 `scago-maven-command/v4`，完整结果为 schema 1.6。Windows 使用系统 cmd 调用 mvn.cmd，Unix 直接调用 mvn，生命周期均由 processkit 管理。Windows 命令受标准 cmd 长度与换行限制，不能表达的参数不会被静默截断。调用方应在分析期间保持进程环境稳定。私有源码副本是写入隔离措施，不是项目插件的安全沙箱。

每个命令入口分两次执行检查：先采集有效 POM 与实际选中树，再采集详细路径树。选中树确定组件版本；详细树中的重复实例按模块、版本、有效 scope 和 optional 状态合成依赖图。同一制品变体的冲突入边指向已确认的选中版本，淘汰版本及其子树不成为候选，并保留原生仲裁证据。两次执行共用任务超时及每入口累计树字节限制；不增加默认上限。详细树缺失、失败、超限或无法校验时，保留已确认候选、scope 和直接性，仅保留已证明的直接路径并报告 `partial`，避免范围过滤因不完整路径漏掉运行时组件。

任务装配的 settings、global settings 和私有仓库通过命令行传给 Maven，按原生优先级覆盖项目配置中的冲突选项；需要使用项目 settings 时，通过 `mavenconfig.Config.ProjectSettings` 显式提供。

## CLI 和平台接入

独立 scago CLI 的 Maven 分析示例：

```powershell
go run ./cmd/scago -path C:\projects\example -format scago-json
# 替换默认中央仓库；输出文件必须尚不存在。
go run ./cmd/scago -path C:\projects\example -repo https://maven.aliyun.com/repository/central -exclude-dev -format scago-json -out result.json
# 目录不必包含根 pom.xml；独立项目分别解析。
go run ./cmd/scago -path C:\projects\monorepo -format scago-json -out workspace.json
# 显式使用实际 Maven/JVM；默认静态行为不变。
go run ./cmd/scago -path C:\projects\example -maven-command -maven-home C:\tools\apache-maven-3.9.9 -java-executable C:\tools\jdk21\bin\java.exe -allow-project-repositories -format scago-json
```

目标环境通过 `-maven-environment environment.json` 显式提供；详细参数、测试和限制见 [Maven 说明](maven/README.md)。scago 仅做组件解析，漏洞匹配由 TanSpec 的数据库完成。

完整审计结果采用 `-format scago-json`。`-format cyclonedx-json` 继续提供标准组件和实例依赖图，并附带覆盖状态、范围及候选汇总摘要；CLI 提示完整条件和诊断需保留 Result JSON。第三方提供普通 CycloneDX 时无需增加 scago 属性或额外文件。匹配视图不再隐式删除开发依赖，显式 `-exclude-dev` / `-exclude-tools` / `Result.ForScope` 才缩小审计范围；平台接入须同步明确这项策略，不能把导出过滤当成匹配过滤。详见 [清单契约](inventory/README.md)。

采用本库的 OpenSCA、MurphySec 支持：

```text
--dependency-cache-dir <目录>
--dependency-cache-refresh
--dependency-cache-max-bytes <字节数>
```

配置相同目录可跨进程、跨引擎复用下载。OpenSCA 未指定专用目录时使用原有缓存目录下的 `remote-maven`；MurphySec 通过专用目录参数启用。TanSpec 的四个适配器统一传入目录，可通过 `TANSPEC_DEPENDENCY_CACHE_DIR` 指定，通过 `TANSPEC_DEPENDENCY_CACHE_REFRESH=true` 强制刷新。

## 存储边界

- 按原始请求 URL 和完整显式请求头的摘要隔离条目，覆盖仓库及凭据差异；请求地址和请求凭据不作为条目字段落盘。
- 缓存完整 HTTP 请求链的最终响应，命中时跳过重复重定向。网络请求继续使用调用方的重定向检查；带 Cookie Jar 的客户端不启用持久化。
- 仅缓存符合条件的 GET POM 和 Maven 元数据；排除查询参数、URL 凭据、Range、禁止存储的响应及无效 XML。
- 校验正文摘要，通过临时文件写入和重命名提交；目录锁协调多个进程，等待响应取消。调用方应将请求限制在 30 秒内；遗留锁在两分钟后回收。
- 默认容量为 5 GiB，按最近访问淘汰。清理最多每分钟一次，容量在清理间隔和并发写入期间是软上限。大于 4 MiB 的响应不缓存。
- 磁盘错误回退到正常网络请求。命中、未命中及条件验证结果通过响应头、计数和引擎日志观察。

OpenSCA 旧 Maven 文件缓存已由统一实现替代，旧缓存不读取或迁移。其他生态的缓存不受影响。这里迁移的是缓存实现源码，扫描过程中产生的缓存文件不提交到 Git。

## 验证

```sh
go test -p=2 -mod=readonly ./dependencycache ./internal/mavenlaunch ./inventory ./sbom ./npmsource ./maven ./mavenrepo ./mavenconfig ./mavenexec ./cmd/scago -cover -count=1 -timeout=120s
go vet -mod=readonly ./dependencycache ./internal/mavenlaunch ./inventory ./sbom ./npmsource ./maven ./mavenrepo ./mavenconfig ./mavenexec ./cmd/scago
python -B -m unittest discover -s scripts -p 'test_*.py'
```

测试覆盖持久化复读、有效期边界、404、强制刷新、条件请求、并发锁、认证隔离、重定向、取消、损坏条目和容量淘汰。扫描引擎的 CLI、SDK 及平台集成回归在各消费项目中执行。

CI 在 Windows／Linux 上以 Go1.25.5 和 stable 执行上述定向回归。11项目的POM、必要配置及Wrapper保存在[testdata/maven_projects](testdata/maven_projects/README.md)，每日校验摘要并验证移动路径后的CLI，不依赖原验收机器。公共仓库22组回归可由workflow_dispatch.public_maven显式开启；原生Maven执行单独选择。工具准备及环境参数见[验收脚本](scripts/README.md#跨平台-maven-启动验收)。本地通过不代表远端 Actions 已运行。

结果来源绑定：inventory.Result.WithOrigin(origin) 对完整结果的组件、图实例、声明及两层诊断引用同步重新绑定并校验；不会把未知覆盖变成完整覆盖。本分支未改变 schema 1.6 的 JSON 字段。
