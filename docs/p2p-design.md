# nptunnel P2P 打洞方案设计

> 状态：设计稿（未实现）
> 适用版本：v0.4.0 起
> 相关代码：`internal/protocol`、`internal/server`、`internal/client`、`internal/config`
> 约束：**不引入任何第三方依赖**，全部使用 Go 标准库实现

---

## 1. 背景与现状

### 1.1 当前架构：纯中转

nptunnel 目前是 **frp 式的纯中转（relay）架构**，所有业务流量都经服务端转发：

```
公网用户 --TCP--> [server:remote_port]
                      |
                      | 1. Accept 用户连接，放入 pending 队列
                      | 2. 经控制连接下发 open_tunnel
                      v
                  [client] --3. 反向新建数据连接 new_conn--> [server]
                      |                                        |
                      |                                        | 4. 与 pending 用户连接配对
                      v                                        v
                  内网服务 <---------- 5. 双向原始字节流转发 ----------> 公网用户
```

关键代码路径：

| 环节 | 位置 |
|---|---|
| 用户连接接入、入队、下发 `open_tunnel` | `internal/server/tcp.go:tcpAcceptLoop` |
| 客户端反向建连、`new_conn` 握手 | `internal/client/tcp.go:openDataConn` |
| 配对与双向转发 | `internal/server/tcp.go:serveDataConn` |
| UDP 中继（同一模式） | `internal/server/udp.go`、`internal/client/udp.go` |

### 1.2 结论

**当前不支持 P2P 打洞。** 全仓库无任何 `p2p` / `stun` / `punch` / `visitor` 相关实现（已全量检索确认）。数据面 100% 经过服务端，服务端带宽是硬瓶颈。

---

## 2. 目标与非目标

### 2.1 目标

- 在 NAT 环境允许时，让 **两个 nptunnel 客户端之间建立直连**，业务流量不再经过服务端。
- 打洞失败时 **自动、无感回退** 到现有中继路径，功能不退化。
- 保持现有配置与用法的向后兼容：老配置不改也能跑，老客户端不受影响。
- **依赖零增长**：不引入任何第三方库，仍只有 `golang.org/x/sys` 与 `go-toml`。

### 2.2 非目标（重要，先说清楚）

**「公网普通用户 ↔ 内网服务」不可能 P2P。** 原因是原理性的，不是实现难度问题：

- 公网用户是浏览器 / SSH 客户端 / RDP 客户端等**通用 TCP/UDP 客户端**，它既不懂 nptunnel 协议，也无法配合做打洞所需的「双方同时发包」协调。
- 打洞必须两端都能主动向对方发包。通用客户端只会连 `server:port`，没有第二条腿。

因此 P2P 的适用场景只能是 **两端都运行 nptunnel**：

| 场景 | 是否可行 | 说明 |
|---|---|---|
| 我的笔记本 ↔ 家里的 NAS，互传大文件 | 可行 | 两端都是 nptunnel 客户端 |
| 我的笔记本 ↔ 公司内网机器，SSH/RDP | 可行 | 同上 |
| 公网任意浏览器 ↔ 家里 NAS 的 Web | **不可行** | 浏览器无法打洞，只能走中继 |
| 公网任意 SSH 客户端 ↔ 内网机器 | **不可行** | 同上 |

这与 frp 的 `xtcp` 定位一致：**P2P 是给「自己人」用的高速通道，公开服务仍走中继。**

---

## 3. 方案选型

### 3.1 拓扑：新增 visitor（访问端）模式

引入两个新角色（均复用现有 `nptunnel-client` 二进制，不新增二进制）：

- **Provider（服务提供端）**：拥有内网服务的 nptunnel 客户端，注册一条 `xtcp` 隧道。
- **Visitor（访问端）**：另一台机器上的 nptunnel 客户端，在本地监听一个端口，本机应用连这个端口即可访问 provider 的服务。

