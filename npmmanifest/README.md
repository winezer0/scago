# npm 无锁清单声明

P1 已按用户确认合并至 main，四个后续分类提交已推送至 9d2e6f3。源码输入以
package.json 和锁文件为主：本入口只观察声明，锁定事实由 npmlock 独立分析。

`npmmanifest.Resolve(ctx, sources fs.FS, Options{Path: "package.json"})` 显式读取一份
稳定清单，返回完整 `inventory.Result`。此入口独立于 `npmlock.Resolve`，不会在锁文件
失败时隐式切换模式，也不会检查锁是否存在。由调用方选择入口并约束文件系统，真实
目录建议使用 `os.OpenRoot(...).FS()`。schema 1.6、模块依赖和旧入口不变。

读取、JSON 深度／重复键校验、字段模型、声明顺序和 alias 解释复用
`internal/npmdata`；override 观察、身份校验、结果发布及范围投影继续使用现有工具。
不会读取 `.npmrc`、安装目录或本地归档，不展开 workspace，不访问网络或运行安装。

- 普通、开发、optional 和 peer 声明保存为根项目所有的独立 `Declaration`，保留原始
  表达式、声明名、alias 的真实包名、optional 标记和 manifest 来源。不生成依赖安装节点或边。
- 即使要求为 `1.2.3`，也不能证明已安装该版本；声明的 SubjectPURL 不带选中版本。
  根清单自身的具体身份仅作为项目事实，不是第三方漏洞候选。
- optional 覆盖同名普通／开发要求，原要求仍保留，原因复用 `npm_optional_precedence`；
  不以 override 观察证明规则已应用。未解析声明具有可随作用域移除的覆盖诊断。
- 未解析 optional／optional peer 也为未知；它们与锁表已确认的“可选项未安装”不同。
  工作区和 bundled 闭包未探索，另保留覆盖缺口；有效空清单可 complete。
- 默认限制 16 MiB、200,000 项原始声明，选项只能调低。声明限额达到后返回已处理事实、
  `partial` 和 `ErrLimit`；读取／JSON 输入失败返回错误和 failed。取消在读前后与声明
  处理边界检查，自定义阻塞 FS 不能由 context 强制打断。这些限制不是 RSS 保证。

完整 Result JSON 是声明审计载体。CycloneDX 可保留生产者 partial 状态，但无法替代
完整声明记录；当前仅有项目、没有可匹配依赖的结果，经现有 SBOM 读取器回读可能返回
`sbom.ErrNoScannableComponent`，不得为使其成功而制造依赖节点或选中版本。

验收入口：

```text
go test -mod=readonly ./npmmanifest ./npmlock ./inventory ./npmsource ./sbom -count=1
```

使用 `GOWORK=off`。显式设置 `SCAGO_NPM_PROJECT_ROOT` 可启用只读真实清单验收；
未配置时该外部用例明确跳过。测试覆盖原始声明保留、优先级、八种范围、JSON、来源
重绑定、确定性、限额、取消及读取边界；不会获取仓库或安装依赖。

本入口不发现 node_modules、不自动选择其他入口。源码候选按方案 C 默认优先锁，
无锁时可观察已有安装目录，否则复用本入口；没有安装或 build 行为。pnpm／Yarn 和
TanSpec 接入不属于本轮范围。

多项目发现由独立候选 [npmworkspace](../npmworkspace/README.md) 编排，本入口仍仅读取
一份文件。未展开字段的诊断以 `npm_manifest_field` 标明字段；编排层仅在有界发现和
该清单的 workspace 匹配均完成时，解除 `workspaces` 这一项缺口，不解除 bundled 或
未解析版本诊断。单文件入口的状态及声明语义不变。
