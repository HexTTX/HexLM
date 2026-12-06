---
layout: home
title: 面向商业软件的高安全授权、分发与云原语底座
titleTemplate: HexLM · hexlm.org

hero:
  name: HexLM
  text: 面向商业软件的高安全授权、分发与云原语底座
  tagline: 自托管商业授权与客户端云服务基础设施。以 RFC 9180 HPKE 二进制终端协议（/term）、Ed25519 签名租约与四端对等原生 SDK 为核心，统一承载软件授权、加壳验权、签名分发、企业席位与在线计费。
  image:
    src: /logo.svg
    alt: HexLM
  actions:
    - theme: brand
      text: 快速部署
      link: /deploy/
    - theme: alt
      text: SDK 接入
      link: /integration/
    - theme: alt
      text: 在线体验
      link: /demo/
    - theme: alt
      text: GitHub
      link: https://github.com/HexTTX/HexLM

features:
  - icon: 🔐
    title: RFC 9180 HPKE 与二进制协议
    details: 终端通信走 /term 加密二进制帧，首次认证采用 DHKEM(X25519) + AES-128-GCM 引导，派生双向独立会话密钥与序列号防重放，配合 Ed25519 认证拒绝帧与严格 TLS Pinning 封闭中间人与降级面。
  - icon: 🛡️
    title: 加壳宿主密码学验权
    details: 提供 hexlm_static.lib 静态链接与服务端 Ed25519 签名的 EntitlementLease 租约；即便使用动态 DLL，加壳宿主也可独立内联验签租约与 hostNonce，彻底封闭 DLL 替换与返回包篡改边界。
  - icon: 🧩
    title: 四端对等原生 SDK
    details: 原生支持 Go、C++（x64/x86）、C#（.NET 8 & .NET Framework 4.6.2）与 Python 3.10+。Windows 原生核心开启 CFG/CET/ASLR/DEP 与 /DEPENDENTLOADFLAG:0x800，多开复用带 HMAC-SHA256 认证的共享内存 v2。
  - icon: 💳
    title: 商业计费与企业席位
    details: 支持按日历计时与按点数双计费模式，内置公开商城、微信/支付宝/云购直连收款与自动对账、优惠券、三级代理分销链与佣金结算，以及企业组织门户与 shared/per_user 席位池。
  - icon: ☁️
    title: 云原语与软件分发
    details: 按软件线提供云变量、托管外链、用户凭证保险箱、预签名加密数据托管与阿里云云函数 FuncCallerToken 签名鉴权；所有云原语强制付费权益门控。升级分发支持 hexlm-manifest-2 有效期与撤销纪元强校验。
  - icon: ⚡
    title: 多副本风控与弹性部署
    details: 单一 Go 服务内嵌 Vue 3 控制台。从 1C1G SQLite WAL 读写分离单机起步，到 MySQL/PostgreSQL + Redis 原子 Lua 多副本风控与熔断集群平滑演进，4C4G 实测稳态承载 20,000 逻辑在线会话。
---

<section class="hexlm-home-section">
  <div class="hexlm-stats-grid">
    <div class="hexlm-stat-card">
      <div class="hexlm-stat-value">v3.8.3</div>
      <div class="hexlm-stat-label">当前最新稳定发行版 · Apache 2.0 开源</div>
    </div>
    <div class="hexlm-stat-card">
      <div class="hexlm-stat-value">~0.4 KB</div>
      <div class="hexlm-stat-label">长连接复用下单次 /term 加密心跳双向净荷</div>
    </div>
    <div class="hexlm-stat-card">
      <div class="hexlm-stat-value">20,000+</div>
      <div class="hexlm-stat-label">4C4G SQLite 单机实测逻辑在线会话（P99 33.2ms）</div>
    </div>
    <div class="hexlm-stat-card">
      <div class="hexlm-stat-value">4 端 SDK</div>
      <div class="hexlm-stat-label">Go / C++ / C# / Python 共用统一协议与测试向量</div>
    </div>
  </div>
</section>

<section class="hexlm-home-section">
  <div class="hexlm-section-header">
    <span class="hexlm-eyebrow">Console Preview</span>
    <h2 class="hexlm-section-title">内置一体化管理控制台</h2>
    <p class="hexlm-section-desc">
      管理台、代理门户、企业组织门户（<code>/org-portal</code>）与公开商城由单一 Go 二进制嵌入托管，
      内置 4 角色 RBAC 权限矩阵、Passkey/TOTP 双因素认证、MCP 工具接口（<code>/mcp</code>）与协议联调台。
    </p>
  </div>
  <ScreenshotGallery />
</section>

<section class="hexlm-home-section">
  <div class="hexlm-demo-hero">
    <h2>几分钟内完成评估与上线</h2>
    <p>
      想先体验完整后台与商城流程？直接访问官方定时重置沙箱 <code>https://demo.hexlm.org</code>，或按部署指南使用
      Docker Compose 3 分钟拉起你自己的独立授权节点。
    </p>
    <div class="hexlm-demo-actions">
      <a class="hexlm-btn-primary" href="/deploy/">3 分钟 Docker 部署</a>
      <a class="hexlm-btn-secondary" href="/integration/packed-host-security">阅读加壳宿主安全接入清单</a>
      <a class="hexlm-btn-secondary" href="/demo/">前往在线演示与沙箱</a>
    </div>
  </div>
</section>
