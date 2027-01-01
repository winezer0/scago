# npm 源码项目发现

`npmworkspace` 在调用方明确指定的稳定源码快照内发现 npm 项目，返回既有
`inventory.Result`。它处理扫描入口与项目归属，依赖方向为
`npmworkspace → npmlock / npminstalled / npmmanifest / internal/npmdata / inventory`；锁解析、声明解释、
身份、图、来源重绑定及审计范围规则继续由原包维护。未修改 CLI、公共 schema 1.6、
模块依赖或 TanSpec。该能力已本地合并至 main（3dcca71），原候选分支及工作区已清理，
尚未推送或发布。

```go
result, scanErr := npmworkspace.Analyze(ctx, snapshotDirectory, npmworkspace.Options{})
// 同时处理 result 和 scanErr；无需自行打开、断言 FS 接口或关闭目录资源。
```

`Analyze` 参照 Maven 编排的资源所有权划分：管理自己打开的 `os.Root`，再调用原
`Resolve`；底层解析、选择和 Result 契约共用同一实现。显式目录不能为空，空的
`Options.Root` 仅在 `Analyze` 中默认 `"."`；指定相对子根时沿用原核验规则。
只关闭自己打开的资源，打开失败或清理失败都返回错误；清理失败不丢失既有事实、
原诊断或错误，结果不能维持 complete。不会复制源码或冻结正在变化的目录，
调用方仍须在分析期间保持输入稳定。不新增配置层、安装模式或编排报告 schema。

已有自定义 FS／快照的高级调用方继续使用 `Resolve`，并自行保持和释放该快照：

```go
root, err := os.OpenRoot(snapshotDirectory)
if err != nil { return err }
defer root.Close()
result, scanErr := npmworkspace.Resolve(ctx, root.FS(), npmworkspace.Options{
    Root: ".", // 必须显式填写；也可指定快照内的真实子目录
})
// scanErr 非空也要检查 result；失败项目不抹掉其他项目的已发布事实。
// 使用 result.ForScope(...) 选择审计视图，完整 Result JSON 保存发现与归属。
```

四个领域入口 `npmlock.Resolve`、`npmmanifest.Resolve`、`npminstalled.Resolve` 和本包
`Resolve` 的原签名及必填路径规则不变；托管入口不绕过链接检查或将声明当成安装版本。

调用方应先保存完整结果，再分别处理扫描与保存错误。例如输出流由调用方管理：

```go
func analyzeAndSave(ctx context.Context, directory string, out io.Writer) (inventory.Result, error) {
    result, scanErr := npmworkspace.Analyze(ctx, directory, npmworkspace.Options{})
    saveErr := json.NewEncoder(out).Encode(result)
    return result, errors.Join(scanErr, saveErr)
}
```

以上示例另需导入 `context`、`encoding/json`、`errors`、`io`、`inventory` 和
`npmworkspace`。`scanErr != nil` 不等于结果为空；保留 Result JSON 才能在回读时核查
失败项目、已知组件与未解析声明。将输出保存到独立于输入快照的位置。输出流的持久化
保证及关闭由调用方负责，成功编码不等于已完成持久化。可执行外部包示例与消费测试
覆盖正常、坏锁和混合项目，分别检查扫描错误、保存／回读、来源重绑定及八种范围。

发现与选择：

- 发现 `package.json`、`package-lock.json`、`npm-shrinkwrap.json`，也记录
  `yarn.lock`／`pnpm-lock.yaml` 未支持输入。根没有清单时仍发现前后端等独立嵌套项目。
- 跳过 `.git`、`.hg`、`.svn`；node_modules 只记录为安装输入，由安装适配器枚举，
  不将其中的清单当成独立源码项目。不按目录名笼统排除源码、示例或构建目录。
  不读取 `.npmrc`、宿主 HOME／缓存、归档或网络，不执行安装、生成锁文件或源码脚本。