```
                                    [server]
                                        |
              (1) 注册 xtcp 隧道        |        (2) 请求访问
        [provider client] -------------+------------- [visitor client]
              |                                          |
              |            (3) 交换公网端点               |
              |<---------------------------------------->|
              |                                          |
              |===== (4) UDP 打洞 + 自研可靠层直连 =======>|
              |                                          |
          内网服务 <--- 复用流 ---  本机应用 127.0.0.1:bind_port

              \____ (5) 打洞失败则回退到服务端中继 ____/
```

### 3.2 打洞协议：UDP 打洞

| 方案 | 采纳 | 理由 |
|---|---|---|
| **UDP 打洞** | ✅ | 成功率最高；NAT 对 UDP 映射的保持策略更宽松；不受 TCP 状态机限制 |
| TCP 同时打开 | 备选 | 纯标准库即可拿到真 TCP、无需可靠层，但仅在全锥/受限锥 NAT 且双方都支持 `SO_REUSEADDR` 时可行，成功率显著低 |

主路径选 UDP 打洞，代价是必须自研可靠层（见 3.3）。TCP 同时打开作为 **M3 的可选补充路径**（用于 UDP 出站被封的环境），不作为主路径。

### 3.3 可靠传输：自研（不引入第三方依赖）

QUIC / KCP 都是第三方库，按约束排除。改为 **纯标准库自研一套最小传输栈**：

```
应用连接 (net.Conn)
   |
   v
[复用层 mux]       自研：流 ID、开/关流、数据帧、背压          ~400 行
   |
   v
[crypto/tls]       标准库：TLS 1.3，自签证书 + 令牌校验        ~150 行
   |
   v
[可靠层 rconn]     自研：ARQ（序号/ACK/重传/RTO/滑窗/拥塞控制） ~1000 行
   |
   v
[UDP socket]       打洞得到的 net.PacketConn（已与对端连通）
```

分层职责：

| 层 | 提供 | 为什么需要 |
|---|---|---|
| **rconn** | 在丢包/乱序/重复的 UDP 上提供**可靠、有序的字节流**（`net.Conn` 语义） | UDP 打洞只给了「能收发报文」，TCP 隧道需要字节流 |
| **crypto/tls** | 加密与对端身份校验 | P2P 是公网直连，明文传输不可接受；TLS 1.3 由标准库提供，零第三方依赖 |
| **mux** | 一条底层连接上复用多条应用连接 | 避免每条应用连接都做一次打洞 + 握手 |

**关键设计点：`crypto/tls` 可以直接跑在自研的 rconn 之上。** TLS 只要求底层是可靠有序的 `io.ReadWriter`，不关心底下是 TCP 还是自研可靠层。这样我们用**标准库的、经过审计的** TLS 实现拿到加密，而不必手写密码学协议——手写密码学是本方案必须规避的风险。

> 说明：分层顺序是「rconn → TLS → mux」，即先加密再复用，避免每条流各做一次 TLS 握手。

### 3.4 安全默认：默认关闭

- 客户端配置新增全局开关 `p2p_enabled`，**默认 `false`**。
- 不显式开启时，行为与现在完全一致（全走中继），升级不会导致真实 IP 在无感知情况下暴露。
- 原因：P2P 直连会让 visitor 看到 provider 的真实公网 IP，这是打洞的固有代价，应由用户显式接受。

---

## 4. 总体设计

### 4.1 配置设计

**服务端 `server.toml`** 新增：

```toml
# P2P 端点探测端口（UDP）。客户端打洞前用它探测自己的公网映射地址。
p2p_probe_port = 7003
```

**客户端 `client.toml`** 新增全局开关：

```toml
# 是否允许本机参与 P2P 打洞（默认 false，开启后对端可见本机真实公网 IP）
p2p_enabled = false
```

**新增隧道类型 `xtcp`**（provider 侧）：

```toml
[[tunnels]]
name = "nas"
type = "xtcp"            # 新增：P2P 隧道
local_ip = "127.0.0.1"
local_port = 5000
# 注意：xtcp 不占用服务端公网端口，无需 remote_port
```

**新增 `[[visitors]]` 段**（visitor 侧）：

