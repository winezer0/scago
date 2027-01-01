# npm 锁文件静态图

`npmlock.Resolve` 分析调用方提供的单份 package-lock v1／v2／v3 快照，返回
`inventory.Result`。它只依赖现有 `inventory`、`npmsource` 和 semver 基础能力，
不改变 schema 1.6、Maven 入口或 CLI，也不对接 TanSpec。

独立候选 [npmworkspace](../npmworkspace/README.md) 负责显式源码根的有界项目发现。
它逐项目调用此入口，不把多个项目伪装成同一锁文件，也不改变这里的单文件解析语义。

```go
root, err := os.OpenRoot(snapshotDirectory)
if err != nil { return err }
defer root.Close()
result, scanErr := npmlock.Resolve(ctx, root.FS(), npmlock.Options{
    Path: "package-lock.json", // 相对 root 的显式入口，也可位于子目录
})
// scanErr 非空时仍检查 result：已经建立的事实可能随 partial 返回。
// 持久化完整 result；使用 result.ForScope(...) 选择审计范围。
```

调用方拥有文件系统并保持输入稳定；真实目录建议用 `os.Root.FS()` 约束符号链接。
普通 `os.DirFS` 本身不保证符号链接无法越界。解析器不遍历目录，只尝试读取入口及
锁表中根／本地项目对应的 `package.json`，不读取安装目录的清单、`.npmrc`、宿主配置，
不下载归档、不访问 registry、不执行安装。任意自定义 FS 的阻塞读取由调用方负责，
取消检查位于文件读取及图遍历边界。

## 已实现的语义

- v1 将嵌套 `dependencies` 转为安装路径，用 `requires` 复用同一祖先查找和图构建；
  不把顶层提升包自动视为直接依赖。可读根清单提供原始声明，并以 manifest 证据标记，
  不改写锁中版本；缺少／损坏清单仍保留安装事实及可验证关系，根路径／scope 保持未知。
  v1 缺少完整 peer／optional 声明元数据，实例附带 `npm_lock_v1_metadata_unverified`，
  原始 requires 的 optional 保持未知；因此有安装组件的 v1 结果仍为 partial，不声称
  恢复完整依赖闭包。缺少清单另有 `npm_lock_v1_root_unverified`，不会用 dev 标志猜根边。
  元数据缺口随范围内的安装实例保留；清单已知、没有安装记录且无必需缺失项的空图
  可以 complete，缺少清单的空图仍为 partial。
- v2／v3 使用 `packages` 安装表，v2 兼容字段 `dependencies` 不作为第二套图。
  缺少 package.json 仍可解析；存在的根／本地清单用于一致性检查和 overrides 观察。
  一致性比较使用覆盖前的原始声明，保留被 optional 覆盖的表达式；新增、删除或改变
  的要求绑定各自声明与作用域，不以清单要求改写锁表选中版本。
- 依赖按当前包及祖先的 `node_modules` 查找，保留嵌套、提升、作用域包、多版本、
  共享后代及闭环边。链接仅在锁表内解析，链接包从规范目标位置查找自身依赖。
  链接链做记忆化处理，不递归读取宿主目标。
- 锁表中的本地非安装目录记录作为项目入口，不声称已重新求值 workspaces glob。
  同一 workspace 的项目角色与被消费角色分别保留；不会把每个 workspace 自动接到根。
- 真实组件身份、安装路径、声明名分别保留。alias 优先采用锁记录真实名称；仅在缺失时
  从一致的 alias 声明推导，冲突时保持未知。来源表达式不当作版本。
- runtime／development 按可达路径传播，不用包级 `dev` 标志覆盖实际生产路径。
  生产与开发共享实例分别建图，排除开发后保留生产后代。开发声明仅从项目入口展开。
- optionalDependencies 覆盖同名普通／开发声明，但原声明以未传播记录保留；peer 约束
  独立核验。缺失 optional／optional peer 为信息，缺失必需依赖／peer 是覆盖缺口。
- 缺失项诊断绑定原始声明，范围投影同时处理声明的 owner 和作用域。直接视图移除
  传递缺失项；根的必需声明缺失仍为 partial，排除开发后移除开发声明的缺口。
  同一安装实例既直接又传递出现时，按父边投影声明／范围诊断；直接视图不保留已知
  传递父边。未知身份与 bundled 覆盖诊断跟随实例，无法归属的坏记录／坏链接仍保留告警。
- overrides 复用公共观察工具，根规则仍为未核验，非根规则标记忽略；不重新求解安装。

