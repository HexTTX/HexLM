<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useData } from 'vitepress'
import OriginStoryStage from './OriginStoryStage.vue'

const { isDark } = useData()

/* 1. Interactive Live Console Showcase */
interface ShowcaseSlide {
  id: string
  tab: string
  route: string
  title: string
  subtitle: string
  imageDark: string
  imageLight?: string
  tags: string[]
}

const slides: ShowcaseSlide[] = [
  {
    id: 'dashboard',
    tab: '数据概况',
    route: 'demo.hexlm.org/dashboard/overview',
    title: '全局实时运行大盘与地区热力分布',
    subtitle: '内建 IP 归属地解析、24H / 7D / 30D 多维请求曲线与多软件线活跃水位一屏掌握。',
    imageDark: '/screenshots/HexLM-Dashboard-Dark.png',
    imageLight: '/screenshots/HexLM-Dashboard-Light.png',
    tags: ['全国/海外热力图', '多维趋势曲线', '深浅主题原生切换'],
  },
  {
    id: 'users',
    tab: '用户档案',
    route: 'demo.hexlm.org/license/users',
    title: '账号、卡密与硬件狗统一身份治理',
    subtitle: '在同一视图管理硬锁、账密与卡密用户，细粒度控制有效期、暂停计时、人工冻结与试用态。',
    imageDark: '/screenshots/HexLM-License-Users.png',
    tags: ['硬锁 / 账号 / 卡密混合', '冻结与暂停计时', '毫秒级多维筛选'],
  },
  {
    id: 'cards',
    tab: '卡密批次',
    route: 'demo.hexlm.org/license/cards',
    title: '全生命周期卡密批次与游商进货追踪',
    subtitle: '按来源区分试用发放、自助商城与游商批发，实时统计未兑、已兑、吊销与过期状态。',
    imageDark: '/screenshots/HexLM-License-Cards.png',
    tags: ['批量发卡与追踪', '游商经办溯源', '免费配额红线控制'],
  },
  {
    id: 'orders',
    tab: '商城订单',
    route: 'demo.hexlm.org/market/orders',
    title: '自助网店、点卡/时卡与批发履约闭环',
    subtitle: '内置商品定价、优惠活动与订单履约流水，原生对接支付宝、微信支付、Stripe 与易支付。',
    imageDark: '/screenshots/HexLM-Market-Orders.png',
    tags: ['时卡 / 点卡 / 永久套餐', '自助发货履约', '游商分级批发'],
  },
  {
    id: 'apidocs',
    tab: '接口文档',
    route: 'demo.hexlm.org/docs/api',
    title: '内建 50 个交互式协议接口与错误码速查',
    subtitle: '随单二进制一并交付的在线接口文档，涵盖 /term 终端协议、常见失败排查与 JSON 示例。',
    imageDark: '/screenshots/HexLM-Api-Docs.png',
    tags: ['50 个协议与管理接口', '常见业务码排查表', '示例一键复制'],
  },
]

const activeSlideId = ref('dashboard')
// Keep SSR and initial client render identical to guarantee 0 hydration mismatches
const previewTheme = ref<'dark' | 'light'>('light')
const lightboxOpen = ref(false)

watch(isDark, (dark) => {
  previewTheme.value = dark ? 'dark' : 'light'
})

const activeSlide = computed(
  () => slides.find((item) => item.id === activeSlideId.value) ?? slides[0],
)

const activeImage = computed(() => {
  if (activeSlide.value.imageLight && previewTheme.value === 'light') {
    return activeSlide.value.imageLight
  }
  return activeSlide.value.imageDark
})

const canTogglePreviewTheme = computed(() => Boolean(activeSlide.value.imageLight))

/* 2. Interactive Security Protocol Mini-Demo */
const securityModes = [
  {
    id: 'hpke',
    label: 'HPKE 引导',
    header: 'POST /term · 70B Binary Frame',
    badge: 'RFC 9180 · AES-256-GCM',
    rows: [
      { k: '密钥交换', v: 'X25519 + HKDF-SHA256 双向会话密钥', ok: true },
      { k: '防重放序号', v: '单调帧计数 + 服务端滑动窗口', ok: true },
      { k: '明文抓包拦截', v: '未加密载荷与伪造重放直接拒绝', ok: true },
    ],
  },
  {
    id: 'attest',
    label: 'Ed25519 租约',
    header: 'client.Attest(hostNonce)',
    badge: 'Sig: VERIFIED ✓',
    rows: [
      { k: '宿主随机挑战', v: '16B CSPRNG Nonce 防静态重放', ok: true },
      { k: '域分离签名', v: 'hexlm-entitlement-lease-v1 公钥验签', ok: true },
      { k: '防内存补丁', v: '拒绝篡改 Rights() 本地布尔值', ok: true },
    ],
  },
  {
    id: 'dongle',
    label: '硬件狗 V2',
    header: 'DogSignedMessageV2',
    badge: 'Challenge-Response',
    rows: [
      { k: '签名域绑定', v: '绑定 AppID + VersionID + 时间戳', ok: true },
      { k: '离线宽限', v: 'GraceGrant 签名票据断网平滑续命', ok: true },
      { k: '脱机防克隆', v: '拒绝跨线复用与未签名硬锁模拟', ok: true },
    ],
  },
  {
    id: 'manifest',
    label: '防降级更新',
    header: 'hexlm-manifest-2',
    badge: 'MinManifestEpoch >= 1',
    rows: [
      { k: '代码签名', v: 'hexlm-codesign 独立 Ed25519 签名', ok: true },
      { k: '纪元单调校验', v: '拦截攻击者回滚旧版漏洞二进制', ok: true },
      { k: '校验和核验', v: '安装包 SHA-256 全量校验后放行', ok: true },
    ],
  },
]
const activeSecId = ref('hpke')
const activeSec = computed(
  () => securityModes.find((m) => m.id === activeSecId.value) ?? securityModes[0],
)

/* 3. Interactive Commerce Mini-Demo */
const commerceModes = [
  {
    id: 'time',
    label: '时卡 / 月卡',
    product: '绘图工坊 · 专业年卡',
    price: '¥199.00',
    channel: '自助网店 · 支付宝 / 微信 / Stripe',
    status: '已自动履约发卡',
    metrics: [
      { k: '权益类型', v: '365 天 · 支持暂停计时' },
      { k: '订单对账', v: '每日自动核销 + 回调幂等' },
      { k: '兑换卡号', v: 'HEX-YR9K-****-8M2P' },
    ],
  },
  {
    id: 'points',
    label: '点卡扣费',
    product: '译文助手 · 铂金 1024 点',
    price: '¥69.00',
    channel: '端内直购 · 自动到账',
    status: '点数已原子入账',
    metrics: [
      { k: '扣点语义', v: '服务端幂等扣点 + 流水留痕' },
      { k: '等级折扣', v: '自动叠加会员等级与优惠券' },
      { k: '当前余额', v: '1,024 pts · 实时同步终端' },
    ],
  },
  {
    id: 'agent',
    label: '游商批发',
    product: '星河数码 · 批发 50 张月卡',
    price: '¥1,046.50',
    channel: '游商门户 · 7 折阶梯进货',
    status: '整批已出库入账',
    metrics: [
      { k: '批次编号', v: 'nQhXZwNx · 共 50 张卡' },
      { k: '分佣体系', v: '三级销售链自动计提与结算' },
      { k: '数据隔离', v: '游商仅可见自有客户与流水' },
    ],
  },
]
const activeComId = ref('time')
const activeCom = computed(
  () => commerceModes.find((m) => m.id === activeComId.value) ?? commerceModes[0],
)

/* 4. Interactive 4-Language SDK Switcher */
const sdkSnippets = [
  {
    id: 'go',
    label: 'Go',
    badge: 'sdk/go v1.0.1',
    code: `client, err := hexlm.New(hexlm.Config{
    ServerURL:        "https://lm.example.com",
    SoftwareID:       "Hex-LINE-ID",
    VersionID:        "Hex-VER-ID",
    VersionKey:       "hlmv1:YOUR_VERSION_PUBLIC_KEY",
    MinManifestEpoch: 1,
    CertPins:         []string{"sha256/PRIMARY_SPKI_PIN"},
    PinMode:          "strict",
})
defer client.Close()

if err := client.Resume(ctx); errors.Is(err, hexlm.ErrSignInRequired) {
    err = client.SignInAccount(ctx, user, pass, hexlm.SignInOptions{})
}

// 服务端 Ed25519 签名租约验签 + 付费门控云变量
att, err := client.Attest(ctx, hostNonce)
vars, err := client.FetchVars(ctx, "runtime_policy")`,
  },
  {
    id: 'cpp',
    label: 'C++ 静态库',
    badge: 'MSVC x64/x86 · hexlm_static.lib',
    code: `#define HEXLM_STATIC
#include <hexlm/hexlm.h>

hexlm_config_t cfg{};
cfg.server_url         = "https://lm.example.com";
cfg.software_id        = "Hex-LINE-ID";
cfg.version_id         = "Hex-VER-ID";
cfg.version_key        = "hlmv1:YOUR_VERSION_PUBLIC_KEY";
cfg.pin_mode           = "strict";
cfg.min_manifest_epoch = 1;
cfg.isolate_session    = 1; // 禁用跨进程共享内存

hexlm_client_t* cli = nullptr;
hexlm_create(&cfg, &cli);
if (hexlm_resume(cli) == HEXLM_ERR_SIGN_IN_REQUIRED) {
    hexlm_sign_in_card(cli, card_code, nullptr);
}

// 校验服务端签名租约，与宿主一并加壳保护
hexlm_attest_result_t att{};
hexlm_attest(cli, host_nonce, 16, &att);`,
  },
  {
    id: 'csharp',
    label: 'C# .NET',
    badge: '.NET 8 & .NET 4.6.2',
    code: `using var client = HexLmClient.Create(new HexLmConfig
{
    ServerUrl        = "https://lm.example.com",
    SoftwareId       = "Hex-LINE-ID",
    VersionId        = "Hex-VER-ID",
    VersionKey       = "hlmv1:YOUR_VERSION_PUBLIC_KEY",
    MinManifestEpoch = 1,
    CertPins         = new[] { "sha256/PRIMARY_SPKI_PIN" },
    PinMode          = "strict",
});

try { client.Resume(); }
catch (HexLmSignInRequiredException) {
    client.SignInAccount(username, password);
}

var lease  = client.Attest(RandomNumberGenerator.GetBytes(16));
var policy = client.FetchVars("runtime_policy");`,
  },
  {
    id: 'python',
    label: 'Python',
    badge: 'Python 3.10+ Wheel',
    code: `from hexlm import Client, Config, SignInRequiredError
import os

with Client(Config(
    server_url="https://lm.example.com",
    software_id="Hex-LINE-ID",
    version_id="Hex-VER-ID",
    version_key="hlmv1:YOUR_VERSION_PUBLIC_KEY",
    min_manifest_epoch=1,
    cert_pins=["sha256/PRIMARY_SPKI_PIN"],
    pin_mode="strict",
)) as client:
    try:
        client.resume()
    except SignInRequiredError:
        client.sign_in_account(username, password)

    lease  = client.attest(os.urandom(16))
    policy = client.fetch_vars(["runtime_policy"])`,
  },
]
const activeSdkId = ref('go')
const activeSdk = computed(
  () => sdkSnippets.find((item) => item.id === activeSdkId.value) ?? sdkSnippets[0],
)