```toml
[[visitors]]
name = "nas-access"
provider = "home-nas"     # provider 客户端的 name
tunnel = "nas"            # provider 注册的 xtcp 隧道名
bind_addr = "127.0.0.1"   # 本地监听地址
bind_port = 6000          # 本地监听端口，本机应用连这里
fallback = true           # 打洞失败时是否回退到服务端中继（默认 true）
```

配置校验要点：

- `xtcp` 类型不要求 `remote_port`（现有校验会拒绝，需放宽）。
- `p2p_enabled = false` 时，`xtcp` 隧道与 `[[visitors]]` 应给出明确告警（配置了但不会生效）。
- `[[visitors]]` 的 `bind_port` 不得与客户端面板端口冲突。

### 4.2 协议扩展

在 `internal/protocol` 新增控制消息类型（沿用现有 JSON `Message` 帧，`KindControl`）：

| 消息 | 方向 | 载荷 | 说明 |
|---|---|---|---|
| `p2p_capable` | client → server | 随 `hello` 附带 | 能力位，标识客户端支持 P2P |
| `visitor_req` | visitor → server | `provider`, `tunnel` | 请求访问某个 provider 的 xtcp 隧道 |
| `visitor_ack` | server → visitor | `ok`, `session`, `error` | 分配会话 ID，或返回失败原因 |
| `p2p_start` | server → provider | `session`, `visitor_name` | 通知 provider：有 visitor 要打洞 |
| `p2p_endpoint` | server → 双方 | `session`, `peer_addr` | 下发对端的公网映射地址（含端口预测候选） |
| `p2p_result` | 双方 → server | `session`, `ok`, `mode` | 上报打洞结果（`direct` / `relay`），用于统计与回退决策 |
| `p2p_relay` | server → provider | `session` | 通知走回退中继路径 |

新增帧类型（P2P 打洞阶段使用，与业务数据面共用探测 socket）：

| Kind | 说明 |
|---|---|
| `KindP2PProbe` | 打洞探测包：`[8 字节 session][1 字节 阶段]`，用于「打洞」与「保活」 |

打洞成功后的业务数据不再使用上述 Kind —— 全部交给 `internal/transport` 的可靠层自行封装（见 4.6）。

### 4.3 端点发现（内置 STUN）

服务端新增一个 UDP 监听（`p2p_probe_port`，默认 7003），充当**内置 STUN**。不依赖任何外部 STUN 服务，符合项目自包含风格，且纯标准库即可实现。

流程：

1. 双方各自创建**一枚专用 UDP socket**（`net.ListenUDP`，端口随机）——注意必须是后续真正用于 P2P 的那一枚 socket。
2. 向服务端 `p2p_probe_port` 发送探测包。服务端把**观测到的源地址**回给客户端。
3. **NAT 类型判定**：客户端从同一 socket 向服务端的两个不同端口各发一次探测，比较两次观测到的映射端口：
   - 两次一致 → 锥形 NAT（全锥/受限锥），打洞成功率高。
   - 两次不同 → 对称 NAT，打洞大概率失败；可尝试端口预测，但预期走回退。
4. 服务端把双方观测到的地址（对称 NAT 时附上端口预测候选列表）经控制连接交换给对端。

### 4.4 打洞与建连时序

```
provider                server                 visitor
   |                      |                       |
   |-- hello (p2p_capable)->|                       |
   |<- hello_ack ----------|                       |
   |                      |<-- visitor_req --------|
   |<- p2p_start ---------|---- visitor_ack ------>|
   |                      |                       |
   |--[UDP 探测]--------->|<--------[UDP 探测]----|     (双方各自探测映射地址)
   |<- p2p_endpoint ------|---- p2p_endpoint ---->|     (交换对端地址)
   |                      |                       |
   |==== 同时向对端发包（打洞）====>|<==== 同时发包 =====|
   |                      |                       |
   |<=== 可靠层握手（rconn）===>|<=== 可靠层握手 =====>|
   |<=== TLS 握手（令牌校验）===>|<=== TLS 握手 =======>|
   |                      |                       |
   |<==== 业务数据（mux 流）=====================>|
   |                      |                       |
   |-- p2p_result(ok=direct) --->|<--- p2p_result -|
```