版本要求核验继续复用已有 npm semver，不自行实现版本求解器。诊断代码仍为
`npm_lock_requirement_unverified`；其 `Context` 增加 `npm_requirement_check` 分类、
`npm_requirement` 原始表达式及 `npm_selected_version` 已知选中版本。分类分别为
`version_mismatch`、`constraint_unsupported`、`version_unverified`、`identity_mismatch`
和 `link_target_unverified`。已支持的范围不满足与 tag／未支持协议不能混为一类；
两者都保留 partial。HTTP／file 来源仍只核验锁中身份或链接目标，不验证远端内容。
规则观察和同名 override 不能证明原始要求满足，也不能改写锁表选中版本。

`complete` 仅表示该锁快照的安装表、声明路径和身份已在支持范围内核验，不能证明磁盘
实际已安装、目标平台可运行、来源已下载验证或 override 确实生效。OS／CPU 平台选择
不根据扫描宿主推断；锁表中可选包存在时仍保留，不自行模拟一次目标平台安装。

## 缺口与资源边界

陈旧清单、缺失必需项、范围不符、无法验证的 tag／workspace 协议、未知身份、无项目
路径的锁记录、坏链接、bundled 闭包等报告 `partial`，保留已知事实和原始声明。
不为未安装依赖制造选中版本或根边。清单读取失败／限额中断与已建立的锁事实一起返回；
非法入口、非 v1／v2／v3、无有效根或入口无法读取时返回失败结果和错误。

默认整次读取限 16 MiB、锁记录 50,000、展开要求 200,000；选项只能调低。
关系预算按不同路径作用域展开次数计算，缺失要求也计数。JSON 深度限 64，拒绝重复键；
关系预算耗尽后停止目标查找和连边，但继续保留已解析的有效锁记录及尚未展开的声明。
这些声明标记未传播，原因 `npm_lock_relation_limit`；未核验的路径／作用域保持未知，
不把未连边的记录当成已验证直接依赖。该保留阶段仍受输入字节／记录数量和取消约束。
这些是输入／工作量限制，不是进程 RSS 保证。每次输入有内容摘要，输出顺序确定，
证据只记录文件与锁位置，不伪造行列。

本单锁入口不读取 node_modules、不执行安装，不支持 pnpm 或 Yarn。源码候选的
[npmworkspace](../npmworkspace/README.md) 负责锁／安装／清单选择，坏锁不回退。
锁和安装适配器复用 `internal/npmgraph` 的身份、祖先查找、图、声明及范围规则；
既有 `npmlock.Resolve` API、错误值、输出及显式读取边界保持不变。
JSON 回读、范围投影与同输入外部引擎记录见 [验收夹具](../testdata/npm_projects/README.md)。

```text
GOWORK=off go test -mod=readonly ./npmlock ./inventory ./npmsource -count=1 -cover
GOWORK=off go vet -mod=readonly ./npmlock ./inventory ./npmsource
```

PowerShell 请用 `$env:GOWORK='off'` 设置环境后运行上述 Go 命令。

## 项目快照持续验收

`TestProjectSnapshotFixtures` 默认用项目内六组夹具分别运行 v2／v3，复用同一验收逻辑。
`TestProjectSnapshotAcceptance` 接收显式、稳定的真实快照，不自动获取仓库或安装依赖：

```powershell
$env:GOWORK='off'
$env:SCAGO_NPM_PROJECT_ROOT='D:\snapshots\project'
go test -mod=readonly ./npmlock -run '^TestProjectSnapshotAcceptance$' -count=1 -v
```

Linux 使用 `GOWORK=off SCAGO_NPM_PROJECT_ROOT=/snapshots/project go test -mod=readonly ./npmlock -run '^TestProjectSnapshotAcceptance$' -count=1 -v`。
入口默认 `package-lock.json`，子目录入口通过相对路径环境变量 `SCAGO_NPM_PROJECT_LOCK` 指定。
未设置快照目录时，该外部用例明确跳过，不能将其计为真实项目验收通过。

验收检查重复解析确定性、关系预算、全部候选身份、安装角色及原始声明保留、八种范围、
JSON 回读、来源重绑定与结果不被视图修改。每种视图还经既有 CycloneDX Result 导出／
解析入口回读，确认 matching PURL 集合及 partial 生产者声明保留；标准格式不代替完整
Result 的声明／决策审计。真实快照输出要求核验分类和诊断组计数。v1 另从原始嵌套表
独立核对安装位置、具体版本和 requires 原文保留，再以只读 FS 隐藏根清单复验 lock-only；
确认不制造根边或已知直接性。该检查不在测试中重写依赖解析器。
只在测试输出中汇总计数，默认不落盘报告；
项目内容留在调用方目录。该验收不要求真实输入一定 complete，也不证明 npm 安装器等价。
