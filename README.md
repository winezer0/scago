# scago

为 SCA 扫描引擎提供可复用的 Go 基础能力。提供公共组件清单、身份与来源证据、SBOM 转换和 Maven 远程依赖元数据缓存，供 OpenSCA、MurphySec 和 TanSpec 共用。

## 项目定位

`scago` 是独立 Go 库，不依赖 TanSpec 的业务代码、数据库或运行中的服务。`inventory/` 定义清单契约，`sbom/` 负责标准格式转换；两包使用 packageurl-go 归一化身份。`dependencycache/` 仍只依赖 Go 标准库。扫描器将库编译进自己的 CLI 或 SDK，可以独立运行。

公共清单的接口、证据边界和示例见 [inventory 契约](inventory/README.md)。当前分支新增的清单接口尚未发布；消费仓通过隔离 Go workspace 联验，正式发布后再固定依赖，不能用此前缓存版本构建新接口。

缓存库负责存储、有效期、完整性校验、并发下载协调和容量淘汰。仓库顺序、镜像、认证、代理、重定向检查、Maven 语义及覆盖诊断仍由扫描引擎负责。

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

要求 Go 1.24 或以上。在仓库源码同步后，可通过提交对应的 Go 伪版本或后续版本标签固定依赖；当前不承诺已有 `v0.1.0` 标签。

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

## CLI 和平台接入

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
go test ./dependencycache -cover -count=1 -timeout=90s
go vet ./dependencycache
go test ./inventory ./sbom -cover -count=1
go vet ./inventory ./sbom
```

测试覆盖持久化复读、有效期边界、404、强制刷新、条件请求、并发锁、认证隔离、重定向、取消、损坏条目和容量淘汰。扫描引擎的 CLI、SDK 及平台集成回归在各消费项目中执行。
