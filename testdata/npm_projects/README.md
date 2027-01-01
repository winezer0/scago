# npm 锁文件图验收输入

`lock-graph` 是项目内手写的合成夹具，不来自第三方受保护源码，也不需要 npm 安装。
固定输入包含根清单、v3 锁表及一个 workspace 清单。测试在内存中改为 v2，并插入只在
旧兼容表存在的条目，核验不会错误合并两套依赖图；源文件不改写。

场景覆盖 a↔b 循环、提升 shared@1、b 下嵌套 shared@2、生产／开发共享 leaf、真实名
real 的 legacyalias 安装名、@scope/pkg、workspace 链接及其开发依赖、缺失 optional／
optional peer，以及根 overrides 观察和非根规则忽略。所有版本与 URL 都是测试数据，
不作为真实项目、registry 响应或完整 npm 生态验收。

源码发现候选 `npmworkspace/TestRepositoryFixture` 直接复用此三文件输入，对照单锁入口
的身份、实例、关系、声明、范围状态与 JSON 回读。独立项目、缺失／坏锁、双重入口归属、
workspace 模式、预算和链接边界使用测试内最小输入，不另复制锁图夹具。真实 v1／v3
目录由 `SCAGO_NPM_PROJECT_ROOT` 显式提供；它们是单项目对照，不宣称真实 monorepo
或安装器验收。详见 [源码发现边界](../../npmworkspace/README.md)。

`npmlock` 的其他边界用例在测试中构造小输入：缺失必需 peer、陈旧／坏清单、冲突 alias、
优先级保留、未知来源版本、坏／长链接、资源限额、取消及显式 FS 读取边界。
完整 Result JSON 回读、确定性、范围投影和 matching 消费实例均由公共入口核验。

持续回归另保存五组手写最小输入：`retention` 固定 a／b／c 三个已知组件与根声明，
检查关系预算不丢失已读事实；`direct-missing` 固定根→a→b→缺失项，检查直接视图同步
移除传递缺失声明和诊断；`direct-range` 固定根直接依赖 a／b，且 b 对 a 的传递要求
不满足，检查共享直接实例不保留传递范围诊断；`shadowed-manifest` 固定相同 optional
选中要求，但清单与锁表的被覆盖普通要求不同，检查原始声明差异仍报告 partial。
`requirement-checks` 固定版本不符、latest 标签、开发要求不符、缺失 optional 及根 override；
核验分类诊断、生产／直接组合范围以及规则观察不能覆盖原始版本不符。