要点：

- **必须同时发包**。两端收到 `p2p_endpoint` 后各自启动一个短定时器（建议 100ms 内）后开始对打，避免一方先发导致对端 NAT 尚未开孔。
- **角色固定**：provider 作服务端角色（等待 rconn/TLS 握手），visitor 作客户端角色（主动发起）。角色固定可避免握手竞争。
- **重试**：打洞阶段建议重试 3~5 轮，每轮间隔 200ms，总预算 3~5 秒；超时则判定失败。

### 4.5 安全握手（crypto/tls，标准库）

TLS 强制需要证书，而 P2P 场景没有可信任的证书链。方案：

- provider 侧为每个会话生成**自签证书**（`crypto/ecdsa` + `crypto/x509`，均为标准库）。
- visitor 侧设置 `InsecureSkipVerify: true`，但用 `VerifyPeerCertificate` 回调做**令牌校验**：
  - 双方共享密钥 = `HMAC(用户 token, session_id)`（session_id 由服务端分配且两端一致）。
  - provider 在证书的自定义扩展或 `ServerName` 中带上 `HMAC(共享密钥, nonce)`；visitor 在回调中校验。
- ALPN 固定为 `nptunnel-p2p/1`，用于协议版本区分与防止误连。

这样即使打洞被中间人抢占端口，也无法通过校验（没有 token 算不出 HMAC）。**注意：只使用标准库的密码学原语（`crypto/tls`、`crypto/hmac`、`crypto/ecdsa`、`crypto/x509`），不自行设计密码学协议。**

### 4.6 传输栈详细设计

#### 4.6.1 可靠层 rconn（`internal/transport/rconn.go`）

在打洞后的 UDP socket 上实现一个 `net.Conn`：

**报文头**（固定 24 字节，全部大端）：

| 字段 | 字节 | 说明 |
|---|---|---|
| `session` | 4 | 会话 ID，用于区分同一 socket 上的多个会话 / 丢弃串扰包 |
| `cmd` | 1 | `push` / `ack` / `wask`（窗口探测）/ `ping` |
| `seq` | 4 | 数据包序号 |
| `ack` | 4 | 累计确认号 |
| `wnd` | 2 | 接收窗口剩余空间 |
| `una` | 4 | 发送方未确认起点（用于 RTT 计算） |
| `ts` | 4 | 时间戳（毫秒，用于 RTT/RTO 估计与保活） |

**核心机制**：

- **发送队列**：待发数据切成 ≤ MTU 的分片（建议 1200 字节，避免 IP 分片），按 seq 排队。
- **滑动窗口**：发送窗口受「对端通告窗口」与「拥塞窗口」双重约束。
- **重传**：RTO 触发重传；收到 3 个重复 ACK 触发快速重传（不等 RTO）。
- **RTO 估计**：与 TCP 同款 SRTT/RTTVAR 平滑算法（Jacobson/Karels），`RTO = SRTT + 4*RTTVAR`，并设最小/最大值。
- **拥塞控制**：实现最简版 Reno（慢启动 + 拥塞避免 + 快速恢复）。**不做拥塞控制会在公网造成丢包雪崩**，因此这是必需项而非可选项。
- **保活**：空闲时定期发 `ping`，维持 NAT 映射不老化（见 4.8）。
- **超时判定**：连续 N 次重传无 ACK 则判定连接死亡，交由上层重建或降级。

**明确不做的**（控制复杂度，避免过度设计）：

- 不做选择性确认（SACK），用累计 ACK。
- 不做 BBR 等高级拥塞控制。
- 不做分片重组（上层 TCP 本身就是流）。

#### 4.6.2 复用层 mux（`internal/transport/mux.go`）

在 rconn（经 TLS 加密后）之上复用多条逻辑流：

**帧格式**（在 TLS 记录层之内）：`[4 字节流 ID][1 字节类型][长度][载荷]`