/* 5. Interactive Cloud Primitives Switcher */
const cloudPrimitives = [
  {
    id: 'vars',
    label: '云变量',
    gate: '需有效权益 · 按版本隔离',
    title: '动态下发算法参数与功能开关',
    payload: `{
  "render_preset": "ultra_4k",
  "export_watermark": false,
  "max_threads": 16
}`,
  },
  {
    id: 'func',
    label: '云函数 STS',
    gate: 'FuncCallerToken 短期授权',
    title: '按次签发最小权限阿里云 STS 临时凭证',
    payload: `{
  "role": "hexlm-fc-invoke",
  "ttl_seconds": 900,
  "scope": "fn:pdf_ocr"
}`,
  },
  {
    id: 'link',
    label: '云链接',
    gate: '防直链盗刷 · 鉴权后下发',
    title: '受授权保护的动态下载与资源入口',
    payload: `{
  "key": "model_weights_v2",
  "signed_ttl": "300s",
  "sha256": "9f86d0...e21b"
}`,
  },
  {
    id: 'push',
    label: '云推送',
    gate: '心跳顺路拉取 · 零额外连接',
    title: '定向向在线终端下发强更公告与运营通知',
    payload: `{
  "scene": "version_notice",
  "target": "v2.4.x",
  "delivered": 1428
}`,
  },
  {
    id: 'xfer',
    label: '托管直传',
    gate: 'presign 并发与超时双闸门',
    title: '单文件 10MB 签名预授权上传下载通道',
    payload: `{
  "endpoint": "/api/xfer/upload",
  "max_size": "10MB",
  "checksum": "verified"
}`,
  },
]
const activeCloudId = ref('vars')
const activeCloud = computed(
  () => cloudPrimitives.find((p) => p.id === activeCloudId.value) ?? cloudPrimitives[0],
)

/* 6. Persona Workflow Switcher (PixPin-inspired) */
const personas = [
  {
    id: 'indie',
    label: '独立软件作者',
    headline: '一个人也能拥有大厂级防破解与收款发货',
    steps: [
      '一条 deploy.sh 命令在单机拉起 SQLite 版 HexLM，零外部数据库依赖',
      '15 行代码接入 Go / C++ / C# / Python 原生 SDK，开启 Ed25519 租约验签',
      '打开自带公开网店并绑定支付宝/微信/Stripe，用户下单秒发卡密即刻激活',
    ],
    tags: ['单二进制部署', '自助网店发卡', '零抽成自托管'],
    metric: '3 分钟上线',
    metricDesc: '无需采购多套 SaaS，数据与密钥完全握在自己手里',
  },
  {
    id: 'studio',
    label: '商业软件团队',
    headline: '多产品线、多版本与加壳宿主的纵深安全控制',
    steps: [
      '按产品线拆分计费模型（按时 / 按点 / 永久），独立配置版本公钥与更新纪元',
      'C++ 静态库 hexlm_static.lib 与主程序联合加壳，杜绝 DLL 劫持与内存补丁',
      '使用四角色 RBAC + Passkey/TOTP 管控研发、运营与财务审计边界',
    ],
    tags: ['加壳宿主防护', '四角色 RBAC', '签名防降级更新'],
    metric: '20,000+ 并发',
    metricDesc: '单机实测稳态心跳 P99 33.2 ms，可随时切 MySQL/PG + Redis',
  },
  {
    id: 'channel',
    label: '渠道代理分销',
    headline: '一套系统理清上下级游商、批发阶梯与佣金账本',
    steps: [
      '配置多级游商折扣阶梯与卡密进货配额，游商在独立门户自助批发取卡',
      '终端用户兑换或续费自动归属来源渠道，沿销售链精准计提各级佣金',
      '游商门户严格隔离客户视图，平台财务可一键导出销售台账与结算记录',
    ],
    tags: ['三级游商分销', '独立代理门户', '自动计提结算'],
    metric: '全自动分账',
    metricDesc: '告别表格手工对账与渠道串货纠纷',
  },
  {
    id: 'enterprise',
    label: '企业大客户交付',
    headline: '把团队席位治理交给客户自己的企业管理员',
    steps: [
      '为企业客户签发共享席位池或独享席位包订单，支持离线硬件狗与宽限票据',
      '开通独立 /org-portal 企业门户，客户管理员自助分配/回收员工席位与 OIDC 登录',
      '结合云变量与托管直传安全交付行业配置，全链路 X-Request-ID 审计留痕',
    ],
    tags: ['/org-portal 门户', '共享/独享席位池', 'OIDC 成员认证'],
    metric: 'B2B 即插即用',
    metricDesc: '不再为每个大客户单独定制授权后台',
  },
]
const activePersonaId = ref('indie')
const activePersona = computed(
  () => personas.find((p) => p.id === activePersonaId.value) ?? personas[0],
)

/* 7. Interactive FAQ Accordion */
const faqs = [
  {
    q: 'HexLM 是完全开源免费的吗？有没有功能阉割或强制外传？',
    a: 'HexLM 基于 Apache License 2.0 开源，控制台、四端原生 SDK、自助商城、游商分销、企业门户与云原语全部完整开源，可私有化部署在任意内网或云主机，不存在强制回传或隐藏后门。',
  },
  {
    q: '为什么不能直接用 HTTP JSON 接口，而要自研 /term 二进制协议？',
    a: '普通明文 JSON 授权极易被代理抓包、重放或通过修改返回体绕过。HexLM 的 /term 采用 70 字节紧凑帧头 + RFC 9180 HPKE 密钥引导 + 双向加密帧，并配合服务端 Ed25519 签名的离线租约（Attest），同时把长连接心跳流量压缩到每次仅 ~0.4 KB。',
  },
  {
    q: 'C++ / C# 桌面客户端加壳后，如何防止 DLL 劫持和内存补丁？',
    a: '推荐直接链接 hexlm_static.lib 与主程序一体加壳；若采用动态 DLL，则配合 SetDefaultDllDirectories + /DEPENDENTLOADFLAG:0x800、严格 SPKI 证书锁定（PinMode="strict"）以及在宿主关键逻辑内联校验服务端签名的 EntitlementLease。详见「加壳宿主安全接入清单」。',
  },
  {
    q: '初期用 1C1G / 2C2G 单机 SQLite 够用吗？以后用户涨了怎么扩容？',
    a: '完全够用。实测 1C1G 开启 180s 长连接保活可承载 3 千–5 千并发在线，4C4G 成熟库实测 20,000 并发心跳 P99 仅 33.2 ms。当写并发或高可用需求上升时，可按官方路径平滑加挂 Redis 并通过 dbmigrate 迁移至 MySQL 或 PostgreSQL 多副本。',
  },
  {
    q: '公开演示站 demo.hexlm.org 可以做什么？数据会保留吗？',
    a: '公开体验账号 demo / HexLM@Demo2026 为只读运维角色（readonly_ops），可无门槛浏览全站所有控制台模块、测试数据与 50 个交互式接口文档，每 6 小时自动复位。如需体验新建软件线与完整写入操作，可按文档 1 分钟本地 Docker 启动并运行 -seed-demo。',
  },
]
const openFaqIndex = ref<number | null>(0)

function toggleFaq(index: number) {
  openFaqIndex.value = openFaqIndex.value === index ? null : index
}

const deployCommand = `git clone https://github.com/HexTTX/HexLM.git hexlm
cd hexlm
bash deploy/deploy.sh`

const copiedKey = ref<string | null>(null)

async function copyText(key: string, value: string) {
  try {
    await navigator.clipboard.writeText(value)
    copiedKey.value = key
    window.setTimeout(() => {
      if (copiedKey.value === key) copiedKey.value = null
    }, 1800)
  } catch {
    copiedKey.value = null
  }
}

function handleKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape' && lightboxOpen.value) {
    lightboxOpen.value = false
  }
}

onMounted(() => {
  previewTheme.value = isDark.value ? 'dark' : 'light'
  window.addEventListener('keydown', handleKeydown)
})