`TestProjectSnapshotFixtures` 在六组夹具上运行同一套 v2／v3 快照验收；外部真实快照
使用 `TestProjectSnapshotAcceptance` 和显式目录环境变量，命令及验收边界见
[npmlock 说明](../../npmlock/README.md#项目快照持续验收)。不依赖历史固定 Temp 路径，
也不把私有项目清单或其原始结果写入这些公共夹具。

`legacy` 保存同一安装布局的手写 v1／v3 锁表和根清单，测试另在内存构造 v2；
包含提升、嵌套双版本、循环及生产／开发共享路径。v1 根声明取自清单，安装身份及
关系与 v2／v3 对齐；v1 缺少完整 peer／optional 元数据仍 partial，不强求状态相同。
删除清单后不制造根边，完整／限额和八范围回读复用同一快照验收器。另有 alias、
作用域包、损坏记录／清单、输入／包限额及显式读取边界测试。此为合成 v1 输入；
用户项目仍为 v3，新增的公开 v1 固定提交验收见下文，不据此宣称 npm 安装器等价。
所有快照的完整／关系限额结果均运行八种范围的 Result JSON 和 CycloneDX 回读。
CycloneDX 断言依赖候选身份及生产者 partial 声明；声明、决策和路径审计仍以完整
Result 为准，不把标准格式回读称为安装器等价或无损保存所有审计字段。

## 公开 v1 固定提交验收，2027-01-01

按用户选择，通过本机 Git 获取公开应用示例
[notes-express-file-upload](https://github.com/ironhack-dev-squad-127/notes-express-file-upload/tree/84cc05d9c6aed0269a5b32804d95af30e9a853d4)
的固定提交 `84cc05d9c6aed0269a5b32804d95af30e9a853d4`（2019-04-18）。
输入为其原有 package-lock v1 和 package.json，未安装依赖、生成新锁或执行项目脚本。
Git blob 为 `6038e74434ef810fe09d284ade005b8b03d96968`，锁文件原始 blob 的
SHA256 为 `fb758d5ce90905129bceaf3312b723c55a1ea18a6ab65d9b487c581dee03abe2`。
Windows 工作副本经过 Git 换行转换，与原始 blob 字节摘要分别核对，未据此改写输入。

可复现获取方式（目录由调用方选择）：

```text
git init <snapshot>
git -C <snapshot> remote add origin https://github.com/ironhack-dev-squad-127/notes-express-file-upload.git
git -C <snapshot> fetch --depth=1 origin 84cc05d9c6aed0269a5b32804d95af30e9a853d4
git -C <snapshot> checkout --detach FETCH_HEAD
```

然后将 `SCAGO_NPM_PROJECT_ROOT` 显式指向该目录，运行前述
`TestProjectSnapshotAcceptance`；测试只读该快照，不自动访问 Git 或网络。
本机输入保留于 `C:/ISEC/Deving/acceptance-artifacts/express-upload-v1-8yek32t_`，
未将第三方项目或其原始清单加入公共夹具。

原始表共 552 个安装位置、809 项 requires，454 个不同包名／版本；逐项保留核对通过。
带清单结果 partial、454 候选／579 实例／835 关系；MaxRelations=1 仍保留全部候选、
安装事实及声明。直接视图 partial、11 候选／11 关系；保留实例仍有 v1 元数据缺口。
原表含 66 项 bundled，结果对应 66 项闭包未知诊断；另有 578 项按展开实例归属的
v1 peer／optional 元数据未知诊断，数量不是原始安装数。

仅以只读 FS 隐藏 package.json 后，结果 partial、454 候选／553 实例／809 关系，
所有非项目实例直接性／作用域未知，没有伪造根边。此时 DirectOnly 保留未知路径候选，
不能按“直接依赖”将其删除。两种入口均覆盖完整／限额、八范围、JSON、CycloneDX
回读及来源重绑定。Windows Go1.25.5／Linux Go1.26.4（UID1000），GOWORK=off，
npmlock 各 147 项测试及子测试通过事件、零失败／跳过，覆盖率94.9%，相关 vet 通过。
另复验原真实 v3，仍510候选／800关系、直接视图complete且33候选／33关系。

## 真实安装目录与 monorepo验收，2027-01-01

均复用已有本机输入，不下载、不安装、不执行项目脚本；原文件不改写，不复制第三方
或私有项目输入到公共夹具。测试只通过显式环境变量读取，命令见[npmworkspace](../../npmworkspace/README.md)。

**真实安装目录**：`C:/ISEC/Deving/tanspec/web`，来源仓库 `winezer0/tanspec`，
Git提交 `319767214572aa4f0ac2edae5c36796df4c46185`；清单和锁文件工作副本干净。
已有安装目录不是Git跟踪内容，不能仅凭该提交重建；另以安装清单及索引字节摘要标识。
根清单SHA256为 `becd6d5bda5a51fafb128822185ff345b7ea0dafd3f82205599b6d26a6708f80`，
根锁为 `4d18131f792e3621ae8f886cd07124e7e03196554d0bbc5320b1369d04f7db71`，
安装器索引为 `573e5dd928f1c04d677a444e64bc9c8da3ee2a63a579f37253193a76d63a9a35`。

独立枚举磁盘实际清单共636个安装位置、602个包名／版本身份，结果792实例、1828关系。
安装索引672条中有42条磁盘缺失，另有6个实际位置未被索引记录。首轮仅按索引建立
期望值，因真实存在但索引未记的docx而误报；最终验收改为独立枚举实际目录，不放宽
解析器。辅助索引的缺项不成为安装节点，未索引的实际身份仍保留，增加最小回归固定
双向漂移检查。结果partial：docx没有可验证的importer路径，直接性保持未知；
`@tailwindcss/oxide-wasm32-wasi`的bundled闭包未建立。可选项缺失和非根override忽略
另有记录，不把信息级数量当作缺失必需依赖。关系限额1仍保留全部636位置及602身份。

**真实monorepo**：`C:/ISEC/Deving/codegraph-ref/codegraph-colbymchenry`，来源仓库
`colbymchenry/codegraph`，固定提交 `aedff9ab7515656b0dc7e21e500f0a28a6c68fe5`；
依赖输入均为该提交的干净工作副本，根清单声明workspace `ui`。
根清单SHA256为 `abe0310b8aa0bf7f0e9b25b7fada31f71341fe138c88f5e80fd5bf553596153a`，
根锁为 `e065d8249dab34685976fc7aa95e91806740060edef907af0aa74a793f016cf2`，
`ui/package.json`为 `c655ebedae57b763f294114bab29ed9c71d6d175af7d1b7d91551faeaf19587f`。
共17份真实依赖文件；根、site、telemetry-dashboard、telemetry-worker四个锁项目独立
保留，ui归属根workspace且由根锁覆盖，不重复变成独立清单入口。另8份仓库自带的
测试夹具清单按源码发现规则保留，不能计为8个真实业务子项目；总入口12个。
结果750个匹配身份、906实例、1598关系，partial仅对应锁表中workspace链接
`node_modules/@colbymchenry/codegraph-ui`没有已核验的消费路径，未伪造根依赖边。

两份输入均核验重复解析、前后文件摘要、完整Result的JSON／来源重绑定、八种范围、
CycloneDX匹配候选及覆盖摘要。安装默认组合与显式安装入口一致，原始锁优先路径
与单锁入口一致；monorepo每个锁项目的节点、关系、声明和作用域与其单入口一致。
仅为安装路径选择而隐藏根锁的FS视图不改写原文件；目录仍保持调用方所有。

独立输入摘要算法：按相对路径排序，将“路径→文件SHA256或absent”的映射编码为
无空白JSON，再计算SHA256。安装样本681项（3份根／索引文件、636份安装清单、42个
缺失标记）的摘要为 `8c85bd5a563e2809a8c370a565f292c792aafddf9b8b4fd0a873c4d111bd58b1`；
monorepo的17项摘要为 `e7f2309dacd804461d80deb010edb0581efca9d3593bce489b604b0ef4ed8ca4`。
测试前后核对同一内容集合；安装器索引摘要不能替代真实清单集合摘要。

Windows与Linux读取的是同一份既有Windows安装目录，只验证解析及FS协议的一致性，
不加载平台二进制，不冒充Linux原生安装验收。复杂workspace模式、真实安装链接／
虚拟存储、pnpm／Yarn和安装器等价仍不在本轮验证范围；不接入或改造TanSpec。
未执行全仓／race、npm 安装器或两旧引擎对该公开项目的新一轮验收。

实际定向结果：GOWORK=off，Windows Go1.25.5／Linux Go1.26.4（UID1000），
npmworkspace、npminstalled、npmlock、npmmanifest、internal/npmgraph、internal/npmdata、
inventory、npmsource、sbom范围，8个有测试的包分别678／680项测试及子测试通过事件，
零失败；npmdata经解析入口执行，没有单独测试文件。Windows的TestActualFilesystemSymlink、
TestNativeRelativeLinks因创建权限跳过，Linux均实际通过且无测试跳过；不将跳过计为通过。
上述相关包的go vet、构建和go mod verify两平台均通过。既有真实v3回归仍510候选／
568实例／800关系。本轮仅新增验收代码与既有文档，未修改生产解析器、公共API或模块依赖。

## 三引擎独立采集，2026-12-31

Windows，GOWORK=off，分别在 scago `sca-npm`、OpenSCA `main 78c11d3`、
MurphySec `main 9d48de5` 编译外部临时 SDK 调用程序。两个旧引擎使用各自原有模块依赖，
没有引入候选 npmlock 或替换其解析器。输入为同一份夹具副本，另生成 v2、去除清单的
lock-only、仅含必需和可选 peer 的小输入；build=off／offline，校验输入未被改写。

可复现调用：

```go
// scago：显式 OpenRoot 的 FS，参数及后续持久化见 npmlock/README.md。
result, err := npmlock.Resolve(ctx, root.FS(), npmlock.Options{Path: "package-lock.json"})

// OpenSCA：在其自身模块下编译，common/settings 属于该引擎。
native := opensca.RunTask(ctx, &opensca.TaskArg{
    DataOrigin: fixtureDirectory, InputType: "project",
    Config: settings.Config{Offline: true, Optional: common.ExecutionOptions{Build: common.BuildOff}},
})
result, err := native.InventoryResult(inventory.Limits{})

// MurphySec：在其自身模块下编译，sca/model 属于该引擎。
native, err := sca.Scan(ctx, sca.Options{
    Path: fixtureDirectory, Build: model.BuildOff, Offline: true, SkipSkillScan: true,
})
result, err := native.InventoryResult()
```

分别检查生产者错误、发布错误、Result.Validate 和完整 JSON 读回，不能把执行成功或
组件数量一致当作解析等价。原始输入、三份独立调用源码、二进制、JSON、日志位于
`C:/ISEC/Deving/scago-npm-acceptance-m4c_22if`，不作为库运行时依赖。

| 输入 | scago | OpenSCA | MurphySec |
|---|---|---|---|
| v2／v3 复合图 | complete；12 项事实、15 个实例、18 条归一化关系 | 原始映射取得 14 项事实；最终 Result 因关系声明引用缺失被拒绝 | partial；12 项事实、12 个实例、18 条关系 |
| lock-only | complete；12 项事实 | 原始映射 12 项事实；同样未通过 Result 校验 | partial；12 项事实 |
| 缺失 peer | partial；必需 peer 缺口，可选 peer 为信息 | partial；报告必需 peer 缺失 | partial；没有对应 peer 诊断 |

事实数含项目容器，不能直接当漏洞候选数。OpenSCA 复合输入额外保留 workspace 自身清单
产生的 wsleaf／wsdev 版本未知声明；其原始映射只能用于排查，**不是合法发布结果**。
本轮不修旧引擎，也不宣称已完成其共享图校验缺陷的根因定位。

scago／OpenSCA 的 alias 为 real@2.1.0，MurphySec 为 legacyalias@2.1.0。
workspace 根与消费实例、生产／开发共享路径的表达不同，未据数量认定图等价。
两旧引擎当前不建立完整覆盖保证，partial 不能单凭状态解释为锁记录解析错误。

新能力定向验收：Windows Go1.25.5、Linux Go1.26.4（UID1000），npmlock／inventory／
npmsource 三包各 364 项测试及子测试通过事件，零跳过；对应覆盖率 94.2%／88.3%／90.4%，
两平台 vet、Windows npmlock 构建通过。未执行全仓、race、真实 npm 安装或公共项目全集。
