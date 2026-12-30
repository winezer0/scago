# Maven 依赖解析回归样本

本目录只保存九个固定公共项目的依赖分析输入：41份POM、必要的`.mvn`配置和Wrapper文件，以及原项目的许可证／NOTICE。共66份上游文件；不包含业务源码、完整Git检出、公共仓库响应或分析输出。第三方文件继续适用各自原许可证。

`manifest.json`记录来源仓库、完整提交和每个文件的原始SHA256。保留原目录层级及文件字节，Git属性禁止换行转换；修改样本时须说明来源并同步摘要，不能只为通过测试调整预期。配置中的上游地址和原项目坐标保持原义，不放入组织私有标记、凭据或主机路径。

| 目录 | 版本 | 重点 |
| --- | --- | --- |
| junit4 | 4.13.2 | 版本变量、compile／test路径、Takari Wrapper |
| commons-lang | 3.14.0 | 父POM管理、间接依赖、开发范围 |
| httpcore | 5.2.4 | 五模块、optional、同深度版本仲裁 |
| guava | 33.2.1-jre | Android／JRE独立入口、bundle、源码与发布组件角色 |
| gson | 2.11.0 | 七模块、OS扩展、条件版本和传递路径 |
| jackson-databind | 2.17.2 | 父属性、BOM、直接版本优先 |
| commons-collections | 4.4 | 测试依赖、空生产范围 |
| netty-tcnative | 2.0.65.Final | OS扩展、classifier、可选依赖、源码模块消费 |
| spring-cloud-openfeign | 4.1.2 | BOM链、复杂传递图、条件和工具范围 |

## 日常离线回归

在scago仓库根目录运行，要求Go1.25.5及已准备好的Go模块依赖；不需要Git检出上游项目、安装Maven或访问Maven公共仓库：

```sh
go test -mod=readonly ./cmd/scago -run '^(TestPublicDependency.*|TestDependencyFixtureCLIRelocation)$' -count=1 -timeout=120s
```

这些测试默认随CLI包回归运行：核验九项目输入摘要，拒绝文件缺失、篡改和额外文件；复制到新路径后验证仍可读取。实际CLI另使用本目录的JUnit POM及Wrapper和小型受控HTTP仓库，验证组件、版本、八种审计视图、保存读回与标准导出。受控仓库的语义样本保存在测试代码中，不是公共响应快照。

## 公共仓库回归

在仓库根目录显式设置仓库后即可运行；默认读取本目录，不需要任何原验收机器路径。以下为PowerShell示例：

```powershell
$env:SCAGO_PUBLIC_MAVEN_SOURCES=""
$env:SCAGO_PUBLIC_MAVEN_REPO="https://maven.aliyun.com/repository/central/"
go test -p=2 -mod=readonly ./cmd/scago -run '^TestPublicTargetEnvironmentProjects$' -v -count=1 -timeout=30m
go test -p=2 -mod=readonly ./cmd/scago -run '^(TestPublicSourceProjects|TestPublicWorkspaceProjects|TestPublicAdditionalProjects)$' -v -count=1 -timeout=30m
```

第一条执行九项目×明确／全未知共十八组，第二条保留单POM、目录入口及关键语义断言。源码来源与测试前后的文件摘要都校验。设置`SCAGO_PUBLIC_MAVEN_SOURCES`仍可选择原固定提交的完整干净检出；它是可选覆盖，不是项目样本的前置条件。

公共测试直接读取当时的仓库响应；网络不可用、限流和动态版本变化会使测试失败，不会自动跳过或改写预期。它们不承诺历史响应字节复现。`SCAGO_PUBLIC_MAVEN_EVIDENCE`可显式指定项目目录之外的新输出目录；未设置时，结果在测试临时目录中自动清理。

## 可选原生命令

真实Maven执行仍须单独开启，且需要实际Maven／JDK和可用仓库。项目扩展或检查插件可能执行代码；普通测试不会自动启动。

```powershell
$env:SCAGO_PUBLIC_MAVEN_COMMAND_SOURCES=""
$env:SCAGO_PUBLIC_MAVEN_COMMAND="1"
go test -mod=readonly ./cmd/scago -run '^TestPublicCommandProjects$' -v -count=1 -timeout=30m
```

默认复用本目录JUnit、Commons Lang、HttpCore输入，Maven／Java沿用已有环境发现逻辑。需要固定工具、仓库或保留结果时，沿用`SCAGO_MAVEN_COMMAND_ORACLE_*`及`SCAGO_PUBLIC_MAVEN_COMMAND_SETTINGS`显式配置，见[验收脚本说明](../../scripts/README.md#跨平台-maven-启动验收)。这些裁剪样本用于依赖检查，不用于业务源码构建；依赖源码内容或动态生成步骤的场景需单独验收。
