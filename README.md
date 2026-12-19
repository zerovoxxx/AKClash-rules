# AKClash-rules

AKClash 的公共规则库，独立于客户端发布。国内 AI 默认直连，海外 AI 和其他代理服务共用默认策略组 `PROXY`。

仓库地址：[zerovoxxx/AKClash-rules](https://github.com/zerovoxxx/AKClash-rules)，Git remote 为 `git@github.com:zerovoxxx/AKClash-rules.git`。

**规则生成器、消费产物和验证已实现。** 推送 `main` 后由 GitHub 工作流检查并发布；可下载版本以仓库的 [Releases](https://github.com/zerovoxxx/AKClash-rules/releases) 为准。Android 的下载、定时检查和运行接入由客户端工程实施。

## 工程目录

维护者在 `generator/` 配置和验证规则，客户端从 `dist/` 读取产物。规则变更按日期记录在 `changelog/`。

```text
AKClash-rules/
├─ README.md
├─ LICENSE                         生成工具的 GPL-3.0 许可证
├─ .github/workflows/rules.yml     验证、每日更新与发布
├─ changelog/                     路由行为、上游版本与验证记录
├─ generator/                     生产加工：只供规则维护者使用
│  ├─ go.mod / go.sum              固定工具链和内核依赖
│  ├─ main.go / rules.go / bundle.go
│  ├─ rules_test.go
│  ├─ sources.yaml                来源、类别和路由顺序
│  ├─ sources.lock.json           固定上游提交、文件大小和 SHA-256
│  ├─ overrides/rules.yaml        人工补充与排除
│  ├─ fixtures/routing.json       预期第一命中和出口
│  ├─ licenses/                   上游许可证及来源说明
│  └─ publish.sh                  完整校验后发布 GitHub Release
└─ dist/                          最终产物：消费方无需运行生成器
   ├─ manifest-v1.json            schema 1 完整清单，含域名/IP 与应用集合
   ├─ routing-v1.json             schema 1 有序路由及应用集合插入位置
   ├─ sources.lock.json           本次产物的来源快照
   ├─ yaml/                      可读的规范化规则
   ├─ mrs/                       可供 mihomo 使用的二进制规则
   └─ licenses/                  随产物分发的来源与许可证
```

本地可放在 AKClash 根目录的 `AKClash-rules/`；它拥有独立 `.git`，父仓库忽略此目录，不是子模块。这个工程无需 Flutter 或 AKClash 应用源码即可构建。

## 分类与来源

| 类别 | 产物 ID | 规则内容 | 默认出口 |
| --- | --- | --- | --- |
| 私有网络 | `private-domain`、`private-ip` | 私有域名与 IPv4/IPv6 | DIRECT |
| 应用直连 | `app-direct` | 微信输入法（WeType）Android 包名、macOS 及 Windows 进程；classical YAML | DIRECT |
| 应用与端口代理 | `app-proxy` | ChatGPT、Claude、Codex、Gemini、Grok、Perplexity、Microsoft Copilot 的指定客户端或 CLI 进程，以及 STUN 常用目的端口，使用 classical YAML | PROXY |
| 国内 AI | `ai-cn-domain` | 国内 AI 分类，另补充 Kimi、Moonshot 和千问（`qwen.ai` 及其子域名） | DIRECT |
| 海外 AI | `ai-proxy-domain` | OpenAI、Claude、Gemini、Copilot、Grok | PROXY |
| 聊天通信 | `chat-domain`、`chat-ip` | Telegram 域名与 IPv4/IPv6 网段 | PROXY |
| 通用代理服务 | `proxy-domain` | Google/Play、GitHub、X、YouTube、Netflix、Spotify，以及平台、STUN、境外金融资讯域名例外 | PROXY |
| 平台直连 | `platform-direct-domain`、`platform-direct-ip` | Apple 与 Microsoft 中国区域名清单，及 Apple 公网段 `17.0.0.0/8` | DIRECT |
| 国内网络 | `cn-domain`、`cn-ip` | 经后缀、泄露检测站和海外服务排除的国内域名，以及中国 IPv4/IPv6 网段 | DIRECT |

按用途分类，具体软件只作为来源，不以 `telegram` 命名公开产物。聊天通信统一归入 chat 类别；域名产物为 `yaml/chat-domain.yaml`，IP 产物为 `yaml/chat-ip.yaml`，对应 `mrs/chat-domain.mrs` 与 `mrs/chat-ip.mrs`。MRS 只支持分别存储 domain 或 ipcidr，因此同一类别保留这两种文件；新增聊天服务可扩充该类别的来源。目前不表示已覆盖所有聊天软件。

域名/IP 产物使用 `<类别>-domain.yaml` / `<类别>-ip.yaml`，MRS 使用同名 `.mrs`，清单 ID 与文件名一致。`-ip` 对应 `behavior: ipcidr`，同一文件同时包含 IPv4/IPv6；上游来源 ID 不属于消费接口，继续保留原来源标识。`yaml/app-direct.yaml` 与 `yaml/app-proxy.yaml` 使用 `behavior: classical`，只生成 YAML，不生成 MRS。

应用包名、进程名和目的端口在 `app-direct.add` 与 `app-proxy.add` 中维护。出口由 `RULE-SET,app-direct,DIRECT` 和 `RULE-SET,app-proxy,PROXY` 指定。首次命中的规则生效，顺序为私网 → 个人规则 → 远程集合 → `app-direct` → `app-proxy` → 服务与国内域名 → 公网 IP 分类 → `MATCH,PROXY`。客户端从规则包读取应用列表，维护者可通过发布新规则版本更新它。[规则修订](generator/overrides/rules.yaml)

微信输入法（WeType）纳入 `app-direct`。Android 使用官方包名 `com.tencent.wetype`。macOS 覆盖主进程与内置辅助进程 `WeType`、`WeTypeSettings`、`WeTypeUpdater`、`WeTypeFeedback`。Windows 覆盖 `WeType.exe`、`wetype_helper.exe`、`wetype_renderer.exe`、`wetype_server.exe`、`wetype_service.exe`、`wetype_update.exe`。

Claude 桌面使用 `Claude`（macOS）、`Claude.exe`（Windows）和正则 `^Claude Helper.*`，覆盖 Renderer、Plugin 等辅助进程。Android 使用 `com.anthropic.claude`，Claude Code 原生安装使用 `claude` 或 `claude.exe`。npm 安装若被识别为 `node` 或 `node.exe`，其 Anthropic 请求按域名匹配。ChatGPT 的 `ChatGPT`、`ChatGPT.exe` 和 `com.openai.chatgpt` 同属 `app-proxy`。[Claude Android](https://play.google.com/store/apps/details?id=com.anthropic.claude) · [Claude Code 原生安装](https://code.claude.com/docs/en/setup)

`app-proxy` 也按下表匹配海外 AI 官方客户端和 CLI。按默认路由，这些进程访问厂商域名、国内 AI、Apple 登录或公网 IP 时走 PROXY，访问 `192.168.1.1` 等内网地址时由 `private-ip` 优先直连。

| 客户端 | Android 包名 | 桌面或 CLI 进程 |
| --- | --- | --- |
| OpenAI Codex | — | CLI 为 `codex`、`codex.exe`，桌面端为 `Codex`、`Codex.exe`，辅助进程使用正则 `^Codex Helper.*` |
| Google Gemini | `com.google.android.apps.bard` | — |
| xAI Grok | `ai.x.grok` | CLI 为 `grok`、`grok.exe` |
| Perplexity | `ai.perplexity.app.android` | `Perplexity`、`Perplexity.exe` |
| Microsoft Copilot | `com.microsoft.copilot` | — |

STUN / WebRTC 有两条代理路径。小米、哔哩哔哩、腾讯的 `stun.miwifi.com`、`stun.chat.bilibili.com`、`stun.qq.com` 精确命中 `proxy-domain`。目的端口 3478、5349、19302 更早命中 `app-proxy`，覆盖 TCP 和 UDP，也覆盖直接向公网 IP 发包的情形。按默认路由，发往 `120.92.65.242:3478` 的 UDP 走 PROXY，发往 `192.168.1.1:3478` 的 UDP 由 `private-ip` 直连。

域名和 IP **可以**写进一个 `behavior: classical` 的 YAML，例如：

```yaml
payload:
  - DOMAIN-SUFFIX,t.me
  - IP-CIDR,149.154.160.0/20
```

MRS 分别存储 domain 和 ipcidr，每个 RULE-SET 在路由表中有一个匹配位置。聊天域名先于国内域名匹配，聊天 IP 排在国内域名之后。两个包各自提供 YAML 和 MRS，客户端可以合并展示为“聊天通信”。[规则集合内容](https://wiki.metacubex.one/config/rule-providers/content/) · [MRS 支持范围](https://wiki.metacubex.one/config/rule-providers/#format)

类别表达路由意图，数据形态决定文件拆分，不按固定行数切包。上游的共享域名可能跨类别重叠，不能把分类名称当作天然互斥保证；以 `routing-v1.json` 的首次匹配和回归样例决定实际出口。通用代理包不再重复整份聊天来源。

生成器从 MetaCubeX/meta-rules-dat 的 `meta` 分支读取 20 个 YAML 文件。国内域名已包含 blackmatrix7/ios_rule_script 的 ChinaMax 数据。后续补充来源须明确许可证、类型、最小条数和匹配样例。[MetaCubeX/meta-rules-dat](https://github.com/MetaCubeX/meta-rules-dat) · [blackmatrix7/ios_rule_script](https://github.com/blackmatrix7/ios_rule_script)

`platform-direct-domain` 合并 `geo/geosite/apple-cn.yaml` 和 `geo/geosite/microsoft@cn.yaml`，每个来源至少 100 条。软件更新、商店和下载主机如 `swscan.apple.com`、`store.apple.com`、`download.microsoft.com`、`officecdn.microsoft.com` 直连。`apple.com`、`icloud.com`、`microsoft.com`、`office.com` 主域以及 Apple ID、Private Relay、Siri 和 Microsoft 登录的审计样例走 PROXY。iTunes、Bing、Live、Windows 等显式代理例外优先。`platform-direct-ip` 仅含 `17.0.0.0/8`，个人服务器的直连需求由 `personal` 槽位承载。

`cn-domain` 排除了 `+.ms`、`+.in.th` 等宽泛后缀、IP/DNS/WebRTC 泄露检测站、国际 AI 和受限海外服务。对仍受 `+.cn` 覆盖的境外金融资讯域名，`proxy-domain` 先匹配 Bloomberg、富途、长桥指定 API 等例外。完整排除清单与回归结果见[本次分流审计](changelog/2026-12-05-routing-audit-and-direct-leak-fixes.md)。

四个 IP 集合 `private-ip`、`chat-ip`、`platform-direct-ip`、`cn-ip` 均在路由中设置 `no_resolve: true`，消费方将其映射为 RULE-SET 末尾的 `no-resolve`。匹配时只使用连接元数据中已有的目的 IP。仅有未列名域名且无更早命中时，流量落到 `MATCH,PROXY`，避免为分类发起本地 DNS 查询后因污染结果或 CloudFront 中国 PoP 的重叠网段误走直连。裸 IPv4 和 IPv6 仍按所属网段匹配。

国内 AI 使用 `category-ai-cn` 加显式补充；海外 AI 选取五个具体服务集合，不直接采用整个 `category-ai-!cn`。修订包含 Copilot 精确服务补充、移除共享遥测域名及宽泛 CDN 后缀。全部来源和修订见 [sources.yaml](generator/sources.yaml) 与 [overrides/rules.yaml](generator/overrides/rules.yaml)。

公开规则不包含个人 NAS 域名、账号、节点、订阅令牌或用户私有规则。个人规则与用户新增远程集由消费方保存，放入路由定义的对应插入位置；规则库更新不能覆盖它们。

## 如何生产

构建需要 Go 1.26.2 或更高版本以及 Git。在仓库根目录可运行以下命令。

```bash
cd generator
test -z "$(gofmt -l *.go)"
go test -race ./...
go vet ./...
go run . build       # 按 sources.lock.json 固定来源重建 ../dist
go run . check       # 校验现有 ../dist，并验证 YAML/MRS 实际匹配
go run . update      # 解析最新上游提交，验证成功后更新锁文件和 ../dist
bash -n publish.sh
```

`build` 不追踪滚动分支；本地缓存缺失时按固定提交下载并检查哈希。缓存位于 `generator/.cache/`，不进入 Git 或 Release。`update` 对同一仓库/分支只解析一次提交，避免一次构建混用不同快照。

生产流程：

1. 固定来源仓库、提交和路径，验证 HTTPS 下载、大小与内容 SHA-256。
2. 严格解析非空 YAML payload，拒绝非字符串、错误域名/CIDR、混合类型及低于最低条数的输入。
3. 应用补充与排除，规范化、排序和去重，保留精确域名/后缀以及 IPv4/IPv6 语义。
4. 生成可读 YAML，再将 domain/ipcidr 编译 MRS；classical 使用 YAML。固定内核与当前 Android 基线相同：`chen08209/Clash.Meta@70f0570405c3c2c47bb113b88db95006d239b346`。
5. 用固定内核分别验证全 YAML 与 MRS＋classical YAML 的首个命中集合和出口。样例覆盖应用进程、STUN 域名和目的端口、平台与国内域名重叠、延迟 DNS 与已知 IP、私网、IPv6、个人及远程例外和兜底。
6. 生成统一 schema 1 清单 `manifest-v1.json` 与路由 `routing-v1.json`，记录内核、生成器和文件的类型、条数、大小、SHA-256；版本号由清单完整内容计算。全部验证成功后原子替换 `dist/`；失败保留原产物。

修正规则应编辑来源或修订输入，再重新生成，不手改 `dist/`。新增类别还需要配置其路由位置和匹配样例。格式约束见 [mihomo 规则集合文档](https://wiki.metacubex.one/config/rule-providers/)。

版本号为 `rules-<24 位内容哈希>`，由实际产物、schema、生成器及内核版本决定。固定输入重复生成结果相同。仅上游提交推进、所选规则内容不变时不另发新版本；已发布版本保留发布时的来源锁。复现某个 Release 时，使用该标签的生成代码和 Release 随附的 `sources.lock.json`，将锁文件放回 `generator/` 后执行 `build`。

## 最终产物如何使用

本地消费只需 `dist/`。`manifest-v1.json` 的 `path` 是相对 `dist/` 的路径，`asset` 是该文件在 GitHub Release 中的名称；Release 资产是平铺的，不能把 `yaml/` 或 `mrs/` 目录拼入下载 URL。

现有 mihomo 配置可直接引用下载好的文件，例如：

```yaml
rule-providers:
  chat-domain:
    type: file
    behavior: domain
    format: mrs
    path: ./dist/mrs/chat-domain.mrs
  chat-ip:
    type: file
    behavior: ipcidr
    format: mrs
    path: ./dist/mrs/chat-ip.mrs
rules:
  - RULE-SET,chat-domain,PROXY
  - RULE-SET,chat-ip,PROXY,no-resolve
```

这只是聊天类别的引用示例，需要消费方已有 `PROXY` 节点组。应用直连集合使用 `path: ./dist/yaml/app-direct.yaml`、`behavior: classical`、`format: yaml`，引用为 `RULE-SET,app-direct,DIRECT`；应用代理集合使用 `path: ./dist/yaml/app-proxy.yaml`，引用为 `RULE-SET,app-proxy,PROXY`。完整路由顺序见 [dist/routing-v1.json](dist/routing-v1.json)。路由 JSON 是供客户端组装的数据契约，不是完整 Clash 配置；domain/ipcidr 的 YAML 和 MRS 表示相同规则，classical 只提供 YAML。

Android 与桌面消费端代码的对应契约：

1. Android 和桌面统一入口为 `https://github.com/zerovoxxx/AKClash-rules/releases/latest/download/manifest-v1.json`（`schema_version: 1`）；校验或网络错误保留既有有效缓存。
2. 读取清单中的 `version` 后，固定从 `https://github.com/zerovoxxx/AKClash-rules/releases/download/<version>/<asset>` 获取该版本所需文件，不逐个追踪 latest。
3. 检查支持的 schema、固定仓库、类型、大小、SHA-256 和路由引用，候选版本全部通过后再切换；失败继续使用上一有效版本。
4. 客户端运行时每 30 分钟检查，支持手动刷新。domain/ipcidr 下载 MRS，classical 下载 YAML，均由应用校验并通过 file Provider 交给内核。

已有集合中的规则内容修改不需要再次升级已支持该格式的客户端；新的 schema、集合格式或执行能力仍需要适配。哈希用于完整性检查，不等同于独立的发布者签名。

## 自动验证与发布

工作流在 PR、main 推送、手动触发时检查；每日 UTC 22:23（北京时间 06:23）尝试更新上游。GitHub 定时任务可能延迟，不是实时更新保证。

检查顺序为测试/静态检查 → 按提交中的锁重建并比对基线 → 非 PR 更新来源 → 再次重建核对一致性 → 上传产物 → 发布。发布脚本还需要 Python 3.9+ 和 GitHub CLI，CI 使用仓库自带的 `GITHUB_TOKEN`。

发布先验证清单及所有文件哈希，再创建 draft Release；清单和所有资产全部上传成功后才设为公开和 latest。失败保留 draft，不替换公开版本；已有版本核对清单后退出，不覆盖公开资产。执行结果可在仓库 [Actions](https://github.com/zerovoxxx/AKClash-rules/actions) 查看。

生成器代码按 [GPL-3.0](LICENSE) 分发；规则数据保留各自上游许可和来源，见 [来源与许可说明](generator/licenses/NOTICE.md)。许可证和来源锁随每个规则版本一起交付。