| 类型 | 说明 |
|---|---|
| `open` | 开流 |
| `data` | 流数据 |
| `close` | 关闭流（半关） |
| `reset` | 异常终止流 |
| `datagram` | 不可靠数据报（承载 UDP 隧道，见 4.7） |

**背压**：底层 rconn 的写是阻塞的（发送窗口满则阻塞），因此 mux 不需要复杂的每流窗口控制——写阻塞会自然传导到应用层，形成端到端背压。这是有意的简化。

**流的生命周期**：应用连接建立 → `open` → `data` 双向 → 任一侧关闭 → `close`；异常 → `reset`。

#### 4.6.3 安全层（`internal/transport/secure.go`）

薄封装：把 rconn 包成 `tls.Server` / `tls.Client`，提供自签证书生成与 `VerifyPeerCertificate` 令牌校验。

### 4.7 数据面

**TCP / RDP 隧道**：

- visitor 的本地监听端口 accept 到应用连接 → `mux.OpenStream()` → provider 侧 `AcceptStream()` → provider 拨号本地服务 → 双向 `io.Copy`。
- 一条应用连接 = 一条 mux 流，天然多路复用。
- 复用现有的 `protocol.TuneConn` / `PipeCounted` 统计口径，保证监控面板数字语义不变。

**UDP 隧道**：

- 用 mux 的 `datagram` 帧承载，**不走可靠重传**（UDP 语义本就不保证可靠，重传只会增加延迟且无意义）。
- 报文格式沿用现有 `KindUDP` 语义：`[4 字节 sessionID][UDP 数据]`，直接复用 `protocol.EncodeUDP` / `DecodeUDP`。
- 由于 rconn 是可靠有序的，`datagram` 帧走同一条连接会受队头阻塞影响。**缓解**：datagram 帧不做重传、不占可靠窗口，优先发送；极端场景下可接受轻微队头阻塞（M3 再评估是否需要独立通道）。

### 4.8 回退策略（关键：必须无感）

打洞是「尽力而为」，回退是「必须成功」。分层判定：

| 失败点 | 处理 |
|---|---|
| 服务端找不到 provider / provider 离线 | `visitor_ack` 直接返回错误，visitor 本地端口拒绝连接并记日志 |
| provider 侧 `p2p_enabled = false` | 服务端直接告知 visitor「对端未开启 P2P」，走回退中继 |
| 打洞超时（3~5s） | 双方上报 `p2p_result(ok=false)`，切换到中继 |
| rconn / TLS 握手失败 | 同上 |
| 直连建立后中途断开 | 重建打洞；再失败则降级中继，并记录「本会话已降级」避免反复重试打洞 |

**回退实现要复用现有中继代码**：中继路径下，provider 用现有 `new_conn` 反向建连机制连到服务端，visitor 也用同构的数据连接，服务端把两者配对转发。差别仅在于「用户侧」由「公网用户连接」变成「visitor 的数据连接」。

**对上层透明**：visitor 的本地监听 socket 始终存在、始终 accept，上层应用感知不到底下是直连还是中继。因此引入 **transport 抽象**：

```go
// internal/p2p 或 internal/visitor
type Transport interface {
    // Dial 为一次应用连接建立到 provider 的字节流通道
    Dial(ctx context.Context) (net.Conn, error)
    Mode() string // "direct" | "relay"
}
```

### 4.9 NAT 保活

打洞成功后，NAT 映射会因空闲而老化（通常 30~120s）。两处保活：

- **rconn 层**：空闲时发 `ping` 帧，间隔 15s（短于常见映射老化时间）。
- **打洞探测 socket**：在 rconn 建立前的空窗期，也需要定期向对端发探测包维持映射。

参考现有 `TuneConn` 的 keepalive 参数风格（`SetKeepAlivePeriod(30s)`），保持项目内一致性。

---

## 5. 模块与文件改动