onBeforeUnmount(() => {
  window.removeEventListener('keydown', handleKeydown)
})
</script>

<template>
  <div class="hx-page">
    <!-- 1. Airy PixPin-Style Hero -->
    <section class="hx-hero">
      <div class="hx-hero-grid" aria-hidden="true" />
      <div class="hx-container hx-hero-inner">
        <a class="hx-release-pill" href="/changelog/">
          <span class="hx-live-dot" />
          <span>v3.8.3 正式发布</span>
          <span class="hx-pill-sep">·</span>
          <span class="hx-pill-sub">查看更新日志</span>
          <span aria-hidden="true">→</span>
        </a>

        <h1 class="hx-hero-title">
          <span class="hx-title-line">
            写好的软件，都能
            <span class="hx-marquee-word">
              <span class="hx-marquee-badge">Ed25519 · Verified</span>
              <span class="hx-handle tl" aria-hidden="true" />
              <span class="hx-handle tr" aria-hidden="true" />
              <span class="hx-handle bl" aria-hidden="true" />
              <span class="hx-handle br" aria-hidden="true" />
              安全交付
            </span>
          </span>
          <span class="hx-title-line">
            交付的授权，都能
            <span class="hx-pinned-word">
              <span class="hx-pin-dot" aria-hidden="true" />
              长久变现
            </span>
          </span>
        </h1>

        <p class="hx-hero-sub">
          HexLM 是一套开源自托管的商业软件授权与分发平台。二进制加密协议、四端原生 SDK、
          卡密商城、游商分销与云原语，一条命令即可私有化上线。
        </p>

        <div class="hx-hero-ctas">
          <a
            class="hx-btn hx-btn-primary"
            href="https://demo.hexlm.org/login"
            target="_blank"
            rel="noopener noreferrer"
          >
            立即体验在线控制台
            <span aria-hidden="true">↗</span>
          </a>
          <a class="hx-btn hx-btn-secondary" href="/deploy/">
            3 分钟 Docker 部署 →
          </a>
        </div>

        <!-- Inline Copyable Public Demo Account Strip -->
        <div class="hx-demo-bar">
          <span class="hx-demo-bar-title">
            <span class="hx-live-dot" />
            公开体验账号
          </span>
          <div class="hx-demo-bar-chips">
            <button type="button" class="hx-chip-btn" @click="copyText('hero-u', 'demo')">
              <span class="hx-chip-k">账号</span>
              <code>demo</code>
              <span class="hx-chip-act">{{ copiedKey === 'hero-u' ? '已复制 ✓' : '复制' }}</span>
            </button>
            <button type="button" class="hx-chip-btn" @click="copyText('hero-p', 'HexLM@Demo2026')">
              <span class="hx-chip-k">密码</span>
              <code>HexLM@Demo2026</code>
              <span class="hx-chip-act">{{ copiedKey === 'hero-p' ? '已复制 ✓' : '复制' }}</span>
            </button>
          </div>
          <a class="hx-demo-bar-link" href="/demo/">演示说明 →</a>
        </div>

        <div class="hx-trust-line">
          Apache 2.0 开源 ｜ 单二进制自托管 ｜ 支持 Go · C++ · C# · Python
        </div>
      </div>
    </section>

    <!-- 1.5 Cinematic 4-Act Origin Story Animation -->
    <OriginStoryStage />

    <!-- 2. PixPin-Rhythm 1-2-1-2 Interactive Bento Showcase -->
    <section class="hx-section hx-bento-section">
      <div class="hx-container">
        <div class="hx-sec-head">
          <h2>授权、防破解、商业化与云控，一套底座全搞定</h2>
          <p>每个核心能力都经过真实压测与攻防演练，点一点下面模块直接感受交互细节。</p>
        </div>

        <div class="hx-bento-stack">
          <!-- ROW 1: Full-Width Live Console Stage (Soft Mint Tint) -->
          <article class="hx-bento-big hx-tint-mint">
            <div class="hx-bento-big-top">
              <div class="hx-bento-copy">
                <div class="hx-bento-title-row">
                  <span class="hx-badge-icon hx-icon-mint">
                    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9">
                      <rect x="3" y="4" width="18" height="14" rx="2.5" />
                      <path d="M8 20h8M12 18v2" stroke-linecap="round" />
                    </svg>
                  </span>
                  <h3>控制台一屏掌控全局</h3>
                </div>
                <p>
                  内置实时地域热力图、24H/7D 请求趋势、多态用户档案、卡密批次与 50 个交互式接口文档，
                  随单二进制一起交付，原生支持深浅双色。
                </p>
                <a
                  class="hx-inline-link"
                  href="https://demo.hexlm.org/login"
                  target="_blank"
                  rel="noopener noreferrer"
                >
                  登录在线演示站亲自体验 ↗
                </a>
              </div>

              <div class="hx-stage-pills" role="tablist" aria-label="控制台功能切换">
                <button
                  v-for="slide in slides"
                  :key="slide.id"
                  type="button"
                  role="tab"
                  :aria-selected="activeSlideId === slide.id"
                  class="hx-pill-tab"
                  :class="{ active: activeSlideId === slide.id }"
                  @click="activeSlideId = slide.id"
                >
                  {{ slide.tab }}
                </button>
              </div>
            </div>

            <div class="hx-mockup-window">
              <div class="hx-mockup-bar">
                <div class="hx-win-dots" aria-hidden="true">
                  <span class="d1" /><span class="d2" /><span class="d3" />
                </div>
                <div class="hx-win-url">{{ activeSlide.route }}</div>
                <div class="hx-win-tools">
                  <button
                    v-if="canTogglePreviewTheme"
                    type="button"
                    class="hx-win-btn"
                    @click="previewTheme = previewTheme === 'dark' ? 'light' : 'dark'"
                  >
                    {{ previewTheme === 'dark' ? '浅色预览' : '深色预览' }}
                  </button>
                  <button type="button" class="hx-win-btn" @click="lightboxOpen = true">
                    放大查看
                  </button>
                </div>
              </div>

              <button
                type="button"
                class="hx-mockup-img-btn"
                :aria-label="`放大查看：${activeSlide.title}`"
                @click="lightboxOpen = true"
              >
                <img
                  :key="activeImage"
                  :src="activeImage"
                  :alt="activeSlide.title"
                  width="1440"
                  height="900"
                />
              </button>

              <div class="hx-mockup-foot">
                <div>
                  <strong>{{ activeSlide.title }}</strong>
                  <span>{{ activeSlide.subtitle }}</span>
                </div>
                <div class="hx-mini-tags">
                  <span v-for="t in activeSlide.tags" :key="t">{{ t }}</span>
                </div>
              </div>
            </div>
          </article>

          <!-- ROW 2: 2-Column Interactive Cards (Sky + Warm Peach) -->
          <div class="hx-bento-two">
            <!-- Left: Cryptographic Anti-Crack -->
            <article class="hx-bento-half hx-tint-sky">
              <div class="hx-bento-copy">
                <div class="hx-bento-title-row">
                  <span class="hx-badge-icon hx-icon-sky">
                    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9">
                      <path d="M12 3l7 4v5c0 5-3.5 8.5-7 9-3.5-.5-7-4-7-9V7l7-4z" />
                      <path d="M9.5 12l1.8 1.8L15 10" stroke-linecap="round" stroke-linejoin="round" />
                    </svg>
                  </span>
                  <h3>协议级防破解，拒绝明文裸奔</h3>
                </div>
                <p>
                  用 70 字节加密二进制协议和 Ed25519 签名租约替代脆弱的 HTTP JSON，
                  点下面标签看看每一层防线如何运作。
                </p>
                <a class="hx-inline-link" href="/integration/packed-host-security">
                  查看加壳宿主安全清单 →
                </a>
              </div>

              <div class="hx-mini-pills">
                <button
                  v-for="m in securityModes"
                  :key="m.id"
                  type="button"
                  class="hx-sub-pill"
                  :class="{ active: activeSecId === m.id }"
                  @click="activeSecId = m.id"
                >
                  {{ m.label }}
                </button>
              </div>

              <div class="hx-sim-card">
                <div class="hx-sim-head">
                  <code>{{ activeSec.header }}</code>
                  <span class="hx-sim-badge hx-badge-ok">{{ activeSec.badge }}</span>
                </div>
                <ul class="hx-sim-rows">
                  <li v-for="row in activeSec.rows" :key="row.k">
                    <span class="hx-sim-k">{{ row.k }}</span>
                    <span class="hx-sim-v">{{ row.v }}</span>
                  </li>
                </ul>
              </div>
            </article>

            <!-- Right: Commerce & Resellers -->
            <article class="hx-bento-half hx-tint-peach">
              <div class="hx-bento-copy">
                <div class="hx-bento-title-row">
                  <span class="hx-badge-icon hx-icon-peach">
                    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9">
                      <rect x="3" y="5" width="18" height="14" rx="2.5" />
                      <path d="M3 10h18M7 15h4" stroke-linecap="round" />
                    </svg>
                  </span>
                  <h3>卡密、商城与游商，变现一步到位</h3>
                </div>
                <p>
                  时卡、点卡、永久套餐、自助网店收款与三级游商批发原生打通，
                  切换下方模式预览完整履约闭环。
                </p>
                <a class="hx-inline-link" href="/docs/cloud-and-commerce">
                  了解商业变现体系 →
                </a>
              </div>

              <div class="hx-mini-pills">
                <button
                  v-for="c in commerceModes"
                  :key="c.id"
                  type="button"
                  class="hx-sub-pill"
                  :class="{ active: activeComId === c.id }"
                  @click="activeComId = c.id"
                >
                  {{ c.label }}
                </button>
              </div>

              <div class="hx-sim-card">
                <div class="hx-com-top">
                  <div>
                    <div class="hx-com-name">{{ activeCom.product }}</div>
                    <div class="hx-com-channel">{{ activeCom.channel }}</div>
                  </div>
                  <div class="hx-com-price">{{ activeCom.price }}</div>
                </div>
                <div class="hx-com-status">✓ {{ activeCom.status }}</div>
                <ul class="hx-sim-rows">
                  <li v-for="row in activeCom.metrics" :key="row.k">
                    <span class="hx-sim-k">{{ row.k }}</span>
                    <span class="hx-sim-v">{{ row.v }}</span>
                  </li>
                </ul>
              </div>
            </article>
          </div>

          <!-- ROW 3: Full-Width Split Interactive SDK Card (Soft Sage Tint, PixPin "标注一步到位" layout!) -->
          <article class="hx-bento-split hx-tint-sage">
            <div class="hx-split-left">
              <div class="hx-bento-title-row">
                <span class="hx-badge-icon hx-icon-mint">
                  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9">
                    <path d="M8 9l-3 3 3 3M16 9l3 3-3 3M14 5l-4 14" stroke-linecap="round" stroke-linejoin="round" />
                  </svg>
                </span>
                <h3>四端原生 SDK，15 行接入生产</h3>
              </div>
              <p>
                Go、C++、C#、Python 共享同一套会话运行时与密码学测试向量，自动接管
                HPKE 协商、120s 抖动心跳与设备链无感续签。点一下语言看看代码。
              </p>
              <a class="hx-inline-link" href="/integration/">
                阅读四端接入指南 →
              </a>

              <div class="hx-sdk-pills" role="tablist" aria-label="SDK 语言切换">
                <button
                  v-for="item in sdkSnippets"
                  :key="item.id"
                  type="button"
                  role="tab"
                  :aria-selected="activeSdkId === item.id"
                  class="hx-sdk-pill"
                  :class="{ active: activeSdkId === item.id }"
                  @click="activeSdkId = item.id"
                >
                  {{ item.label }}
                </button>
              </div>

              <div class="hx-sdk-feature-pills">
                <span>TLS SPKI 严格锁定</span>
                <span>Ed25519 租约验签</span>
                <span>离线宽限票据</span>
                <span>签名防降级</span>
              </div>
            </div>

            <div class="hx-split-right">
              <div class="hx-code-card">
                <div class="hx-code-bar">
                  <span class="hx-code-badge">{{ activeSdk.badge }}</span>
                  <button
                    type="button"
                    class="hx-code-copy"
                    @click="copyText(`sdk-${activeSdk.id}`, activeSdk.code)"
                  >
                    {{ copiedKey === `sdk-${activeSdk.id}` ? '已复制 ✓' : '复制代码' }}
                  </button>
                </div>
                <pre class="hx-code-pre"><code>{{ activeSdk.code }}</code></pre>
              </div>
            </div>
          </article>

          <!-- ROW 4: 2-Column Cloud Primitives + Enterprise Governance (Lavender + Neutral Slate) -->
          <div class="hx-bento-two">
            <!-- Left: Cloud Primitives -->
            <article class="hx-bento-half hx-tint-lavender">
              <div class="hx-bento-copy">
                <div class="hx-bento-title-row">
                  <span class="hx-badge-icon hx-icon-lavender">
                    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9">
                      <path d="M7 18a4 4 0 0 1-.8-7.92A5.5 5.5 0 0 1 17 8.5a4.5 4.5 0 0 1 1 8.88" stroke-linecap="round" stroke-linejoin="round" />
                      <path d="M12 12v8m0-8l-2.5 2.5M12 12l2.5 2.5" stroke-linecap="round" stroke-linejoin="round" />
                    </svg>
                  </span>
                  <h3>五大云原语，把关键逻辑留在云端</h3>
                </div>
                <p>
                  内置付费版本门控的云变量、云函数短期 STS、云链接、云推送与托管直传，
                  即使离线破解壳体也无法凭空伪造云端能力。
                </p>
                <a class="hx-inline-link" href="/docs/cloud-and-commerce">
                  查看云原语架构 →
                </a>
              </div>

              <div class="hx-mini-pills">
                <button
                  v-for="p in cloudPrimitives"
                  :key="p.id"
                  type="button"
                  class="hx-sub-pill"
                  :class="{ active: activeCloudId === p.id }"
                  @click="activeCloudId = p.id"
                >
                  {{ p.label }}
                </button>
              </div>

              <div class="hx-sim-card">
                <div class="hx-sim-head">
                  <strong>{{ activeCloud.title }}</strong>
                  <span class="hx-sim-badge hx-badge-lavender">{{ activeCloud.gate }}</span>
                </div>
                <pre class="hx-mini-json"><code>{{ activeCloud.payload }}</code></pre>
              </div>
            </article>

            <!-- Right: Enterprise & Governance -->
            <article class="hx-bento-half hx-tint-slate">
              <div class="hx-bento-copy">
                <div class="hx-bento-title-row">
                  <span class="hx-badge-icon hx-icon-slate">
                    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9">
                      <path d="M17 21v-2a4 4 0 0 0-4-4H5a4 4 0 0 0-4 4v2" />
                      <circle cx="9" cy="7" r="4" />
                      <path d="M23 21v-2a4 4 0 0 0-3-3.87M16 3.13a4 4 0 0 1 0 7.75" stroke-linecap="round" />
                    </svg>
                  </span>
                  <h3>企业席位门户与多副本风控</h3>
                </div>
                <p>
                  独立 <code>/org-portal</code> 企业门户支持共享/独享席位与 OIDC 登录；后台配备四角色 RBAC、
                  Passkey/TOTP 双因素与 Redis 原子 Lua 多副本风控评分。
                </p>
                <a class="hx-inline-link" href="/docs/security-and-ops">
                  安全与运维指南 →
                </a>
              </div>

              <div class="hx-sim-card hx-ent-card">
                <div class="hx-seat-head">
                  <span>/org-portal · 共享席位池</span>
                  <strong>42 / 50 在线</strong>
                </div>
                <div class="hx-seat-bar">
                  <div class="hx-seat-fill" style="width: 84%" />
                </div>
                <div class="hx-rbac-grid">
                  <span>super_admin · 全权</span>
                  <span>admin · 运营</span>
                  <span>readonly_ops · 只读</span>
                  <span>auditor · 审计</span>
                </div>
                <div class="hx-shield-row">
                  <span>✓ Passkey / TOTP MFA</span>
                  <span>✓ Redis 原子风控</span>
                  <span>✓ X-Request-ID 审计</span>
                </div>
              </div>
            </article>
          </div>
        </div>
      </div>
    </section>

    <!-- 3. Persona Workflow Switcher (PixPin-inspired) -->
    <section class="hx-section hx-persona-section">
      <div class="hx-container">
        <div class="hx-sec-head">
          <h2>不同团队，一套底座都能顺手跑通</h2>
          <p>无论你是独立开发者发布第一款工具，还是商业团队交付企业大客户，都无需反复造轮子。</p>
        </div>

        <div class="hx-persona-tabs" role="tablist" aria-label="适用角色切换">
          <button
            v-for="p in personas"
            :key="p.id"
            type="button"
            role="tab"
            :aria-selected="activePersonaId === p.id"
            class="hx-persona-tab"
            :class="{ active: activePersonaId === p.id }"
            @click="activePersonaId = p.id"
          >
            {{ p.label }}
          </button>
        </div>

        <div class="hx-persona-panel">
          <div class="hx-persona-left">
            <h3>{{ activePersona.headline }}</h3>
            <ol class="hx-step-list">
              <li v-for="(step, idx) in activePersona.steps" :key="idx">
                <span class="hx-step-num">0{{ idx + 1 }}</span>
                <span>{{ step }}</span>
              </li>
            </ol>
            <div class="hx-persona-tags">
              <span v-for="t in activePersona.tags" :key="t">{{ t }}</span>
            </div>
          </div>

          <div class="hx-persona-right">
            <div class="hx-persona-metric">{{ activePersona.metric }}</div>
            <p class="hx-persona-metric-desc">{{ activePersona.metricDesc }}</p>
            <div class="hx-persona-actions">
              <a
                class="hx-btn hx-btn-primary"
                href="https://demo.hexlm.org/login"
                target="_blank"
                rel="noopener noreferrer"
              >
                体验在线控制台 ↗
              </a>
              <a class="hx-btn hx-btn-secondary" href="/deploy/">
                查看部署文档 →
              </a>
            </div>
          </div>
        </div>
      </div>
    </section>

    <!-- 4. Benchmark Proof Strip -->
    <section class="hx-section hx-metrics-section">
      <div class="hx-container">
        <div class="hx-metrics-grid">
          <div class="hx-metric-box">
            <strong>70 B</strong>
            <span>二进制终端帧头</span>
            <p>180s 长连接复用下，单次心跳双向仅 ~0.4 KB</p>
          </div>
          <div class="hx-metric-box">
            <strong>20,000+</strong>
            <span>单机实测稳态并发在线</span>
            <p>4C4G 成熟库实测心跳 P99 33.2 ms，单会话内存仅 ~10–17 KB</p>
          </div>
          <div class="hx-metric-box">
            <strong>4 端原生</strong>
            <span>Go · C++ · C# · Python</span>
            <p>统一协议语义与密码学向量，支持 Windows x64/x86 与全平台</p>
          </div>
          <div class="hx-metric-box">
            <strong>0 外部依赖</strong>
            <span>单二进制内嵌控制台</span>
            <p>SQLite 单机即开即用，增长后平滑切换 MySQL/PG + Redis</p>
          </div>
        </div>
      </div>
    </section>

    <!-- 5. Interactive FAQ Accordion (PixPin-inspired) -->
    <section class="hx-section hx-faq-section">
      <div class="hx-container hx-faq-wrap">
        <div class="hx-sec-head">
          <h2>常见问题</h2>
          <p>部署、安全防破解、容量边界与公开体验相关的高频疑问都在这里。</p>
        </div>

        <div class="hx-faq-list">
          <div
            v-for="(item, idx) in faqs"
            :key="idx"
            class="hx-faq-item"
            :class="{ open: openFaqIndex === idx }"
          >
            <button
              type="button"
              class="hx-faq-q"
              :aria-expanded="openFaqIndex === idx"
              @click="toggleFaq(idx)"
            >
              <span>{{ item.q }}</span>
              <span class="hx-faq-plus" aria-hidden="true">{{ openFaqIndex === idx ? '−' : '+' }}</span>
            </button>
            <div v-if="openFaqIndex === idx" class="hx-faq-a">
              {{ item.a }}
            </div>
          </div>
        </div>
      </div>
    </section>

    <!-- 6. Dual-Track Bottom CTA -->
    <section class="hx-section hx-cta-section">
      <div class="hx-container">
        <div class="hx-cta-grid">
          <div class="hx-cta-card hx-tint-mint">
            <span class="hx-cta-kicker">30 秒在线体验</span>
            <h3>现在就登录演示控制台看看</h3>
            <p>
              使用公开只读体验账号直接浏览真实数据大盘、卡密批次、订单流水与 50 个接口文档，无需安装任何软件。
            </p>
            <div class="hx-cta-creds">
              <div class="hx-cta-row">
                <span>账号</span>
                <code>demo</code>
                <button type="button" @click="copyText('cta-u', 'demo')">
                  {{ copiedKey === 'cta-u' ? '已复制 ✓' : '复制' }}
                </button>
              </div>
              <div class="hx-cta-row">
                <span>密码</span>
                <code>HexLM@Demo2026</code>
                <button type="button" @click="copyText('cta-p', 'HexLM@Demo2026')">
                  {{ copiedKey === 'cta-p' ? '已复制 ✓' : '复制' }}
                </button>
              </div>
            </div>
            <div class="hx-cta-btns">
              <a
                class="hx-btn hx-btn-primary"
                href="https://demo.hexlm.org/login"
                target="_blank"
                rel="noopener noreferrer"
              >
                打开 demo.hexlm.org ↗
              </a>
              <a class="hx-btn hx-btn-secondary" href="/demo/">演示说明</a>
            </div>
          </div>

          <div class="hx-cta-card hx-tint-slate">
            <span class="hx-cta-kicker">3 分钟私有化部署</span>
            <h3>把完整授权系统握在自己手里</h3>
            <p>
              Apache 2.0 开源协议，无商业功能阉割，无强制回传。在任意 Linux 主机运行官方脚本即可完成生产部署。
            </p>
            <div class="hx-term-box">
              <div class="hx-term-head">
                <span>bash</span>
                <button type="button" @click="copyText('deploy-sh', deployCommand)">
                  {{ copiedKey === 'deploy-sh' ? '已复制 ✓' : '复制命令' }}
                </button>
              </div>
              <pre><code>{{ deployCommand }}</code></pre>
            </div>
            <div class="hx-cta-btns">
              <a class="hx-btn hx-btn-secondary" href="/deploy/">完整部署指南 →</a>
              <a class="hx-btn hx-btn-ghost" href="/changelog/">查看更新日志</a>
            </div>
          </div>
        </div>
      </div>
    </section>

    <!-- Fullscreen Lightbox -->
    <Teleport to="body">
      <div
        v-if="lightboxOpen"
        class="hx-lightbox"
        role="dialog"
        aria-modal="true"
        :aria-label="activeSlide.title"
        @click.self="lightboxOpen = false"
      >
        <div class="hx-lightbox-panel">
          <div class="hx-lightbox-head">
            <div>
              <strong>{{ activeSlide.title }}</strong>
              <span>{{ activeSlide.route }}</span>
            </div>
            <button
              type="button"
              class="hx-lightbox-close"
              aria-label="关闭大图预览"
              @click="lightboxOpen = false"
            >
              ✕
            </button>
          </div>
          <img :src="activeImage" :alt="activeSlide.title" />
        </div>
      </div>
    </Teleport>
  </div>
