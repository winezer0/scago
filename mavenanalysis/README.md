# Maven 分析编排（sca 分支候选）

`mavenanalysis` 统一 SDK／CLI 的模式选择、配置装配和尝试记录；静态语义仍在
`maven`，命令观察仍在 `mavenexec`。本轮不接入 TanSpec，不修改旧引擎。

## 本地依赖与入口

本分支依赖 processkit `sca` 分支新增的 `Invocation.ReplaceEnvironment`，
尚未发布。`go.mod` 保留现有正式版本，不添加 `replace`。将两个独立工作区
放在相邻目录 `scago-sca`／`processkit-sca`，在前者执行
`go work init . ../processkit-sca`；也可将根目录的 `go.work.sca.example`
复制为 `go.work`。本地 workspace 文件不提交。processkit 正式发布、更新模块
依赖并完成 `GOWORK=off` 验收之前，本分支不能单独发布。

`Analyze(ctx, sources, config, options)` 用 `mavenconfig.Prepare` 装配并关闭资源。
`Options.Resolve` 此时须为零，领域参数放入 `config.Resolve`。
已持有配置 Session 的调用方使用 `Resolve(ctx, sources, options)`，并自行保持
Session 打开。`Command.Resolve` 始终须为零，避免重复提供领域选项。

```go
environment, err := mavenexec.PrepareEnvironment(mavenexec.EnvironmentOptions{
    PathDirectories: approvedDirectories, // 平台批准的绝对工具／系统目录
})
if err != nil {
    return err
}

report, err := mavenanalysis.Analyze(ctx, snapshot, mavenconfig.Config{
    UserSettings: "/tasks/settings.xml",
    Resolve: maven.ResolveOptions{AllowProjectRepositories: true},
}, mavenanalysis.Options{
    Mode: mavenanalysis.Auto,
    AllowExecution: true,
    Command: mavenexec.Options{
        MavenHome: "/tools/apache-maven-3.9.9",
        JavaExecutable: "/tools/jdk21/bin/java",
        Environment: environment,
        Cache: &mavenexec.RepositoryCache{
            Directory: "/cache/maven",
            Namespace: "tenant-a/authorization-v2/policy-v1",
        },
    },
})
// 检查 err；report.Result 是标准 inventory.Result。
```

## 模式与回退

| 模式 | 行为 |
|---|---|
| `static`（默认） | 不发现／执行 Maven；拒绝命令专用选项 |
| `native` | 要求执行及项目仓库许可；执行检查目标，保留原生 partial |
| `auto` | 在许可、目标约束及工具允许时选择 native，否则选择 static 并记录原因 |

显式 JDK／OS／位数等静态目标事实，或静态专用探索／模型限制，使 auto 选择
static；native 则拒绝，不会忽略目标约束。显式无效工具路径、非法配置、准备失败
和调用方取消返回错误。只有原生命令发生执行失败且没有可用原生图／组件／声明时
才允许静态回退；有任何已知原生事实就保留，不按完整率替换结果。借用源码改变或
无法复核时也不回退。回退优先使用已观察到的 JVM／OS；未知事实继续保持未知。

报告 schema 为 `scago-maven-analysis/1`。`Attempts` 独立保存每次完整结果，
`Result` 是选中结果；不会拼接两种模式的节点、条件或诊断。报告 JSON 读回会校验
版本、模式、状态、图归属和最终范围投影。inventory schema 仍为 `1.6`。

## 配置与运行边界

| 场景 | 配置方式 |
|---|---|
| 服务端 | 显式 settings／工具／进程环境；保持 `DiscoverHost=false`、`InheritEnvironment=false` |
| CI | 同上；可显式借用独占、可丢弃的源码目录并配置持久缓存命名空间 |
| 本地开发 | 可分别开启宿主配置发现和环境继承；两项不会互相隐式开启 |

新的统一入口默认完整替换进程环境；Windows 的 SYSTEMROOT、PATH 等运行
需要的值由调用方明确提供。低层 `mavenexec.Options` 继续兼容原有环境继承，
通过 `IsolatedEnvironment=true` 选择严格模式；其捕获环境在执行前冻结。
宿主 RC、MAVEN_ARGS／MAVEN_OPTS、JVM 注入变量继续受控，不以空值冒充变量缺失。
`JVMOptions` 仅接受显式内存／证书库选项，不能覆盖私有 user.home。
`HomeFiles` 可提供必要的 HOME 文件快照；内容只参与指纹，不公开文件正文。

### 显式基础环境装配

`mavenexec.PrepareEnvironment(EnvironmentOptions)` 由调用方明确调用，分析入口
不会隐式调用。Windows 优先采用选项中的 `SystemRoot`，未指定时调用系统 API，
不读取可被修改的宿主 SYSTEMROOT；返回 SYSTEMROOT／WINDIR／COMSPEC 以及
系统命令目录。`PathDirectories` 只接受批准的绝对现有目录，并排在系统命令目录
之前，不继承宿主 PATH。Unix 没有隐式 PATH 目录，调用方通常提供选定工具的 bin
目录及批准的系统工具目录。该方法不读取 HOME、Maven settings 或启动注入变量，
不创建文件、不修改当前进程环境，也不需要管理员／root 权限。

