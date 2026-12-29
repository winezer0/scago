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

未传 `--candidate` 时 mode 为 `baseline_capture`，只采集两旧引擎；传入后为 `candidate_capture`，同时采集候选产物。脚本退出 0 表示采集有效，2 表示执行、输入或快照校验失败。每个扫描器自己的退出码仍原样保存：1 可以是有效部分结果，3 可以是有效空结果。三方状态不同也不自动判定解析错误。

回放不修改原始字段、路径、ID、诊断或来源证据，不生成自动差异结论。验收时结合原始产物、源码调用链和人工确定的预期，分析版本、实例、声明、决策及诊断。组件数量或退出状态一致不能代替正确性验证。

每个引擎按自身固定契约校验：冻结 OpenSCA/MurphySec 输出 schema 1.0，当前 scago 候选输出 schema 1.3。记录 `inventory_schema_version`，不改写旧产物版本，不用新读取器猜测旧结果；错误或不匹配版本判为无效采集。脚本回归覆盖三引擎与 1.0/1.1/1.2/1.3/未知版本的组合，继续保留新采集的原始产物。升级 1.3 本轮按明确选择保留历史原始产物；历史清理只发生在此前 1.2 阶段，见实施记录。本轮不改写或删除旧二进制、结果、源码和仓库响应。

首批 Maven 直接声明及空项目回放保留了原始证据。后续四个固定公共完整源码项目已完成三引擎在线采集，保留目录为 `C:/ISEC/Deving/scago-acceptance-20261228/engines-<项目>-maven-verified`。实际身份核对、构建专用 profile、辅助项目根边界及共享后代关系差异见 `implementation-notes.md`。这不代表整个 Maven 生态、所有声明证据或平台接入已经验收完成。

初始基线为 OpenSCA `9700b232afe41ad22131ae6df6fc81069d66d0b6`、MurphySec `beabd55cf62d2e55bbcd67b021bc7ce775e7dbd1`。基线变更应作为显式审查的修改保留历史，不自动跟随最新分支。

新增 Gson、Jackson Databind、Commons Collections 的最终采集位于 `C:/ISEC/Deving/scago-acceptance-20261228/engines-<项目>-maven-aliases-final`，使用上述原冻结旧 CLI 和最终候选 `scago-maven-aliases-final.exe`。三项目共九次进程执行均有效，源目录保持不变；前期 `maven-aliases` 采集也保留，不覆盖历史。身份、版本、图表达和 partial 差异的人工结论及摘要见实施记录。

OS 会话转换阶段的历史采集为 `engines-<项目>-os-session-final`，候选 `scago-os-session-final.exe`；schema 1.2 的先前采集继续保留，不能把历史候选状态当作当前结论。三项目九次独立执行均有效，Gson/Jackson/Collections 的 scago 均为 complete；外部组件身份及覆盖差异见实施记录。原生 Maven 合成验证位于 `native-oracle-3.9.9/os-session/verified-final`，独立保存 Maven tree、scago Result、命令和日志，不运行真实项目构建，不生成自动差异结论。


schema 1.3/v7 最新采集使用 scago-maven-schema13-v7.exe，目录 engines-{netty-tcnative,spring-cloud-openfeign}-schema13-v7-{known,os-unknown}。known 为三方共有的 JDK17/Linux/amd64；os-unknown 只提供 JDK17。采集契约要求显式 JDK，且只允许冻结引擎已支持的共有字段，不能把新增 JVM/Linux 字段传给旧读取器冒充对齐。全未知 {} 被采集前校验拒绝，未生成有效三方产物；九项目全未知及新增类型事实另由候选 CLI 验收，不放宽既有采集合同。四次采集共十二个独立执行均有效，原始结果与身份/诊断差异见 implementation-notes。