| 文件 | 改动 | 规模估计 |
|---|---|---|
| `internal/transport/rconn.go` | **新增**：可靠 UDP 连接（ARQ） | ~1000 行 |
| `internal/transport/rconn_test.go` | **新增**：丢包/乱序/重复/重传/拥塞测试 | ~400 行 |
| `internal/transport/mux.go` | **新增**：流复用 | ~400 行 |
| `internal/transport/mux_test.go` | **新增**：流生命周期与并发测试 | ~250 行 |
| `internal/transport/secure.go` | **新增**：TLS 封装 + 自签证书 + 令牌校验 | ~150 行 |
| `internal/transport/sim.go` | **新增**：测试用丢包/延迟/乱序模拟链路 | ~150 行 |
| `internal/p2p/stun.go` | **新增**：端点探测、NAT 类型判定、端口预测 | ~300 行 |
| `internal/p2p/punch.go` | **新增**：打洞状态机、重试与超时 | ~300 行 |
| `internal/p2p/session.go` | **新增**：P2P 会话编排（打洞 → rconn → TLS → mux） | ~350 行 |
| `internal/protocol/protocol.go` | 新增消息类型常量、`p2p_capable` 字段、`KindP2PProbe` | ~40 行 |
| `internal/protocol/p2p.go` | **新增**：探测包编解码 | ~80 行 |
| `internal/server/p2p.go` | **新增**：UDP 探测端口、会话协调、端点交换、回退编排 | ~450 行 |
| `internal/server/server.go` | `hello` 能力位解析；`xtcp` 不监听公网端口 | ~40 行 |
| `internal/client/p2p.go` | **新增**：provider 侧打洞与监听 | ~350 行 |
| `internal/client/visitor.go` | **新增**：visitor 模式（本地监听 + transport 抽象 + 回退） | ~450 行 |
| `internal/client/client.go` | 启动 visitor 循环；`xtcp` 隧道分支 | ~50 行 |
| `internal/config/config.go` | 新字段 `p2p_enabled` / `p2p_probe_port`；`VisitorConfig`；`xtcp` 校验放宽 | ~150 行 |
| `internal/config/save.go` | 面板配置读写适配新字段 | ~30 行 |
| `internal/web/*` | 面板展示 P2P 会话（模式、对端地址、流量） | ~250 行 |
| `internal/e2e/e2e_test.go` | 新增 P2P 端到端与回退用例 | ~300 行 |
| `configs/*.example.toml` | 补充示例 | ~20 行 |
| `README.md` | 新增 P2P 章节与限制说明 | ~120 行 |

**合计约 5000 行新增**（其中传输层约 2700 行含测试）。这是一个大特性，需按里程碑分步交付。

---

## 6. 分阶段实施计划

### M1 — 传输层地基（可独立验证）

**范围**：只做 `internal/transport`，不碰 P2P。目标是在**模拟的丢包链路上**跑通一个可靠的 `net.Conn`。

- [ ] `rconn`：报文编解码、发送/接收队列、滑动窗口
- [ ] `rconn`：RTO 估计（SRTT/RTTVAR）、超时重传、快速重传
- [ ] `rconn`：最简 Reno 拥塞控制（慢启动/拥塞避免/快速恢复）
- [ ] `rconn`：`net.Conn` 接口完整实现（含读写超时、关闭语义）
- [ ] `mux`：开/关/重置流、数据帧、datagram 帧
- [ ] `secure`：自签证书生成、TLS 封装、令牌校验回调
- [ ] `sim`：测试链路模拟（丢包率/延迟/乱序/重复可配置）
- [ ] 测试：在 5%/10%/20% 丢包链路下验证吞吐与正确性；乱序/重复不破坏数据

**验收**：模拟链路（丢包 10%）下，通过 rconn+TLS+mux 传输 100MB 随机数据，内容逐字节一致，且无死锁/无内存泄漏。

### M2 — P2P 打通（MVP）

**范围**：TCP/RDP 隧道 P2P，单 visitor 对单 provider，回退到中继。

- [ ] 配置：`p2p_enabled`、`p2p_probe_port`、`xtcp` 类型、`[[visitors]]` 段与校验
- [ ] 协议：能力位 + 7 条新控制消息
- [ ] 服务端：UDP 探测端口（内置 STUN）+ 会话协调 + 端点交换
- [ ] 客户端：provider 侧打洞 + rconn/TLS 服务端角色
- [ ] 客户端：visitor 模式（本地监听 + 打洞 + 客户端角色 + 单流转发）
- [ ] 回退：打洞失败/握手失败 → 中继，且对上层透明
- [ ] 端到端测试：直连用例 + 强制回退用例