</template>

<style scoped>
.hx-page {
  position: relative;
  overflow-x: clip;
  color: var(--hexlm-ink);
}

.hx-container {
  max-width: 1200px;
  margin: 0 auto;
  padding: 0 1.5rem;
}

/* 1. Airy PixPin-Style Hero */
.hx-hero {
  position: relative;
  min-height: calc(100vh - 64px);
  display: flex;
  align-items: center;
  padding: 4.5rem 0 5rem;
  border-bottom: 1px solid var(--hexlm-border);
  background: var(--vp-c-bg);
}

.hx-hero-grid {
  position: absolute;
  inset: 0;
  pointer-events: none;
  background-image:
    linear-gradient(to right, rgba(16, 185, 129, 0.065) 1px, transparent 1px),
    linear-gradient(to bottom, rgba(16, 185, 129, 0.065) 1px, transparent 1px);
  background-size: 36px 36px;
  mask-image: radial-gradient(ellipse 85% 75% at 50% 42%, #000 50%, transparent 100%);
  -webkit-mask-image: radial-gradient(ellipse 85% 75% at 50% 42%, #000 50%, transparent 100%);
}

.hx-hero-inner {
  position: relative;
  z-index: 1;
  text-align: center;
  max-width: 900px;
}

.hx-release-pill {
  display: inline-flex;
  align-items: center;
  gap: 0.45rem;
  padding: 0.34rem 0.95rem;
  border-radius: 999px;
  font-size: 0.83rem;
  font-weight: 600;
  text-decoration: none;
  color: var(--vp-c-brand-1);
  background: var(--hexlm-surface);
  border: 1px solid var(--hexlm-border-strong);
  box-shadow: 0 6px 20px -12px rgba(16, 185, 129, 0.35);
  transition: transform 0.16s ease, border-color 0.16s ease;
}

.hx-release-pill:hover {
  transform: translateY(-1px);
  border-color: var(--hexlm-emerald);
}

.hx-pill-sep { opacity: 0.4; }
.hx-pill-sub { color: var(--hexlm-ink-muted); font-weight: 500; }

.hx-live-dot {
  width: 7px;
  height: 7px;
  border-radius: 999px;
  background: #10b981;
  box-shadow: 0 0 0 3px rgba(16, 185, 129, 0.22);
  flex-shrink: 0;
}

/* Signature Stacked Display Title with Product Metaphors */
.hx-hero-title {
  margin: 2rem 0 1.5rem;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 0.65rem;
  font-size: clamp(2.15rem, 5vw, 3.75rem);
  font-weight: 900;
  line-height: 1.24;
  letter-spacing: -0.03em;
  color: var(--hexlm-ink);
}

.hx-title-line {
  display: inline-flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: center;
  gap: 0.35rem 0.55rem;
}

.hx-marquee-word {
  position: relative;
  display: inline-block;
  padding: 0.04em 0.28em;
  color: #059669;
  border: 2px dashed #10b981;
  background: rgba(16, 185, 129, 0.08);
  border-radius: 4px;
}

:global(.dark) .hx-marquee-word {
  color: #34d399;
  background: rgba(16, 185, 129, 0.14);
}

.hx-marquee-badge {
  position: absolute;
  top: -22px;
  left: -2px;
  padding: 2px 7px;
  border-radius: 5px;
  font-family: var(--vp-font-family-mono);
  font-size: 0.7rem;
  font-weight: 700;
  letter-spacing: 0;
  line-height: 1.3;
  color: #ffffff;
  background: #059669;
  white-space: nowrap;
}

.hx-handle {
  position: absolute;
  width: 7px;
  height: 7px;
  background: var(--vp-c-bg);
  border: 2px solid #10b981;
}
.hx-handle.tl { top: -4px; left: -4px; }
.hx-handle.tr { top: -4px; right: -4px; }
.hx-handle.bl { bottom: -4px; left: -4px; }
.hx-handle.br { bottom: -4px; right: -4px; }

.hx-pinned-word {
  position: relative;
  display: inline-flex;
  align-items: center;
  gap: 0.18em;
  padding: 0.04em 0.34em;
  border-radius: 14px;
  color: #047857;
  background: var(--hexlm-surface);
  border: 1.5px solid var(--hexlm-border-strong);
  box-shadow: 0 14px 32px -12px rgba(16, 185, 129, 0.36);
}

:global(.dark) .hx-pinned-word {
  color: #34d399;
  background: #0f1914;
  box-shadow: 0 16px 36px -12px rgba(16, 185, 129, 0.45);
}

.hx-pin-dot {
  width: 0.2em;
  height: 0.2em;
  border-radius: 999px;
  background: #10b981;
}

.hx-hero-sub {
  margin: 0 auto;
  max-width: 660px;
  font-size: clamp(1rem, 1.5vw, 1.12rem);
  line-height: 1.75;
  color: var(--hexlm-ink-muted);
}

.hx-hero-ctas {
  margin-top: 2rem;
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 0.85rem;
}

.hx-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 0.45rem;
  padding: 0.8rem 1.6rem;
  border-radius: 14px;
  font-size: 0.96rem;
  font-weight: 700;
  text-decoration: none;
  transition: transform 0.16s ease, box-shadow 0.16s ease, border-color 0.16s ease;
}

.hx-btn-primary {
  color: #ffffff;
  background: linear-gradient(135deg, #10b981 0%, #059669 100%);
  box-shadow: 0 12px 28px -10px rgba(16, 185, 129, 0.72);
}

.hx-btn-primary:hover {
  transform: translateY(-2px);
  box-shadow: 0 16px 34px -10px rgba(16, 185, 129, 0.9);
}

.hx-btn-secondary {
  color: var(--hexlm-ink);
  background: var(--hexlm-surface);
  border: 1px solid var(--hexlm-border-strong);
}

.hx-btn-secondary:hover {
  transform: translateY(-2px);
  border-color: var(--hexlm-emerald);
}

.hx-btn-ghost {
  color: var(--hexlm-ink-muted);
  background: transparent;
  border: 1px solid var(--hexlm-border);
}

.hx-btn-ghost:hover {
  color: var(--hexlm-ink);
  border-color: var(--hexlm-border-strong);
}

/* Inline Copyable Demo Strip */
.hx-demo-bar {
  margin: 1.55rem auto 0;
  display: inline-flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: center;
  gap: 0.65rem 0.95rem;
  padding: 0.55rem 0.95rem;
  border-radius: 14px;
  border: 1px solid var(--hexlm-border-strong);
  background: var(--hexlm-surface);
  box-shadow: 0 10px 26px -18px rgba(16, 185, 129, 0.3);
}

.hx-demo-bar-title {
  display: inline-flex;
  align-items: center;
  gap: 0.42rem;
  font-size: 0.82rem;
  font-weight: 700;
  color: var(--hexlm-ink);
}

.hx-demo-bar-chips {
  display: inline-flex;
  flex-wrap: wrap;
  gap: 0.45rem;
}

.hx-chip-btn {
  display: inline-flex;
  align-items: center;
  gap: 0.4rem;
  padding: 0.26rem 0.62rem;
  border-radius: 8px;
  border: 1px solid var(--hexlm-border);
  background: var(--hexlm-surface-elevated);
  color: var(--hexlm-ink);
  font-size: 0.82rem;
  cursor: pointer;
  transition: border-color 0.14s ease;
}

.hx-chip-btn:hover {
  border-color: var(--hexlm-emerald);
}

.hx-chip-k {
  font-size: 0.74rem;
  color: var(--hexlm-ink-muted);
}

.hx-chip-btn code {
  font-family: var(--vp-font-family-mono);
  font-weight: 700;
  font-size: 0.82rem;
}

.hx-chip-act {
  font-size: 0.74rem;
  font-weight: 700;
  color: var(--vp-c-brand-1);
}

.hx-demo-bar-link {
  font-size: 0.82rem;
  font-weight: 700;
  color: var(--vp-c-brand-1);
  text-decoration: none;
}

.hx-demo-bar-link:hover {
  text-decoration: underline;
}

.hx-trust-line {
  margin-top: 1.25rem;
  font-size: 0.82rem;
  color: var(--hexlm-ink-muted);
}

/* Section Shared */
.hx-section {
  padding: 4.5rem 0;
}

.hx-sec-head {
  text-align: center;
  max-width: 680px;
  margin: 0 auto 2.65rem;
}

.hx-sec-head h2 {
  margin: 0;
  font-size: clamp(1.65rem, 3.2vw, 2.35rem);
  font-weight: 800;
  letter-spacing: -0.03em;
  line-height: 1.22;
  color: var(--hexlm-ink);
}

.hx-sec-head p {
  margin: 0.7rem 0 0;
  font-size: 0.98rem;
  line-height: 1.65;
  color: var(--hexlm-ink-muted);
}

/* 2. PixPin-Rhythm 1-2-1-2 Pastel Bento Cards */
.hx-bento-stack {
  display: flex;
  flex-direction: column;
  gap: 1.75rem;
}

.hx-bento-two {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 1.75rem;
}

/* Per-Card Soft Pastel Tints in Light, Jewel Tints in Dark */
.hx-tint-mint {
  background: #edf9f4;
  border: 1px solid rgba(16, 185, 129, 0.2);
}
.hx-tint-sky {
  background: #eef5ff;
  border: 1px solid rgba(59, 130, 246, 0.18);
}
.hx-tint-peach {
  background: #fff4ec;
  border: 1px solid rgba(249, 115, 22, 0.18);
}
.hx-tint-sage {
  background: #edf8f1;
  border: 1px solid rgba(16, 185, 129, 0.2);
}
.hx-tint-lavender {
  background: #f4f0ff;
  border: 1px solid rgba(139, 92, 246, 0.18);
}
.hx-tint-slate {
  background: #f3f6f8;
  border: 1px solid rgba(100, 116, 139, 0.18);
}

:global(.dark) .hx-tint-mint { background: #0c1713; border-color: rgba(52, 211, 153, 0.18); }
:global(.dark) .hx-tint-sky { background: #0c141d; border-color: rgba(56, 189, 248, 0.18); }
:global(.dark) .hx-tint-peach { background: #19130e; border-color: rgba(251, 146, 60, 0.18); }
:global(.dark) .hx-tint-sage { background: #0d1712; border-color: rgba(52, 211, 153, 0.18); }
:global(.dark) .hx-tint-lavender { background: #14111d; border-color: rgba(167, 139, 250, 0.18); }
:global(.dark) .hx-tint-slate { background: #101514; border-color: rgba(148, 163, 184, 0.16); }

.hx-bento-big,
.hx-bento-half,
.hx-bento-split {
  border-radius: 26px;
  padding: 2rem;
}

.hx-bento-title-row {
  display: flex;
  align-items: center;
  gap: 0.7rem;
  margin-bottom: 0.65rem;
}

.hx-bento-title-row h3 {
  margin: 0;
  font-size: 1.38rem;
  font-weight: 800;
  letter-spacing: -0.02em;
  color: var(--hexlm-ink);
}

.hx-bento-copy p,
.hx-split-left p {
  margin: 0 0 0.75rem;
  font-size: 0.94rem;
  line-height: 1.68;
  color: var(--hexlm-ink-muted);
  max-width: 540px;
}

.hx-bento-copy code {
  font-family: var(--vp-font-family-mono);
  font-size: 0.85em;
  padding: 0.1rem 0.35rem;
  border-radius: 6px;
  background: var(--hexlm-surface);
  color: var(--hexlm-ink);
}

.hx-badge-icon {
  width: 38px;
  height: 38px;
  border-radius: 11px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}
.hx-badge-icon svg { width: 20px; height: 20px; }
.hx-icon-mint { color: #059669; background: rgba(16, 185, 129, 0.14); }
.hx-icon-sky { color: #2563eb; background: rgba(59, 130, 246, 0.14); }
.hx-icon-peach { color: #ea580c; background: rgba(249, 115, 22, 0.14); }
.hx-icon-lavender { color: #7c3aed; background: rgba(139, 92, 246, 0.14); }
.hx-icon-slate { color: #475569; background: rgba(100, 116, 139, 0.14); }

:global(.dark) .hx-icon-mint { color: #34d399; }
:global(.dark) .hx-icon-sky { color: #60a5fa; }
:global(.dark) .hx-icon-peach { color: #fb923c; }
:global(.dark) .hx-icon-lavender { color: #a78bfa; }
:global(.dark) .hx-icon-slate { color: #cbd5e1; }

.hx-inline-link {
  display: inline-flex;
  align-items: center;
  font-size: 0.88rem;
  font-weight: 700;
  color: var(--vp-c-brand-1);
  text-decoration: none;
}

.hx-inline-link:hover {
  text-decoration: underline;
}

/* Row 1 Console Mockup */
.hx-bento-big-top {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  justify-content: space-between;
  gap: 1.25rem;
  margin-bottom: 1.5rem;
}

.hx-stage-pills {
  display: flex;
  flex-wrap: wrap;
  gap: 0.45rem;
}

.hx-pill-tab {
  padding: 0.46rem 0.95rem;
  border-radius: 999px;
  font-size: 0.85rem;
  font-weight: 600;
  color: var(--hexlm-ink-muted);
  background: var(--hexlm-surface);
  border: 1px solid var(--hexlm-border-strong);
  cursor: pointer;
  transition: all 0.15s ease;
}

.hx-pill-tab:hover {
  color: var(--hexlm-ink);
  border-color: var(--hexlm-emerald);
}

.hx-pill-tab.active {
  color: #ffffff;
  background: linear-gradient(135deg, #10b981 0%, #059669 100%);
  border-color: transparent;
  box-shadow: 0 8px 20px -8px rgba(16, 185, 129, 0.72);
}

.hx-mockup-window {
  border-radius: 18px;
  overflow: hidden;
  border: 1px solid var(--hexlm-border-strong);
  background: var(--hexlm-surface);
  box-shadow: 0 26px 64px -26px rgba(0, 0, 0, 0.25);
}

.hx-mockup-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  padding: 0.68rem 1rem;
  border-bottom: 1px solid var(--hexlm-border);
  background: var(--hexlm-surface);
}

.hx-win-dots {
  display: inline-flex;
  gap: 6px;
}
.hx-win-dots span { width: 10px; height: 10px; border-radius: 999px; }
.hx-win-dots .d1 { background: #ff5f56; }
.hx-win-dots .d2 { background: #ffbd2e; }
.hx-win-dots .d3 { background: #27c93f; }

.hx-win-url {
  padding: 0.22rem 0.85rem;
  border-radius: 7px;
  font-family: var(--vp-font-family-mono);
  font-size: 0.76rem;
  color: var(--hexlm-ink-muted);
  background: var(--hexlm-surface-elevated);
  border: 1px solid var(--hexlm-border);
}

.hx-win-tools {
  display: inline-flex;
  gap: 0.4rem;
}

.hx-win-btn {
  padding: 0.22rem 0.62rem;
  border-radius: 7px;
  font-size: 0.74rem;
  font-weight: 600;
  color: var(--hexlm-ink-muted);
  background: var(--hexlm-surface-elevated);
  border: 1px solid var(--hexlm-border);
  cursor: pointer;
}

.hx-win-btn:hover {
  color: var(--hexlm-ink);
  border-color: var(--hexlm-border-strong);
}

.hx-mockup-img-btn {
  display: block;
  width: 100%;
  padding: 0;
  border: none;
  background: #070b09;
  cursor: zoom-in;
}

.hx-mockup-img-btn img {
  display: block;
  width: 100%;
  height: auto;
  aspect-ratio: 16 / 10;
  object-fit: cover;
  object-position: top center;
}

.hx-mockup-foot {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem 1rem;
  padding: 0.95rem 1.2rem;
  border-top: 1px solid var(--hexlm-border);
  background: var(--hexlm-surface);
}

.hx-mockup-foot strong {
  display: block;
  font-size: 0.94rem;
  color: var(--hexlm-ink);
}

.hx-mockup-foot span {
  font-size: 0.82rem;
  color: var(--hexlm-ink-muted);
}

.hx-mini-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 0.4rem;
}

.hx-mini-tags span {
  padding: 0.2rem 0.6rem;
  border-radius: 999px;
  font-size: 0.74rem;
  font-weight: 600;
  color: var(--vp-c-brand-1);
  background: var(--vp-c-brand-soft);
}

/* Row 2 & 4 Interactive Sub-Pills & Mini-Demos */
.hx-bento-half {
  display: flex;
  flex-direction: column;
}

.hx-mini-pills {
  margin: 1.25rem 0 1rem;
  display: flex;
  flex-wrap: wrap;
  gap: 0.45rem;
}

.hx-sub-pill {
  padding: 0.34rem 0.78rem;
  border-radius: 9px;
  font-size: 0.8rem;
  font-weight: 600;
  color: var(--hexlm-ink-muted);
  background: var(--hexlm-surface);
  border: 1px solid var(--hexlm-border);
  cursor: pointer;
  transition: all 0.14s ease;
}

.hx-sub-pill:hover {
  color: var(--hexlm-ink);
  border-color: var(--hexlm-border-strong);
}

.hx-sub-pill.active {
  color: #ffffff;
  background: #0f172a;
  border-color: #0f172a;
}

:global(.dark) .hx-sub-pill.active {
  color: #052e16;
  background: #34d399;
  border-color: #34d399;
}

.hx-sim-card {
  margin-top: auto;
  padding: 1.15rem 1.25rem;
  border-radius: 16px;
  border: 1px solid var(--hexlm-border);
  background: var(--hexlm-surface);
  box-shadow: 0 14px 32px -22px rgba(0, 0, 0, 0.18);
}

.hx-sim-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  padding-bottom: 0.8rem;
  margin-bottom: 0.8rem;
  border-bottom: 1px dashed var(--hexlm-border);
}

.hx-sim-head code {
  font-family: var(--vp-font-family-mono);
  font-size: 0.82rem;
  font-weight: 700;
  color: var(--hexlm-ink);
}

.hx-sim-head strong {
  font-size: 0.9rem;
  color: var(--hexlm-ink);
}

.hx-sim-badge {
  padding: 0.18rem 0.55rem;
  border-radius: 6px;
  font-size: 0.72rem;
  font-weight: 700;
  font-family: var(--vp-font-family-mono);
}

.hx-badge-ok {
  color: #047857;
  background: rgba(16, 185, 129, 0.14);
}
:global(.dark) .hx-badge-ok { color: #34d399; }

.hx-badge-lavender {
  color: #6d28d9;
  background: rgba(139, 92, 246, 0.14);
}
:global(.dark) .hx-badge-lavender { color: #c4b5fd; }

.hx-sim-rows {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 0.58rem;
}

.hx-sim-rows li {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 0.85rem;
  font-size: 0.83rem;
}

.hx-sim-k {
  color: var(--hexlm-ink-muted);
  flex-shrink: 0;
}

.hx-sim-v {
  color: var(--hexlm-ink);
  font-weight: 600;
  text-align: right;
}

.hx-com-top {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 0.75rem;
}

.hx-com-name {
  font-size: 0.96rem;
  font-weight: 800;
  color: var(--hexlm-ink);
}

.hx-com-channel {
  margin-top: 0.15rem;
  font-size: 0.76rem;
  color: var(--hexlm-ink-muted);
}

.hx-com-price {
  font-size: 1.25rem;
  font-weight: 900;
  letter-spacing: -0.02em;
  color: #ea580c;
}
:global(.dark) .hx-com-price { color: #fb923c; }

.hx-com-status {
  margin: 0.75rem 0 0.85rem;
  padding: 0.34rem 0.65rem;
  border-radius: 8px;
  font-size: 0.78rem;
  font-weight: 700;
  color: #047857;
  background: rgba(16, 185, 129, 0.12);
}
:global(.dark) .hx-com-status { color: #34d399; }

/* Row 3 Full-Width Split SDK Card */
.hx-bento-split {
  display: grid;
  grid-template-columns: minmax(0, 0.88fr) minmax(0, 1.15fr);
  gap: 2rem;
  align-items: center;
}

.hx-sdk-pills {
  margin-top: 1.25rem;
  display: flex;
  flex-wrap: wrap;
  gap: 0.5rem;
}

.hx-sdk-pill {
  padding: 0.45rem 0.95rem;
  border-radius: 10px;
  font-size: 0.86rem;
  font-weight: 700;
  color: var(--hexlm-ink-muted);
  background: var(--hexlm-surface);
  border: 1px solid var(--hexlm-border-strong);
  cursor: pointer;
  transition: all 0.14s ease;
}

.hx-sdk-pill.active {
  color: #ffffff;
  background: linear-gradient(135deg, #10b981 0%, #059669 100%);
  border-color: transparent;
  box-shadow: 0 8px 20px -8px rgba(16, 185, 129, 0.72);
}

.hx-sdk-feature-pills {
  margin-top: 1rem;
  display: flex;
  flex-wrap: wrap;
  gap: 0.45rem;
}

.hx-sdk-feature-pills span {
  padding: 0.24rem 0.62rem;
  border-radius: 8px;
  font-size: 0.76rem;
  font-weight: 600;
  color: var(--hexlm-ink-muted);
  background: var(--hexlm-surface);
  border: 1px solid var(--hexlm-border);
}

.hx-code-card {
  border-radius: 16px;
  overflow: hidden;
  border: 1px solid rgba(52, 211, 153, 0.24);
  background: var(--hexlm-code-bg);
  box-shadow: 0 22px 50px -24px rgba(0, 0, 0, 0.45);
}

.hx-code-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0.62rem 1rem;
  border-bottom: 1px solid rgba(255, 255, 255, 0.08);
  background: rgba(255, 255, 255, 0.03);
}

.hx-code-badge {
  font-family: var(--vp-font-family-mono);
  font-size: 0.75rem;
  color: #8ab09d;
}

.hx-code-copy {
  padding: 0.22rem 0.62rem;
  border-radius: 7px;
  font-size: 0.74rem;
  font-weight: 600;
  color: #34d399;
  background: rgba(16, 185, 129, 0.14);
  border: 1px solid rgba(52, 211, 153, 0.25);
  cursor: pointer;
}

.hx-code-pre {
  margin: 0;
  padding: 1.15rem 1.2rem;
  overflow-x: auto;
  font-family: var(--vp-font-family-mono);
  font-size: 0.81rem;
  line-height: 1.65;
  color: #d7f5e8;
}

/* Row 4 Cloud & Enterprise Widgets */
.hx-mini-json {
  margin: 0;
  padding: 0.75rem 0.9rem;
  border-radius: 10px;
  overflow-x: auto;
  font-family: var(--vp-font-family-mono);
  font-size: 0.78rem;
  line-height: 1.55;
  color: #d7f5e8;
  background: var(--hexlm-code-bg);
}

.hx-ent-card {
  margin-top: 1.25rem;
}

.hx-seat-head {
  display: flex;
  justify-content: space-between;
  font-size: 0.84rem;
  margin-bottom: 0.5rem;
}

.hx-seat-head span { color: var(--hexlm-ink-muted); font-family: var(--vp-font-family-mono); }
.hx-seat-head strong { color: var(--vp-c-brand-1); }

.hx-seat-bar {
  height: 9px;
  border-radius: 999px;
  background: var(--hexlm-surface-subtle);
  overflow: hidden;
  margin-bottom: 1rem;
}

.hx-seat-fill {
  height: 100%;
  border-radius: 999px;
  background: linear-gradient(90deg, #10b981, #34d399);
}

.hx-rbac-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0.45rem;
  margin-bottom: 0.85rem;
}

.hx-rbac-grid span {
  padding: 0.34rem 0.6rem;
  border-radius: 8px;
  font-size: 0.76rem;
  font-weight: 600;
  font-family: var(--vp-font-family-mono);
  color: var(--hexlm-ink);
  background: var(--hexlm-surface-elevated);
  border: 1px solid var(--hexlm-border);
}

.hx-shield-row {
  display: flex;
  flex-wrap: wrap;
  gap: 0.55rem 0.9rem;
  font-size: 0.78rem;
  font-weight: 600;
  color: var(--vp-c-brand-1);
}

/* 3. Persona Workflow Switcher */
.hx-persona-section {
  background: var(--hexlm-surface-elevated);
  border-top: 1px solid var(--hexlm-border);
  border-bottom: 1px solid var(--hexlm-border);
}

.hx-persona-tabs {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 0.55rem;
  margin-bottom: 1.75rem;
}

.hx-persona-tab {
  padding: 0.55rem 1.2rem;
  border-radius: 999px;
  font-size: 0.9rem;
  font-weight: 700;
  color: var(--hexlm-ink-muted);
  background: var(--hexlm-surface);
  border: 1px solid var(--hexlm-border-strong);
  cursor: pointer;
  transition: all 0.15s ease;
}

.hx-persona-tab.active {
  color: #ffffff;
  background: #0f172a;
  border-color: #0f172a;
}

:global(.dark) .hx-persona-tab.active {
  color: #052e16;
  background: #34d399;
  border-color: #34d399;
}

.hx-persona-panel {
  display: grid;
  grid-template-columns: minmax(0, 1.35fr) minmax(0, 0.85fr);
  gap: 2rem;
  padding: 2.2rem;
  border-radius: 24px;
  border: 1px solid var(--hexlm-border-strong);
  background: var(--hexlm-surface);
  box-shadow: 0 20px 50px -30px rgba(0, 0, 0, 0.14);
}

.hx-persona-left h3 {
  margin: 0 0 1.25rem;
  font-size: 1.4rem;
  font-weight: 800;
  letter-spacing: -0.02em;
  color: var(--hexlm-ink);
}

.hx-step-list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 0.85rem;
}

.hx-step-list li {
  display: flex;
  align-items: flex-start;
  gap: 0.75rem;
  font-size: 0.94rem;
  line-height: 1.62;
  color: var(--hexlm-ink-muted);
}

.hx-step-num {
  padding: 0.12rem 0.48rem;
  border-radius: 7px;
  font-family: var(--vp-font-family-mono);
  font-size: 0.76rem;
  font-weight: 800;
  color: var(--vp-c-brand-1);
  background: var(--vp-c-brand-soft);
  flex-shrink: 0;
  margin-top: 2px;
}

.hx-persona-tags {
  margin-top: 1.35rem;
  display: flex;
  flex-wrap: wrap;
  gap: 0.45rem;
}

.hx-persona-tags span {
  padding: 0.24rem 0.68rem;
  border-radius: 999px;
  font-size: 0.78rem;
  font-weight: 600;
  color: var(--hexlm-ink);
  background: var(--hexlm-surface-elevated);
  border: 1px solid var(--hexlm-border);
}

.hx-persona-right {
  display: flex;
  flex-direction: column;
  justify-content: center;
  padding: 1.6rem;
  border-radius: 18px;
  background: var(--hexlm-surface-elevated);
  border: 1px solid var(--hexlm-border);
}

.hx-persona-metric {
  font-size: 2rem;
  font-weight: 900;
  letter-spacing: -0.03em;
  color: var(--vp-c-brand-1);
}

.hx-persona-metric-desc {
  margin: 0.5rem 0 1.5rem;
  font-size: 0.9rem;
  line-height: 1.65;
  color: var(--hexlm-ink-muted);
}

.hx-persona-actions {
  display: flex;
  flex-direction: column;
  gap: 0.65rem;
}

/* 4. Benchmark Metrics Strip */
.hx-metrics-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 1.15rem;
}

.hx-metric-box {
  padding: 1.5rem 1.35rem;
  border-radius: 18px;
  border: 1px solid var(--hexlm-border);
  background: var(--hexlm-surface-elevated);
}

.hx-metric-box strong {
  display: block;
  font-size: 1.9rem;
  font-weight: 900;
  letter-spacing: -0.03em;
  color: var(--vp-c-brand-1);
}

.hx-metric-box span {
  display: block;
  margin-top: 0.35rem;
  font-size: 0.94rem;
  font-weight: 700;
  color: var(--hexlm-ink);
}

.hx-metric-box p {
  margin: 0.35rem 0 0;
  font-size: 0.82rem;
  line-height: 1.55;
  color: var(--hexlm-ink-muted);
}

/* 5. FAQ Accordion */
.hx-faq-section {
  background: var(--hexlm-surface-elevated);
  border-top: 1px solid var(--hexlm-border);
  border-bottom: 1px solid var(--hexlm-border);
}

.hx-faq-wrap {
  max-width: 840px;
}

.hx-faq-list {
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
}

.hx-faq-item {
  border-radius: 16px;
  border: 1px solid var(--hexlm-border);
  background: var(--hexlm-surface);
  overflow: hidden;
  transition: border-color 0.16s ease;
}

.hx-faq-item.open {
  border-color: var(--hexlm-border-strong);
}

.hx-faq-q {
  width: 100%;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  padding: 1.15rem 1.35rem;
  border: none;
  background: transparent;
  font-size: 0.98rem;
  font-weight: 700;
  text-align: left;
  color: var(--hexlm-ink);
  cursor: pointer;
}

.hx-faq-plus {
  font-size: 1.3rem;
  font-weight: 400;
  color: var(--vp-c-brand-1);
  flex-shrink: 0;
}

.hx-faq-a {
  padding: 0 1.35rem 1.2rem;
  font-size: 0.9rem;
  line-height: 1.72;
  color: var(--hexlm-ink-muted);
}

/* 6. Dual-Track Final CTA */
.hx-cta-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 1.5rem;
}

.hx-cta-card {
  display: flex;
  flex-direction: column;
  padding: 2rem;
  border-radius: 24px;
}

.hx-cta-kicker {
  font-size: 0.78rem;
  font-weight: 700;
  letter-spacing: 0.06em;
  color: var(--vp-c-brand-1);
  margin-bottom: 0.55rem;
}

.hx-cta-card h3 {
  margin: 0 0 0.55rem;
  font-size: 1.45rem;
  font-weight: 800;
  letter-spacing: -0.02em;
  color: var(--hexlm-ink);
}

.hx-cta-card p {
  margin: 0 0 1.3rem;
  font-size: 0.92rem;
  line-height: 1.65;
  color: var(--hexlm-ink-muted);
}

.hx-cta-creds {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
  margin-bottom: 1.4rem;
}

.hx-cta-row {
  display: flex;
  align-items: center;
  gap: 0.75rem;
  padding: 0.6rem 0.85rem;
  border-radius: 10px;
  border: 1px solid var(--hexlm-border);
  background: var(--hexlm-surface);
}

.hx-cta-row span { font-size: 0.8rem; color: var(--hexlm-ink-muted); min-width: 2.4rem; }
.hx-cta-row code { flex: 1; font-family: var(--vp-font-family-mono); font-size: 0.88rem; font-weight: 700; color: var(--hexlm-ink); }
.hx-cta-row button {
  padding: 0.2rem 0.6rem;
  border-radius: 7px;
  font-size: 0.75rem;
  font-weight: 600;
  color: var(--vp-c-brand-1);
  background: var(--vp-c-brand-soft);
  border: 1px solid var(--hexlm-border);
  cursor: pointer;
}

.hx-term-box {
  margin-bottom: 1.4rem;
  border-radius: 12px;
  overflow: hidden;
  border: 1px solid rgba(52, 211, 153, 0.22);
  background: var(--hexlm-code-bg);
}

.hx-term-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0.45rem 0.85rem;
  border-bottom: 1px solid rgba(255, 255, 255, 0.08);
  font-family: var(--vp-font-family-mono);
  font-size: 0.74rem;
  color: #82a392;
}

.hx-term-head button {
  padding: 0.18rem 0.55rem;
  border-radius: 6px;
  font-size: 0.72rem;
  font-weight: 600;
  color: #34d399;
  background: rgba(16, 185, 129, 0.14);
  border: 1px solid rgba(52, 211, 153, 0.24);
  cursor: pointer;
}

.hx-term-box pre {
  margin: 0;
  padding: 0.9rem 1rem;
  overflow-x: auto;
  font-family: var(--vp-font-family-mono);
  font-size: 0.82rem;
  line-height: 1.65;
  color: #d7f5e8;
}

.hx-cta-btns {
  margin-top: auto;
  display: flex;
  flex-wrap: wrap;
  gap: 0.75rem;
}

/* Lightbox */
.hx-lightbox {
  position: fixed;
  inset: 0;
  z-index: 200;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 1.5rem;
  background: rgba(3, 7, 5, 0.86);
  backdrop-filter: blur(8px);
}

.hx-lightbox-panel {
  max-width: min(1320px, 95vw);
  max-height: 92vh;
  border-radius: 16px;
  border: 1px solid rgba(52, 211, 153, 0.3);
  background: #0b120f;
  overflow: hidden;
  box-shadow: 0 32px 90px rgba(0, 0, 0, 0.7);
}

.hx-lightbox-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  padding: 0.8rem 1.1rem;
  border-bottom: 1px solid rgba(255, 255, 255, 0.08);
  color: #ecfdf5;
}

.hx-lightbox-head strong { display: block; font-size: 0.95rem; }
.hx-lightbox-head span { font-size: 0.78rem; color: #8ba89a; font-family: var(--vp-font-family-mono); }

.hx-lightbox-close {
  width: 32px;
  height: 32px;
  border-radius: 8px;
  border: 1px solid rgba(255, 255, 255, 0.14);
  background: rgba(255, 255, 255, 0.06);
  color: #ecfdf5;
  font-size: 0.95rem;
  cursor: pointer;
}

.hx-lightbox-panel img {
  display: block;
  max-width: 100%;
  max-height: calc(92vh - 64px);
  width: auto;
  height: auto;
}

/* Responsive */
@media (max-width: 980px) {
  .hx-bento-two,
  .hx-bento-split,
  .hx-persona-panel,
  .hx-cta-grid {
    grid-template-columns: 1fr;
  }

  .hx-metrics-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 640px) {
  .hx-hero {
    padding: 3.5rem 0 3rem;
  }

  .hx-bento-big,
  .hx-bento-half,
  .hx-bento-split,
  .hx-persona-panel {
    padding: 1.35rem;
  }

  .hx-metrics-grid {
    grid-template-columns: 1fr;
  }

  .hx-win-url {
    display: none;
  }
}
</style>