- 同目录优先 npm-shrinkwrap，其次 package-lock；被优先级排除的锁文件仍记录路径。
  没有 npm 锁且存在同级 node_modules 时默认调用安装入口，否则调用清单入口。
  被锁覆盖的安装目录明确标记排除且不打开，不合并锁图和磁盘图；版本冲突仍采用锁。
  坏锁入口明确 failed，不改用低优先锁或安装版本；同目录清单若已成功读取，
  复用清单解析器建立独立声明入口，标记 `failed_lock_manifest_declarations`，
  不生成依赖选中版本或依赖边。整体保留原锁错误及 partial，清单无效／缺失时
  不制造事实；取消或限额导致的锁失败不触发声明保留。已有 partial 锁结果沿用
  自身事实和声明，不重复创建声明入口。子项目及 workspace 成员不因祖先失败而被抑制。
  成员已有可用父锁覆盖但自己的锁失败时，清单可同时保留父锁成员及独立声明选择。
- 安装图复用锁图的共享构建器，实际清单提供版本及来源证据；缺失项保留声明，坏元数据
  保留覆盖缺口，未引用安装事实的范围／直接性保持未知。缺根清单的安装树也保留已知
  事实。安装失败不再静默切换到清单；工作区归属不据此证明安装已完整。
- workspace 数组和 `{ "packages": [...] }` 记录声明 owner；支持普通路径以及分段
  `*`／`?`／字符类／`**`。不支持的否定、花括号、extglob、其他对象字段及越界模式
  保留覆盖缺口，不近似展开，也不据包名推断本地依赖。零匹配明确报告未核验。
- 只有无执行错误的锁结果确实包含某个项目 importer 时，其清单才作为成员归入该入口。
  锁未覆盖的成员继续独立观察；workspace 声明不是跳过清单的理由。成员自己的锁仍是
  独立入口；同一清单可同时被父锁和自己的锁选择，保留两份选择及各自图边界。
- pnpm／Yarn 候选均报告覆盖缺口，包括与 npm 锁共存时；保留可解析的 npm 事实，
  不声称已确定整个项目的包管理器或不同锁之间的优先级／等价性。

边界与状态：

- 默认最多 100,000 个目录项／安装路径检查、512 个候选文件或安装根、32 层源码目录、64 MiB 累计读取，
  100,000 次 workspace 模式／候选比较；选项只能调低。模式最多 4096 字节及
  33 个分段。显式子根的逐段核验另受目录项预算限制。
- 使用分批目录读取，不以无限制 ReadDir 回退；自定义 FS 必须支持目录文件的
  `fs.ReadDirFile`。达到限额后保留已发现输入与可解析项目，发现／选择不完整会报告。
  截断目录的候选子集取决于 FS 枚举顺序，不将截断结果称为完整或保证其跨 FS 一致。
- 源码解析只打开发现时已确认的普通候选文件；其他源码链接、特殊候选文件及无法读取
  的目录报告缺口。安装解析要求 `fs.ReadLinkFS`，逐段核验并跟随快照内相对链接，越界、
  绝对、断链、环及无法核验的安装链接报告缺口，不读取外部目标。显式子根逐段拒绝链接，
  子根装配保留链接核验接口。调用方仍须提供受约束 FS 并保持快照稳定，
  防止并发替换路径；任意阻塞 FS 不能通过 context 强制中断。
  安装适配器在打开前核验最终清单为普通文件、安装表及包路径为目录；特殊文件与
  指向特殊文件的链接不会打开，其他已确认组件继续保留。
- 原始字节只读取一次并缓存；读取或关闭失败已经消耗的字节仍计入预算。溢出最多
  额外读取一个用于判定的字节；缓存读取不重复扣除。原解析器独立限制继续有效。
  安装清单共享文件缓存／字节预算；目录名称、链接文本及路径检查也计入整次预算，
  不能逐项目重置总限额。安装解析另受默认 16 MiB／50,000 位置／200,000 关系及
  元数据工作／64 跳链接上限约束；源码 MaxDepth 不替代这些安装限额。
