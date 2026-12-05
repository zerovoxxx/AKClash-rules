# 2026-12-05 分流审计与非预期直连修复

旧规则把 Apple、Microsoft 等整棵域名树，以及国内库中的部分外国后缀和海外服务送往 DIRECT。只有域名的连接也可能在 IP 分类阶段触发本地 DNS 查询。WebRTC 还可直接向国内公网 IP 发送 STUN 请求，绕过域名规则。本次按实际首命中集合修复这些路径，同时保留中国区下载、私网访问和个人覆写的优先级。

## 数据库与产物

| 项目 | 审计开始时的工作区 | 客户端扩充后 |
| --- | --- | --- |
| MetaCubeX/meta-rules-dat 的 `meta` revision | `3183259a6636ad3ab4623917d6b01f42ad443aaf` | `54d457cd387fbc64e10b66266406389a669c8156` |
| 上游提交时间（UTC） | 2026-09-16 00:40:07 | 2026-12-04 11:11:24 |
| 锁定的 YAML 来源 | 18 | 20 |
| `manifest-v1.json` 的 version | `rules-0e984aa58180ed4ca7330943` | `rules-f239e997f5aa8dca6e9f844e` |
| 路由回归用例 | 106 | 283 |

首轮审计通过 `update` 从同一提交获取全部 20 份输入，本轮客户端扩充沿用这份来源锁。首轮新增的 `apple-cn` 有 165 条，`microsoft-cn` 有 189 条，均为 domain，最低条数各为 100。原有 18 份输入中，14 份的内容哈希发生变化。上游 `geo/geosite/cn.yaml` 由 111,021 条变为 110,177 条，应用本地 37 条排除后得到 110,140 条。`geo/geoip/cn.yaml` 由 9,647 条变为 5,402 条，生成包与新输入条数一致。表中旧工作区已含 `browserleaks.com` 排除及其回归用例。[旧上游提交](https://github.com/MetaCubeX/meta-rules-dat/commit/3183259a6636ad3ab4623917d6b01f42ad443aaf) · [本次上游提交](https://github.com/MetaCubeX/meta-rules-dat/commit/54d457cd387fbc64e10b66266406389a669c8156) · [来源锁](../generator/sources.lock.json)

## 高优先级修复

### Apple 和 Microsoft 平台直连

`platform-direct-domain` 由两个中国区来源构建。原有的 11 条整域直连补充均已删除，包括 `+.apple.com`、`+.icloud.com`、`+.icloud-content.com`、`+.mzstatic.com`、`+.aaplimg.com`、`+.cdn-apple.com`、`+.digicert.com`、`+.microsoft.com`、`+.microsoftonline.com`、`+.office.com`、`+.office365.com`。[Apple 中国区源](https://github.com/MetaCubeX/meta-rules-dat/blob/54d457cd387fbc64e10b66266406389a669c8156/geo/geosite/apple-cn.yaml) · [Microsoft 中国区源](https://github.com/MetaCubeX/meta-rules-dat/blob/54d457cd387fbc64e10b66266406389a669c8156/geo/geosite/microsoft%40cn.yaml)

从 Apple 源精确排除 OAuth CDN 主机 `appleid.cdn-apple.com`，以及 Siri / Apple Intelligence 的 `guzzoni.apple.com`、`guzzoni.smoot.apple.com`、`guzzoni-apple-com.v.aaplimg.com`、`probe.siri.apple.com`、`seed.siri.apple.com`、`seed-sequoia.siri.apple.com`、`seed-swallow.siri.apple.com`。其中 `guzzoni-apple-com.v.aaplimg.com` 还会命中国内库的 `+.aaplimg.com`，因此在 `proxy-domain` 前置这一主机的精确代理规则。[国内域名上游](https://github.com/MetaCubeX/meta-rules-dat/blob/54d457cd387fbc64e10b66266406389a669c8156/geo/geosite/cn.yaml)

| 实测目的域名 | 第一命中 | 出口 |
| --- | --- | --- |
| `swscan.apple.com`、`store.apple.com`、`download.microsoft.com`、`officecdn.microsoft.com` | `platform-direct-domain` | DIRECT |
| `icloud.com`、`apple.com`、`microsoft.com`、`office.com` | `MATCH` | Proxy |
| `appleid.apple.com`、`appleid.cdn-apple.com`、`login.microsoftonline.com`、`mask.icloud.com`、`guzzoni.apple.com`、`ocsp.digicert.com` | `MATCH` | Proxy |
| `guzzoni-apple-com.v.aaplimg.com`、`itunes.apple.com`、`cn.bing.com` | `proxy-domain` | Proxy |

原有 iTunes 精确项 `hls.itunes.apple.com`、`itunes.apple.com`、`itunes.com` 和后缀 `+.bing.com`、`+.live.com`、`+.microsofttranslator.com`、`+.windows.com`、`+.windows.net` 继续在 `proxy-domain` 优先匹配。

### IP 分类与本地 DNS

`chat-ip`、`platform-direct-ip`、`cn-ip` 与 `private-ip` 均使用 `no_resolve: true`。四者只比较连接元数据中已有的目的地址，避免为了分类查询本地 DNS 后，因污染答案或 CloudFront 中国 PoP 与中国网段重叠而误选 DIRECT。

| 输入（无更早应用或个人规则） | 第一命中 | 出口 |
| --- | --- | --- |
| 未列名域名，仅在调用解析器时才会返回 Telegram、Apple、中国 IPv4/IPv6 或私网地址 | `MATCH` | Proxy |
| 裸 IP `91.108.56.1` | `chat-ip` | Proxy |
| 裸 IP `223.5.5.5`、`2400:3200::1` | `cn-ip` | DIRECT |
| 裸 IP `17.1.2.3` | `platform-direct-ip` | DIRECT |
| 未列名域名，连接元数据已带 `223.5.5.5` | `cn-ip` | DIRECT |

### STUN、WebRTC 与泄露检测站

`proxy-domain` 前置 `stun.miwifi.com`、`stun.chat.bilibili.com`、`stun.qq.com` 三个精确域名，以覆盖任意目的端口。`app-proxy` 增加 `DST-PORT,3478`、`DST-PORT,5349`、`DST-PORT,19302`。端口规则对 TCP 和 UDP 都生效，同一端口上的其他协议流量也按这个顺序分流。私网、个人规则、远程集和 `app-direct` 均优先于 `app-proxy`。

| 实测连接 | 第一命中 | 出口 |
| --- | --- | --- |
| UDP 到 `120.92.65.242:3478`、`124.222.142.19:3478` | `app-proxy` | Proxy |
| UDP 或 TCP 到 `120.92.65.242:5349`，UDP 到 `124.222.142.19:19302` | `app-proxy` | Proxy |
| UDP 到 `stun.qq.com:3478` | `app-proxy` | Proxy |
| UDP 到三个 STUN 域名的 443 端口 | `proxy-domain` | Proxy |
| UDP 到 `192.168.1.1:3478` | `private-ip` | DIRECT |
| UDP 到 `120.92.65.242:3479` | `cn-ip` | DIRECT |

`cn-domain.remove` 保留 `+.browserleaks.com`，并排除 `+.whoami.akamai.net`、`+.whatismyip.com`、`+.myip.la`、`+.ifconfig.cc`、`+.checkip.pw`、`+.webrtc.win`。这七个检测域名的回归用例均命中 `MATCH`，出口为 Proxy。

## 中优先级修复

### 国内域名库的后缀与海外服务

以下排除作用于 `cn-domain` 中对应后缀。宽泛后缀分别用 `aka.ms`、`1drv.ms`、`nyti.ms`、`bx.in.th` 等子域验证，海外服务逐个验证主域。用例均落到 `MATCH,Proxy`。

| 排除原因 | 移除的上游规则 |
| --- | --- |
| 裸 TLD 和外国二级后缀会将无关站点直连 | `+.ms`、`+.in.th`、`+.com.fi`、`+.com.mp`、`+.com.tv`、`+.go.cc`、`+.full`、`+.wang` |
| 国际 AI、区域服务、受限内容或分发域名 | `+.minimax.io`、`+.qoder.com`、`+.qoder.ai`、`+.bilibili.tv`、`+.pikpak.me`、`+.pikpakdrive.com`、`+.tiktokrow-cdn.com`、`+.rarbg.to`、`+.sci-hub.ee` |
| 海外交易服务 | `+.binancezh.kim`、`+.binancezh.link`、`+.huobi.io`、`+.gateweb3.io`、`+.web3gate.io` |
| 海外及共享基础服务的整域直连 | `+.play-analytics.com`、`+.akamai.com`、`+.trellocdn.com`、`+.images-amazon.com`、`+.bstatic.com`、`+.gandi.net`、`+.adobesc.com`、`+.agora.io` |

上游 `geosite/gfw` 中有九个金融或资讯后缀也受 `+.cn` 覆盖。`proxy-domain` 在国内域名之前匹配 `+.bloomberg.cn`、`+.schwab.com.cn`、`+.futu.cn`、`+.futubull.cn`、`+.longportapp.cn`、`+.openapi.longbridge.cn`、`+.openapi-trade.longbridge.cn`、`+.openapi-quote.longbridge.cn`、`+.tigerbbs.cn`。九个主机及子域样例 `www.futu.cn` 均走 Proxy，`www.longbridge.cn` 仍命中 `cn-domain` 直连。[同一 revision 的 GFW 清单](https://github.com/MetaCubeX/meta-rules-dat/blob/54d457cd387fbc64e10b66266406389a669c8156/geo/geosite/gfw.yaml)

### Claude 桌面进程

`app-proxy` 显式列出 `PROCESS-NAME,Claude`、`PROCESS-NAME,Claude.exe` 和 `PROCESS-NAME-REGEX,^Claude Helper.*`。Android 和 Claude Code 沿用已有条目。对 `Claude`、`Claude.exe`、`Claude Helper`、`Claude Helper (Renderer)`、`Claude Helper (Plugin)` 五个进程分别验证了六种目的地。访问 `claude.ai`、`api.anthropic.com`、`appleid.apple.com`、`api.deepseek.com`、`8.8.8.8` 均由 `app-proxy` 代理，访问 `192.168.1.1` 由 `private-ip` 直连。进程 `Other Claude Helper` 访问 DeepSeek 时仍命中 `ai-cn-domain`。

### 海外 AI 官方客户端与 CLI

本轮在 `app-proxy.add` 增加 12 条精确进程规则和 1 条辅助进程正则，覆盖下表的五个客户端。该包由 12 条增至 25 条，其中 22 条匹配进程，3 条匹配目的端口。

| 客户端 | 新增进程名或 Android 包名 |
| --- | --- |
| OpenAI Codex CLI 和桌面端 | `codex`、`codex.exe`、`Codex`、`Codex.exe`，以及正则 `^Codex Helper.*` |
| Google Gemini Android | `com.google.android.apps.bard` |
| xAI Grok Android 和 CLI | `ai.x.grok`、`grok`、`grok.exe` |
| Perplexity Android 和桌面端 | `ai.perplexity.app.android`、`Perplexity`、`Perplexity.exe` |
| Microsoft Copilot Android | `com.microsoft.copilot` |

新增 61 条回归用例。12 个精确名称以及 `Codex Helper`、`Codex Helper (Renderer)`、`Codex Helper (Plugin)` 分别覆盖四种目的地。厂商海外域名、`api.deepseek.com` 和裸 IP `8.8.8.8` 均命中 `app-proxy → Proxy`，内网 `192.168.1.1` 均命中 `private-ip → DIRECT`。负例 `Other Codex Helper` 访问 DeepSeek 命中 `ai-cn-domain → DIRECT`，验证了正则的起始锚点。

## 个人服务器清理

公共 `platform-direct-ip` 仅保留 Apple 的 `17.0.0.0/8`。移除原 sgp-a 的 `43.160.230.129/32` 后，SSH 访问该地址默认命中 `MATCH,Proxy`。需要直连时可在消费端添加 `IP-CIDR,43.160.230.129/32,DIRECT,no-resolve`，同一连接便由 `personal` 直连。邻接地址 `43.160.230.130` 的默认出口为 Proxy。

## 生成结果与验证

清单与路由均为 schema 1。13 个包沿用既有 ID 和格式，16 个路由条目保持原有先后顺序，出口为 DIRECT 和 Proxy。条数按清单中的 YAML payload 统计，对应的 MRS 清单条数相同。[产物清单](../dist/manifest-v1.json) · [有序路由](../dist/routing-v1.json)

| 包 ID | 更新前 | 本次 |
| --- | ---: | ---: |
| `private-domain` | 130 | 132 |
| `private-ip` | 18 | 28 |
| `app-direct` | 11 | 11 |
| `app-proxy` | 6 | 25 |
| `ai-cn-domain` | 117 | 135 |
| `ai-proxy-domain` | 84 | 110 |
| `chat-domain` | 21 | 21 |
| `proxy-domain` | 1,224 | 1,247 |
| `platform-direct-domain` | 11 | 346 |
| `cn-domain` | 111,020 | 110,140 |
| `chat-ip` | 12 | 12 |
| `platform-direct-ip` | 2 | 1 |
| `cn-ip` | 9,647 | 5,402 |

Fixture 可选字段 `dst_port`（uint16）和 `network`（`tcp` / `udp`）传入固定内核的连接元数据。省略网络沿用 TCP，未知网络会报错。单元测试使用实际 NETWORK 和 DST-PORT 规则检验元数据，也检查所有内置 IP 分类均启用 `no_resolve`。路由回归同时断言首个集合和出口。[匹配实现](../generator/bundle.go) · [单元测试](../generator/rules_test.go) · [回归用例](../generator/fixtures/routing.json)

首轮审计的七项验证均通过。`go run . update` 和按锁重建各生成 `rules-0436c2a8b1814ff275427158`，当时的 222 条用例在两种格式下均通过，30 个输出文件的哈希逐一相同。

本轮客户端扩充的六项验证均在 `generator/` 下执行，环境为 Go 1.27.4、darwin/arm64，退出码均为 0。

| 命令 | 实际结果 |
| --- | --- |
| `test -z "$(gofmt -l *.go)"` | 通过，所有 Go 文件格式正确 |
| `go test -race ./...` | `ok github.com/zerovoxxx/AKClash-rules/generator 2.204s` |
| `go vet ./...` | 通过，无诊断 |
| `go run . build` | 按来源锁生成 `rules-f239e997f5aa8dca6e9f844e`，清单列出 29 个文件，283 条用例在两种格式下均通过 |
| `go run . check` | `PASS rules-f239e997f5aa8dca6e9f844e: 29 artifacts; 283 routing cases in YAML and MRS` |
| `bash -n publish.sh` | 通过，发布脚本语法正确 |

与本轮开始时逐文件比对，`dist/` 的 30 个文件中有两处内容变化，即 `yaml/app-proxy.yaml` 和 `manifest-v1.json`。新清单的 SHA-256 为 `1db3867232c88289c2908daf576aa437509755f2e316646a4fb3ab0dd2f1d4e1`。`generator/sources.yaml` 与两份 `sources.lock.json` 的 SHA-256 各自与本轮开始时一致，20 份锁定输入的哈希与字节数也通过复核。`check` 在全 YAML 和 MRS 加 classical YAML 两条消费路径上共核对 566 组首命中与出口。