**验收**：两台分处不同 NAT 后的机器，`p2p_enabled = true` 时 `curl 127.0.0.1:6000` 能拿到 provider 内网服务内容；把 provider 的 `p2p_enabled` 改回 false 后功能不变（走中继）。

### M3 — 完整能力

- [ ] UDP 隧道 P2P（mux datagram 帧）
- [ ] 一条底层连接承载同一对 peer 的多条隧道
- [ ] NAT 类型判定 + 对称 NAT 端口预测
- [ ] 多地址并发打洞（多网卡 / IPv4+IPv6 同时尝试）
- [ ] TCP 同时打开作为补充路径（UDP 出站被封的环境）
- [ ] 监控面板展示 P2P 会话与模式（direct/relay 占比）
- [ ] 保活与断线重建

### M4 — 优化与收尾

- [ ] 打洞成功率优化与真实 NAT 环境矩阵测试
- [ ] 拥塞控制参数调优（弱网下的吞吐/延迟权衡）
- [ ] 性能对比：直连 vs 中继的吞吐/延迟基准
- [ ] 文档：README 章节、限制说明、常见失败原因排查
- [ ] 面板一键诊断（显示 NAT 类型与打洞可行性）

---

## 7. 测试方案

### 7.1 传输层测试（M1 重点，风险最高）

自研传输层的正确性必须靠**确定性模拟**来保证，不能只靠真实网络碰运气：

- **链路模拟器**（`internal/transport/sim.go`）：可控丢包率、延迟、抖动、乱序、重复、带宽限制。
- **正确性**：任意丢包/乱序/重复组合下，接收端字节流与发送端**逐字节一致**。
- **性能**：不同丢包率下的吞吐曲线；验证拥塞控制确实收敛而非雪崩。
- **边界**：空写、超大写、并发读写、半关闭、对端突然消失、长时间空闲后恢复。
- **压力**：`go test -race` 全程无竞态；长时间跑无 goroutine 泄漏。

### 7.2 P2P 集成 / 端到端

现有 `internal/e2e` 已能真实起 server + client + 回显服务，P2P 用例可复用该骨架：

- **直连用例**：同机起 provider 与 visitor（无 NAT，打洞必然成功），验证数据确实走直连而非中继——**断言方式**：读取 `p2p_result` 的 `mode` 字段，或断言服务端侧该隧道的字节计数为 0。
- **回退用例**：把 `p2p_enabled` 置 false（或人为阻断 UDP），验证仍能正常访问且 `mode = relay`。
- **中途断开用例**：直连建立后杀掉 provider，验证 visitor 能重建或降级，且不丢本地监听。

### 7.3 手工测试矩阵（必须真实 NAT 环境）

| NAT 组合 | 预期 |
|---|---|
| 全锥 ↔ 全锥 | 直连成功 |
| 全锥 ↔ 受限锥 | 直连成功 |
| 受限锥 ↔ 受限锥 | 大概率成功 |
| 端口受限锥 ↔ 端口受限锥 | 可能成功，需重试 |
| 对称 NAT ↔ 任意 | 大概率失败 → 回退中继 |
| 企业防火墙禁 UDP 出站 | 失败 → 回退中继 |

> 说明：项目自包含，不引入外部 STUN 服务，因此 NAT 类型判定基于服务端两个探测端口的映射端口对比，精度低于完整 STUN 分类，足以支撑「是否值得尝试打洞」的判断。

---

## 8. 风险与对策