- 多入口聚合还受公共 inventory 的图发布上限限制，按项目保守计数、原子接纳。
  超出容量的项目显式 failed，保留输入路径／摘要和错误，已接纳项目不丢失；不会
  交付非法大图或暗中截掉依赖边。原子拒绝并不承诺发布被拒项目的全部候选图。
- `Analysis` 记录发现完整性、输入摘要、声明 owner、入口／成员选择和逐项目状态。
  安装根的摘要及整体指纹涵盖安装适配器观察的目录、链接、清单和缺口。
  失败、未支持和未完成的发现保持 partial／failed；仅成功执行不代表完整覆盖。
  一个失败入口与其他成功入口共存时，总体 partial，不能被审计范围隐藏。
- 所有路径相对所选 Root；独立图保留入口，不跨项目连边。归一化与 JSON／范围投影
  复用公共契约。仅清单结果不制造依赖选中版本；完整声明审计使用 Result JSON，不能
  将标准 SBOM 的组件集合当作完整发现／声明报告。

针对性验收：

```text
go test -mod=readonly ./npmworkspace ./npminstalled ./npmmanifest ./npmlock ./internal/npmgraph ./internal/npmdata ./inventory ./npmsource ./sbom -count=1
go vet -mod=readonly ./npmworkspace ./npminstalled ./npmmanifest ./npmlock ./internal/npmgraph ./internal/npmdata ./inventory ./npmsource ./sbom
```

使用 `GOWORK=off`。`TestRepositoryFixture` 复用项目内 lock-graph，无第二份锁解析夹具。
显式 `SCAGO_NPM_PROJECT_ROOT` 启用 `TestExternalSourceSnapshot`，对照原锁入口核验
身份、实例／边／声明数量、八种范围状态与 JSON／来源重绑定；未配置时明确跳过。
真实 v1／v3 单项目输入不能代替真实 monorepo workspace 或 npm 安装器等价验收。
方案 C 的来源选择、锁／安装版本冲突、坏锁、混合项目、孤立事实、链接、限额、取消、
指纹、JSON／八范围和 SBOM 已纳入测试。另已只读验收真实安装目录及真实 npm workspace：
安装目录按实际清单核对，允许安装索引双向漂移；monorepo 的各锁项目独立对照图和范围。
`Analyze` 与 `Resolve` 在受控原生目录、真实锁视图和真实 monorepo 上对照完整结果；
关闭失败、预先取消、无效目录、默认／显式子根及外部包调用示例也纳入定向测试。
输入来源、摘要、结果与复验方式见[真实输入](../testdata/npm_projects/README.md#真实安装目录与-monorepo验收2027-01-01)。
不执行 npm install，不宣称安装树与锁文件已同步或已达到安装器等价。

真实输入持续验收（目录由调用方选择，缺少环境变量时明确跳过）：

```powershell
$env:GOWORK = 'off'
$env:SCAGO_NPM_INSTALLED_ROOT = '<包含 package.json、package-lock.json 和真实 node_modules 的项目目录>'
$env:SCAGO_NPM_MONOREPO_ROOT = '<包含根 workspace、独立嵌套 npm 项目的源码目录>'
$env:SCAGO_NPM_MONOREPO_MEMBER = 'ui/package.json' # 已知由根 workspace 声明的成员
go test -mod=readonly ./npmworkspace -run '^TestExternal(Installed|Monorepo)Snapshot$' -count=1 -v -timeout=5m
```

安装验收独立枚举普通、作用域及嵌套目录的真实清单，安装器索引只作辅助证据；当前
真实样本为普通目录，真实安装链接／虚拟存储仍需其他样本，现有链接规则由受控测试验证。
测试仅通过只读 FS 视图隐藏根锁，验证无锁时的安装选择；原始视图仍验证锁优先，
不会删除锁或改变原项目。前后核验全部已读输入摘要与重复解析指纹，变动时失败。
