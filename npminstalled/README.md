# 显式 npm 安装快照

状态：2027-01-01，按用户选择方案 C 复用原安装目录实验，已本地合并至 main（3dcca71）。
Git 克隆源码通常不含 node_modules，已有目录也可能与锁不一致；编排入口默认优先锁，
无锁时才读取已有安装，仍没有安装目录则保留清单。原 `sca-npm-installed` 分支保留。
本次源码候选分支及工作区已清理，尚未推送或发布，不接入 TanSpec。

`npminstalled.Resolve` 观察调用方指定的项目清单及其同级 `node_modules`，返回现有
`inventory.Result`。本入口与 `npmmanifest`、`npmlock` 可分别调用；默认来源选择由
[npmworkspace](../npmworkspace/README.md) 编排，不合并同项目不同来源的图，不生成虚构锁文件。
CLI 仍是既有 Maven 入口，本包没有接入 TanSpec。

```go
root, err := os.OpenRoot(snapshotDirectory)
if err != nil {
    return inventory.Result{}, err
}
defer root.Close()
result, err := npminstalled.Resolve(ctx, root.FS(), npminstalled.Options{
    Path: "package.json", // 相对快照根；也可为 project/package.json
})
// 同时处理 result 和 err：达到限额、取消等错误仍可能附带已确认事实。
```

以上片段需导入 `os`、`inventory` 和 `npminstalled`。要求 Go 1.25.5+。

读取范围与事实规则：

- 完整枚举所选安装树中的普通包、作用域包及嵌套安装；不执行安装或脚本，不读取
  `.npmrc`、锁文件、宿主配置、归档或网络，不遍历其他项目目录。
- 从实际清单提取身份及四类要求；选中版本来自安装清单。别名安装路径不替代真实包名，
  缺少真实名或具体版本时保留未知身份，不能把要求范围当作选中版本。
- 复用锁入口的祖先查找、要求核验、optional 优先级、声明保留、共享路径、循环、范围
  投影及限额保留。依赖包的开发声明不进入消费闭包，根清单的开发路径独立保存。
- 未被根路径引用的安装事实仍保留，直接性及作用域未知，结果为 partial；不会制造根边。
  根清单缺失或损坏时也可观察安装树，并报告根覆盖未知。
- overrides 只记录规则观察；workspace glob、bundled 闭包不据安装树宣称已完整核验。
  不提供版本求解器、安装器、Yarn／pnpm 锁解析或与旧引擎等价的保证。

链接与文件系统边界：

- 输入必须实现 `fs.ReadLinkFS`，以便逐级 `Lstat`／`ReadLink`；目录文件必须支持有界
  `fs.ReadDirFile.ReadDir(n)`。缺少核验能力会返回错误，不隐式跟随宿主链接。
- 打开前核验最终目标类型：清单必须为普通文件，安装表及包路径必须为目录；链接目标
  同样检查。FIFO、socket、设备等特殊文件不打开，保留覆盖诊断和其他已确认事实。
  此检查复用原有计量内的 Lstat，不额外读取宿主路径或放宽预算。
- 跟随可验证的快照内相对链接，实例分别记录 `npm_install_path`、`npm_real_path`、
  `npm_manifest_path`。Windows 相对链接分隔符先规范化，再检查越界；绝对／盘符路径、
  越界、断链、环及无法核验的路径报告覆盖缺口，不读取外部目标。
- 链接依赖从目标真实目录查找。目标自身的嵌套安装可枚举，目标祖先仅按已观察声明的
  包名查找，不完整枚举无关祖先安装表。较近的坏安装阻止错误回退到较远的兼容版本。
  目标源码目录不会被额外算作无根路径的安装实例。
- 使用 `os.Root.FS()` 约束真实文件系统访问，并在分析期间保持快照不变。任意自定义 FS
  的实现正确性由调用方负责；检查和读取不是对可变目录的原子快照。阻塞 FS 调用无法
  强制中断，取消在读取／工作边界检查。

资源与结果：

- 默认累计内容预算 16 MiB（清单、链接文本和目录名称），安装位置 50000，关系工作
  200000，元数据工作 200000（路径逐级检查及目录项），单次路径链接跳数 64。
  `MaxBytes`、`MaxPackages`、`MaxRelations`、`MaxEntries`、`MaxLinkHops` 只能调低。
- 目录分批读取，正常完成后排序处理；达到观察预算仅保留预算内已观察事实，不承诺
  发现限额外安装。目录截断时保留已读前缀，其成员可能受底层枚举顺序影响。
- 关系限额与观察分开：已读出的具体身份和未展开声明保留，不能因只连一条边而丢失
  其余已知安装。取消也保留已确认身份和未展开声明，不继续查找依赖。
- 输入摘要涵盖所读清单、目录成员、链接文本及观察缺口。完整审计使用 Result JSON；
  标准 SBOM 保留匹配候选及生产者覆盖摘要，不能替代完整声明／路径审计。

针对性验收：`go test -mod=readonly ./npminstalled ./npmlock ./npmmanifest ./inventory
./npmsource ./sbom ./internal/npmgraph ./internal/npmdata -count=1`。用例覆盖普通／作用域／
嵌套、多版本、alias、共享生产／开发路径、循环、无根／孤立事实、范围诊断、限额、
取消、JSON／来源重绑定／CycloneDX，以及内部／中间／虚拟存储／坏链接边界。
原生 `os.Root` 链接测试在无创建权限时明确跳过；合成 FS 链接规则仍实际执行。
真实锁快照回归不等于真实安装树验收。2027-01-01已只读验收本机真实安装目录，
636个物理安装位置、602个匹配身份全部与实际清单核对，MaxRelations=1仍保留；
42条仅在安装索引存在的记录未冒充安装，6个未被索引记录的实际位置也保留。
持续入口为npmworkspace/TestExternalInstalledSnapshot，对照本公开入口及默认来源选择。
来源、摘要、partial原因和两平台范围见[真实输入](../testdata/npm_projects/README.md#真实安装目录与-monorepo验收2027-01-01)。
未运行全仓或race，不表示安装器等价或所有安装布局已验收。