| 风险 | 影响 | 对策 |
|---|---|---|
| **自研传输层有隐藏 bug**（最大风险） | 数据损坏 / 卡死 / 内存泄漏 | 确定性链路模拟测试（7.1）；`-race` 全程；先独立交付 M1 验证，再接入 P2P |
| 自研拥塞控制调不好 | 弱网下吞吐差或丢包雪崩 | 采用成熟算法（Reno + Jacobson RTO），不自行发明；参数留可调 |
| 对称 NAT 下打洞成功率低 | 用户预期落空 | 文档如实说明成功率依赖 NAT 类型；回退必须可靠；面板显示 NAT 类型帮助排查 |
| P2P 暴露 provider 真实 IP | 隐私/安全 | 默认关闭；配置注释与文档显著提示 |
| 打洞被中间人抢占 | 安全 | TLS 令牌校验（HMAC）兜底；ALPN 校验 |
| 手写密码学 | 严重安全漏洞 | **明确禁止**：只用标准库 `crypto/*`，不自行设计密码学协议 |
| 回退不透明导致体验退化 | 功能可用性 | transport 抽象 + 端到端回退用例；本地监听 socket 始终存活 |
| 老客户端遇到新协议消息 | 兼容性 | 未知消息类型当前已是「忽略并 debug 日志」（见 `clientReadLoop`），天然兼容；服务端按能力位决定是否走 P2P |
| NAT 映射老化导致直连中断 | 连接稳定性 | rconn 层 ping 保活（15s）；断线自动重建 |
| 工作量超出预期 | 交付延期 | 严格按 M1→M4 分步，M1 独立可验证；每个里程碑都有明确验收标准 |

---

## 9. 兼容性

- **配置**：TOML 缺字段取默认值，老配置不改照常工作。新增字段均为可选。
- **协议**：`hello` 新增 `p2p_capable` 字段，老客户端不发 → 服务端视为不支持 P2P，该客户端参与的会话一律走中继。
- **未知消息**：现有两端对未知消息类型均为忽略 + debug 日志，不会因新消息崩溃。
- **服务端先行升级**：服务端升级后，未升级的客户端行为完全不变。
- **`xtcp` 隧道对老客户端**：老客户端解析 `type = "xtcp"` 会在配置校验阶段报「类型不受支持」，需在文档中说明「使用 xtcp 需两端升级」。
- **依赖**：go.mod 保持不变（仍为 `golang.org/x/sys` + `go-toml`）。

---

## 10. 待定问题

1. **M1 是否值得单独作为一次发布？** 传输层不接入 P2P 时对用户零价值，但独立交付能显著降低整体风险。建议 M1 不发布、只作为内部里程碑，M2 完成后一起发。
2. **visitor 是否需要独立二进制？** 当前设计复用 `nptunnel-client`，通过 `[[visitors]]` 段启用。若未来 visitor 用途变重，再考虑拆分。
3. **一个 visitor 能否同时访问多个 provider 的多条隧道？** 设计上支持（`[[visitors]]` 是数组），但 M2 建议先按「一个 visitor 段 = 一条隧道」实现。
4. **是否支持 IPv6 打洞？** M3 考虑。IPv6 通常无 NAT，直连几乎必然成功，收益高。
5. **中继兜底的带宽计费/限速？** 当前无此需求，暂不做。
6. **`xtcp` 隧道是否保留 `remote_port` 兼容语义？** 建议不保留——xtcp 不使用公网端口，配置上直接省略，语义更清晰。
7. **UDP 隧道的 datagram 帧是否需要独立通道？** 当前设计走同一条可靠连接，可能受队头阻塞影响；M3 依据实测决定是否拆分。

---

## 附：与 frp xtcp 的对照

| 维度 | frp xtcp | 本方案 |
|---|---|---|
| 拓扑 | visitor 模式 | 同 |
| 打洞 | UDP 打洞 | UDP 打洞 |
| 可靠层 | KCP（第三方） | **自研 rconn（纯标准库）** |
| 加密 | KCP 层加密 | **标准库 crypto/tls（TLS 1.3）** |
| 多路复用 | KCP 单连接多流 | 自研 mux |
| 第三方依赖 | KCP 等 | **零新增** |
| 回退 | 可配置 `fallback_to_frp` | 默认回退中继 |
| IP 暴露 | 有 | 有，默认关闭需显式开启 |