Windows 的替换环境缺少非空 SYSTEMROOT 时，原生预检和 processkit 启动都会
报配置错误；不会执行命令或转换成执行失败后的静态回退。普通变量的缺失与显式
空值仍有区别。调用方可为返回的独立 map 添加批准的业务变量。

命令工作区始终建立自己的 HOME／USERPROFILE 和 TEMP／TMP／TMPDIR，覆盖输入
中的同名变量，同时设置 JVM 的 `user.home`／`java.io.tmpdir`，并在结束时清理。
工具、外部源码及持久缓存只要求当前用户具有
所需的读／写权限，不写系统目录。CLI 的 JSON 环境文件遵循同一预检规则；可由
服务使用装配方法生成，CLI 本身不会静默补入基础环境。

settings 继续使用现有全局／项目／用户层及显式任务路由的装配规则，不新增第二套
优先级。开启宿主配置发现且未另选配置根时，使用所选 Maven 安装目录发现全局
settings。项目配置不能成为平台授予执行权限的依据。

原生命令保留 `.mvn` 文件，由真实 Maven 解释。统一静态单 POM 入口保守读取最近
`.mvn/maven.config` 中每行一个参数的 `-P`／`-D`，任务显式属性优先；JVM 参数、
其他参数、不可读配置和目录模式的各入口配置尚未建模，报告覆盖缺口。
不会执行这些文件中的命令。直接调用旧 `maven.Resolve` 的行为保持不变。

## 源码、HOME 与仓库所有权

默认继续使用私有源码副本、私有 HOME、临时 settings 和临时可写仓库。
只读 `LocalRepository` 可以作为临时仓库种子；它仍保持调用方所有。

`WorkDirectory` 必须为绝对路径，此时 `sources` 必须为 nil。它表示调用方授权
借用的可写、可丢弃目录，不是只读源目录；当前要求可读普通文件快照，拒绝符号
链接等无法按此方式复核的路径。scago 加排他租约，记录输入摘要及修改情况，
只清理本次带随机标识的树文件，保留项目产生的其他修改，不删除该目录。

持久 `Cache` 不能与只读仓库种子组合。调用方必须正确提供租户／授权／策略
命名空间。有效路由、凭据、环境、属性、HOME 输入及 JVM 选项共同参与分区；
没有统一 `mirrorOf=*` 镜像时，进一步按源码快照隔离，保守避免不同项目复用同名
仓库 ID。统一受管镜像允许同一授权域内跨项目复用。授权变更须更换命名空间。
每个分区使用稳定的私有凭据别名盐，公开指纹不暴露该盐。

排他文件锁由操作系统管理；取消、错误及正常结束释放，进程退出后内核回收。
锁文件保留，不靠删锁文件或猜测 PID 判断失效。其他直接启动的 Maven 必须使用
不同仓库，因为它们不参加 scago 租约。缓存内容遵循 Maven 自身的更新语义，
不是冻结响应。缓存容量／淘汰由调用方管理，本轮不实现容器 overlay／reflink。

`ObserveResources`／报告记录复制文件数与字节数、耗时、配置摘要及源码复核，
不将这些运行指标混入依赖事实。scago 只删除自己创建的临时根，永不删除外部缓存。
命令会执行可信项目配置／插件代码；私有目录只隔离写入，不是安全沙箱。服务端
网络、凭据授权和容器隔离仍由执行平台负责。

## CLI

```sh
scago -path ./project -maven-mode auto -allow-maven-execution \
  -allow-project-repositories -maven-home /tools/maven \
  -java-executable /tools/jdk/bin/java -maven-process-environment ./process-env.json \
  -maven-settings ./settings.xml -maven-cache /cache/maven \
  -maven-cache-namespace tenant-a/auth-v2 -format scago-maven-analysis-json
```

进程环境文件是字符串到字符串的 JSON 对象，必须显式提供所需运行变量。
`-maven-use-source-directory` 仅接受目录输入；`-maven-home-files` 指定 HOME 文件
快照目录；可重复 `-maven-jvm-option`。旧 `-maven-command` 保留原生执行及宿主
环境继承行为，与不一致的 `-maven-mode` 一起使用会报错。旧 inventory／Result／
CycloneDX 输出继续输出选中结果，只有新格式包含完整编排尝试。

## 针对性验收

```sh
go test ./mavenanalysis ./mavenexec ./mavenconfig ./internal/mavenlaunch ./cmd/scago -count=1
```

真实合成验收须显式设置 `SCAGO_MAVEN_LAUNCH_HOME`、`SCAGO_MAVEN_LAUNCH_JAVA` 和
`SCAGO_MAVEN_LAUNCH_REPOSITORY`，后者为包含检查插件闭包的现有仓库快照。
`TestUnifiedNativeProductionResources` 用本地 HTTP 镜像冷启动，然后原仓库离线
热运行，检查配置生效、宿主变量不激活 profile、完整结果读回、零复制及输入未变。
`TestExplicitJVMOptionPaths` 使用真实 JVM 检查带空格／Windows 反斜杠路径。
日常测试不会隐式运行 Maven；实际平台与未验收边界见实施记录。
