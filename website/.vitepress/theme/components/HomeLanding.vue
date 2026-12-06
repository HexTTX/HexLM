<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useData } from 'vitepress'
import OriginStoryStage from './OriginStoryStage.vue'

const { isDark } = useData()

interface ConsoleView {
  id: string
  tab: string
  path: string
  caption: string
  imageDark: string
  imageLight?: string
}

const consoleViews: ConsoleView[] = [
  {
    id: 'dashboard',
    tab: '运行概况',
    path: '/dashboard/overview',
    caption: '内建全国与海外归属地热力图、24H / 7D 多维请求趋势与多软件线活跃状态。',
    imageDark: '/screenshots/HexLM-Dashboard-Dark.png',
    imageLight: '/screenshots/HexLM-Dashboard-Light.png',
  },
  {
    id: 'users',
    tab: '用户档案',
    path: '/license/users',
    caption: '同一列表管理硬锁、账号与卡密身份，支持暂停计时、人工冻结与多维筛选。',
    imageDark: '/screenshots/HexLM-License-Users.png',
  },
  {
    id: 'cards',
    tab: '卡密批次',
    path: '/license/cards',
    caption: '按试用发放、自助商城与游商批发归类批次，实时统计未兑、已兑与吊销状态。',
    imageDark: '/screenshots/HexLM-License-Cards.png',
  },
  {
    id: 'orders',
    tab: '商城订单',
    path: '/market/orders',
    caption: '统一追踪自助网店与游商批发订单，自动履约发卡并与收款通道对账。',
    imageDark: '/screenshots/HexLM-Market-Orders.png',
  },
  {
    id: 'apidocs',
    tab: '接口文档',
    path: '/docs/api',
    caption: '随二进制内置 50 个终端与管理接口文档，附常见业务码排查表与示例。',
    imageDark: '/screenshots/HexLM-Api-Docs.png',
  },
]

const activeViewId = ref('dashboard')
const previewTheme = ref<'light' | 'dark'>('light')
const lightboxOpen = ref(false)

watch(isDark, (dark) => {
  previewTheme.value = dark ? 'dark' : 'light'
})

const activeView = computed(
  () => consoleViews.find((v) => v.id === activeViewId.value) ?? consoleViews[0],
)

const activeImage = computed(() => {
  if (activeView.value.imageLight && previewTheme.value === 'light') {
    return activeView.value.imageLight
  }
  return activeView.value.imageDark
})

const canToggleTheme = computed(() => Boolean(activeView.value.imageLight))

const capabilities = [
  {
    title: '加密二进制协议 /term',
    desc: '70 字节紧凑帧头、RFC 9180 HPKE 密钥引导、双向会话密钥与服务端 Ed25519 离线租约验签。',
    link: '/docs/architecture',
    linkText: '协议规范',
    icon: 'shield',
  },
  {
    title: '四端原生 SDK 与加壳防护',
    desc: 'Go、C++（支持静态链接入壳）、C# 与 Python 共享统一语义，内建 SPKI 证书锁定与防降级校验。',
    link: '/integration/packed-host-security',
    linkText: '加壳接入清单',
    icon: 'code',
  },
  {
    title: '卡密、网店与三级游商',
    desc: '原生支持时卡、点卡与永久授权，内置自助网店、多通道收款对账、批发阶梯与佣金账本。',
    link: '/docs/cloud-and-commerce',
    linkText: '商业体系',
    icon: 'card',
  },
  {
    title: '五大云原语付费门控',
    desc: '云变量、云函数短期 STS、云链接、云推送与托管直传均实时校验有效权益与版本锁。',
    link: '/docs/cloud-and-commerce',
    linkText: '云原语文档',
    icon: 'cloud',
  },
  {
    title: '企业席位与安全治理',
    desc: '独立 /org-portal 企业门户管理共享/独享席位；后台配备四角色 RBAC、Passkey/TOTP 与 Redis 原子风控。',
    link: '/docs/security-and-ops',
    linkText: '安全与运维',
    icon: 'users',
  },
  {
    title: '单二进制交付与平滑扩容',
    desc: '前端控制台静态嵌入 Go 二进制，SQLite 单机即开即用，增长后经 dbmigrate 平滑迁至 MySQL / PG + Redis。',
    link: '/deploy/capacity',
    linkText: '容量水位',
    icon: 'server',
  },
]

const sdkSnippets = [
  {
    id: 'go',
    label: 'Go',
    meta: 'sdk/go v1.0.1',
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

att, err := client.Attest(ctx, hostNonce)
vars, err := client.FetchVars(ctx, "runtime_policy")`,
  },
  {
    id: 'cpp',
    label: 'C++',
    meta: 'MSVC x64/x86 · hexlm_static.lib',
    code: `#define HEXLM_STATIC
#include <hexlm/hexlm.h>

hexlm_config_t cfg{};
cfg.server_url         = "https://lm.example.com";
cfg.software_id        = "Hex-LINE-ID";
cfg.version_id         = "Hex-VER-ID";
cfg.version_key        = "hlmv1:YOUR_VERSION_PUBLIC_KEY";
cfg.pin_mode           = "strict";
cfg.min_manifest_epoch = 1;
cfg.isolate_session    = 1;

hexlm_client_t* cli = nullptr;
hexlm_create(&cfg, &cli);
if (hexlm_resume(cli) == HEXLM_ERR_SIGN_IN_REQUIRED) {
    hexlm_sign_in_card(cli, card_code, nullptr);
}

hexlm_attest_result_t att{};
hexlm_attest(cli, host_nonce, 16, &att);`,
  },
  {
    id: 'csharp',
    label: 'C#',
    meta: '.NET 8 & .NET 4.6.2',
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
    meta: 'Python 3.10+ Wheel',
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
  () => sdkSnippets.find((s) => s.id === activeSdkId.value) ?? sdkSnippets[0],
)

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
    }, 1600)
  } catch {
    copiedKey.value = null
  }
}

function onKeydown(e: KeyboardEvent) {
  if (e.key === 'Escape' && lightboxOpen.value) {
    lightboxOpen.value = false
  }
}

onMounted(() => {
  previewTheme.value = isDark.value ? 'dark' : 'light'
  window.addEventListener('keydown', onKeydown)
})

onBeforeUnmount(() => {
  window.removeEventListener('keydown', onKeydown)
})
</script>

<template>
  <div class="hx-home">
    <!-- 1. Calm Editorial Hero + Live Console Showcase -->
    <section class="hx-hero">
      <div class="hx-wrap">
        <div class="hx-hero-head">
          <a class="hx-ver-link" href="/changelog/">
            <span class="hx-ver-dot" />
            <span>v3.8.3</span>
            <span class="hx-sep">·</span>
            <span>Apache 2.0 开源</span>
            <span aria-hidden="true">→</span>
          </a>

          <h1>开源自托管的商业软件网络授权系统</h1>

          <p class="hx-lead">
            二进制加密终端协议、四端原生 SDK、自助商城、游商分销、企业席位与五大云原语——内嵌完整管理台，单二进制 3 分钟私有化部署。
          </p>

          <div class="hx-actions">
            <a
              class="hx-btn-primary"
              href="https://demo.hexlm.org/login"
              target="_blank"
              rel="noopener noreferrer"
            >
              进入在线演示 ↗
            </a>
            <a class="hx-btn-outline" href="/deploy/">
              快速部署
            </a>
            <a
              class="hx-btn-text"
              href="https://github.com/HexTTX/HexLM"
              target="_blank"
              rel="noopener noreferrer"
            >
              GitHub 源码 ↗
            </a>
          </div>

          <!-- Compact Console-Style Public Demo Bar -->
          <div class="hx-cred-bar">
            <span class="hx-cred-label">公开只读体验</span>
            <span class="hx-cred-div" aria-hidden="true" />
            <button type="button" class="hx-cred-item" @click="copyText('u', 'demo')">
              <span class="k">账号</span>
              <code>demo</code>
              <span class="act">{{ copiedKey === 'u' ? '已复制' : '复制' }}</span>
            </button>
            <button type="button" class="hx-cred-item" @click="copyText('p', 'HexLM@Demo2026')">
              <span class="k">密码</span>
              <code>HexLM@Demo2026</code>
              <span class="act">{{ copiedKey === 'p' ? '已复制' : '复制' }}</span>
            </button>
            <a class="hx-cred-more" href="/demo/">说明 →</a>
          </div>
        </div>

        <!-- Real Console Preview framed with HexLM's own segmented bar -->
        <div class="hx-console-box">
          <div class="hx-console-toolbar">
            <div class="hx-seg-track" role="tablist" aria-label="控制台模块切换">
              <button
                v-for="v in consoleViews"
                :key="v.id"
                type="button"
                role="tab"
                :aria-selected="activeViewId === v.id"
                class="hx-seg-btn"
                :class="{ active: activeViewId === v.id }"
                @click="activeViewId = v.id"
              >
                {{ v.tab }}
              </button>
            </div>

            <div class="hx-console-meta">
              <code class="hx-route-pill">demo.hexlm.org{{ activeView.path }}</code>
              <button
                v-if="canToggleTheme"
                type="button"
                class="hx-tool-btn"
                @click="previewTheme = previewTheme === 'dark' ? 'light' : 'dark'"
              >
                {{ previewTheme === 'dark' ? '浅色' : '深色' }}
              </button>
              <button type="button" class="hx-tool-btn" @click="lightboxOpen = true">
                放大
              </button>
            </div>
          </div>

          <button
            type="button"
            class="hx-console-viewport"
            :aria-label="`放大查看：${activeView.tab}`"
            @click="lightboxOpen = true"
          >
            <img
              :key="activeImage"
              :src="activeImage"
              :alt="`HexLM ${activeView.tab}`"
              width="1440"
              height="900"
            />
          </button>

          <div class="hx-console-foot">
            <span>{{ activeView.caption }}</span>
            <a href="https://demo.hexlm.org/login" target="_blank" rel="noopener noreferrer">
              在演示站中查看 ↗
            </a>
          </div>
        </div>

        <!-- Quiet 4-Cell Engineering Fact Strip -->
        <div class="hx-fact-strip">
          <div class="hx-fact">
            <strong>70 B</strong>
            <span>终端二进制帧头，180s 长连接单次心跳 ~0.4 KB</span>
          </div>
          <div class="hx-fact">
            <strong>20,000+</strong>
            <span>4C4G 成熟库实测稳态并发在线，心跳 P99 33.2 ms</span>
          </div>
          <div class="hx-fact">
            <strong>4 端原生</strong>
            <span>Go · C++ · C# · Python 统一运行时与密码学测试向量</span>
          </div>
          <div class="hx-fact">
            <strong>单二进制</strong>
            <span>内嵌前端与 SQLite 起步，支持平滑迁移至 MySQL / PG + Redis</span>
          </div>
        </div>
      </div>
    </section>

    <!-- 2. Restrained 2x3 Architectural Capabilities Grid -->
    <section class="hx-sec hx-sec-muted">
      <div class="hx-wrap">
        <div class="hx-sec-head">
          <h2>核心能力</h2>
          <p>围绕真实商业软件交付与防破解需求设计，不堆砌花哨概念，每一项均已在生产落地。</p>
        </div>

        <div class="hx-cap-grid">
          <article v-for="cap in capabilities" :key="cap.title" class="hx-cap-card">
            <div class="hx-cap-icon" aria-hidden="true">
              <svg v-if="cap.icon === 'shield'" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65">
                <path d="M12 3l7 4v5c0 5-3.5 8.5-7 9-3.5-.5-7-4-7-9V7l7-4z" />
                <path d="M9.5 12l1.8 1.8L15 10" stroke-linecap="round" stroke-linejoin="round" />
              </svg>
              <svg v-else-if="cap.icon === 'code'" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65">
                <path d="M8 9l-3 3 3 3M16 9l3 3-3 3M14 5l-4 14" stroke-linecap="round" stroke-linejoin="round" />
              </svg>
              <svg v-else-if="cap.icon === 'card'" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65">
                <rect x="3" y="5" width="18" height="14" rx="2" />
                <path d="M3 10h18M7 15h4" stroke-linecap="round" />
              </svg>
              <svg v-else-if="cap.icon === 'cloud'" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65">
                <path d="M7 18a4 4 0 0 1-.8-7.92A5.5 5.5 0 0 1 17 8.5a4.5 4.5 0 0 1 1 8.88" stroke-linecap="round" stroke-linejoin="round" />
                <path d="M12 12v8m0-8l-2.5 2.5M12 12l2.5 2.5" stroke-linecap="round" stroke-linejoin="round" />
              </svg>
              <svg v-else-if="cap.icon === 'users'" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65">
                <path d="M17 21v-2a4 4 0 0 0-4-4H5a4 4 0 0 0-4 4v2" />
                <circle cx="9" cy="7" r="4" />
                <path d="M23 21v-2a4 4 0 0 0-3-3.87M16 3.13a4 4 0 0 1 0 7.75" stroke-linecap="round" />
              </svg>
              <svg v-else viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65">
                <rect x="3" y="4" width="18" height="6" rx="1.5" />
                <rect x="3" y="14" width="18" height="6" rx="1.5" />
                <circle cx="7" cy="7" r="0.8" fill="currentColor" />
                <circle cx="7" cy="17" r="0.8" fill="currentColor" />
              </svg>
            </div>
            <h3>{{ cap.title }}</h3>
            <p>{{ cap.desc }}</p>
            <a class="hx-cap-link" :href="cap.link">{{ cap.linkText }} →</a>
          </article>
        </div>
      </div>
    </section>

    <!-- 3. Clean Console-Style SDK Quickstart -->
    <section class="hx-sec">
      <div class="hx-wrap hx-sdk-layout">
        <div class="hx-sdk-info">
          <span class="hx-kicker">客户端接入</span>
          <h2>15 行代码完成安全授权闭环</h2>
          <p>
            SDK 内部统一处理 HPKE 密钥协商、防重放序号、120s 抖动心跳与设备链无感续签。业务代码只需关注初始化、登录与租约验签三步。
          </p>

          <ol class="hx-steps">
            <li>
              <code>01</code>
              <div>
                <strong>New / Create</strong>
                <span>配置服务器地址、版本公钥、SPKI 证书锁定与最低更新纪元。</span>
              </div>
            </li>
            <li>
              <code>02</code>
              <div>
                <strong>Resume → SignIn</strong>
                <span>优先复用设备链免登；首次或失效时引导账密、卡密、硬锁或 OAuth 登录。</span>
              </div>
            </li>
            <li>
              <code>03</code>
              <div>
                <strong>Attest 租约验签</strong>
                <span>携带宿主随机挑战验证服务端 Ed25519 签名，而非依赖本地内存状态。</span>
              </div>
            </li>
          </ol>

          <div class="hx-sdk-links">
            <a class="hx-btn-outline" href="/integration/">四端接入指南 →</a>
            <a class="hx-btn-text" href="/integration/packed-host-security">加壳宿主安全清单</a>
          </div>
        </div>

        <div class="hx-code-panel">
          <div class="hx-code-head">
            <div class="hx-code-tabs" role="tablist" aria-label="SDK 语言切换">
              <button
                v-for="s in sdkSnippets"
                :key="s.id"
                type="button"
                role="tab"
                :aria-selected="activeSdkId === s.id"
                class="hx-code-tab"
                :class="{ active: activeSdkId === s.id }"
                @click="activeSdkId = s.id"
              >
                {{ s.label }}
              </button>
            </div>
            <div class="hx-code-right">
              <span>{{ activeSdk.meta }}</span>
              <button type="button" @click="copyText(`sdk-${activeSdk.id}`, activeSdk.code)">
                {{ copiedKey === `sdk-${activeSdk.id}` ? '已复制' : '复制' }}
              </button>
            </div>
          </div>
          <pre class="hx-code-body"><code>{{ activeSdk.code }}</code></pre>
        </div>
      </div>
    </section>

    <!-- 4. Restrained 4-Act Origin Story + Author's Letter -->
    <OriginStoryStage />

    <!-- 5. Quiet Two-Column Start Band -->
    <section class="hx-sec hx-sec-muted">
      <div class="hx-wrap hx-start-grid">
        <div class="hx-start-card">
          <span class="hx-kicker">在线演示</span>
          <h3>先在演示控制台看一看</h3>
          <p>
            公开只读账号可完整浏览全站模块与 50 个交互式接口文档，每 6 小时自动复位。
          </p>
          <div class="hx-start-creds">
            <div>
              <span>账号</span>
              <code>demo</code>
              <button type="button" @click="copyText('f-u', 'demo')">
                {{ copiedKey === 'f-u' ? '已复制' : '复制' }}
              </button>
            </div>
            <div>
              <span>密码</span>
              <code>HexLM@Demo2026</code>
              <button type="button" @click="copyText('f-p', 'HexLM@Demo2026')">
                {{ copiedKey === 'f-p' ? '已复制' : '复制' }}
              </button>
            </div>
          </div>
          <div class="hx-start-actions">
            <a
              class="hx-btn-primary"
              href="https://demo.hexlm.org/login"
              target="_blank"
              rel="noopener noreferrer"
            >
              打开 demo.hexlm.org ↗
            </a>
            <a class="hx-btn-outline" href="/demo/">演示说明</a>
          </div>
        </div>

        <div class="hx-start-card">
          <span class="hx-kicker">私有化部署</span>
          <h3>3 分钟部署到自己的服务器</h3>
          <p>
            官方脚本自动完成模式选择、密钥保留、版本化迁移与 Nginx / Caddy 180s 长连接配置。
          </p>
          <div class="hx-start-term">
            <div class="hx-start-term-bar">
              <span>bash</span>
              <button type="button" @click="copyText('deploy', deployCommand)">
                {{ copiedKey === 'deploy' ? '已复制' : '复制' }}
              </button>
            </div>
            <pre><code>{{ deployCommand }}</code></pre>
          </div>
          <div class="hx-start-actions">
            <a class="hx-btn-outline" href="/deploy/">部署文档 →</a>
            <a class="hx-btn-text" href="/changelog/">更新日志</a>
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
        :aria-label="activeView.tab"
        @click.self="lightboxOpen = false"
      >
        <div class="hx-lightbox-box">
          <div class="hx-lightbox-bar">
            <span>demo.hexlm.org{{ activeView.path }}</span>
            <button type="button" aria-label="关闭" @click="lightboxOpen = false">✕</button>
          </div>
          <img :src="activeImage" :alt="activeView.tab" />
        </div>
      </div>
    </Teleport>
  </div>
</template>

<style scoped>
.hx-home {
  color: var(--hx-ink);
  background: var(--hx-bg);
}

.hx-wrap {
  max-width: 1120px;
  margin: 0 auto;
  padding: 0 1.5rem;
}

/* 1. Hero */
.hx-hero {
  padding: 3.75rem 0 4rem;
  background: var(--hx-bg);
}

.hx-hero-head {
  max-width: 760px;
  margin: 0 auto 2.5rem;
  text-align: center;
}

.hx-ver-link {
  display: inline-flex;
  align-items: center;
  gap: 0.4rem;
  padding: 0.28rem 0.78rem;
  border-radius: 999px;
  font-size: 0.8rem;
  font-weight: 500;
  color: var(--hx-ink-2);
  background: var(--hx-surface);
  border: 1px solid var(--hx-border);
  text-decoration: none;
  transition: border-color 150ms ease, color 150ms ease;
}

.hx-ver-link:hover {
  color: var(--hx-ink);
  border-color: var(--hx-border-hover);
}

.hx-ver-dot {
  width: 6px;
  height: 6px;
  border-radius: 999px;
  background: var(--hx-primary);
}

.hx-sep {
  opacity: 0.4;
}

.hx-hero-head h1 {
  margin: 1.25rem 0 0.9rem;
  font-size: clamp(2rem, 4.2vw, 3rem);
  font-weight: 700;
  line-height: 1.2;
  letter-spacing: -0.03em;
  color: var(--hx-ink);
}

.hx-lead {
  margin: 0 auto;
  max-width: 620px;
  font-size: 1.02rem;
  line-height: 1.72;
  color: var(--hx-ink-2);
}

.hx-actions {
  margin-top: 1.65rem;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: center;
  gap: 0.7rem;
}

.hx-btn-primary {
  display: inline-flex;
  align-items: center;
  padding: 0.66rem 1.3rem;
  border-radius: var(--hx-radius);
  font-size: 0.92rem;
  font-weight: 600;
  text-decoration: none;
  color: #ffffff;
  background: var(--hx-primary);
  transition: background 150ms ease;
}

.hx-btn-primary:hover {
  background: var(--hx-primary-hover);
}

.hx-btn-outline {
  display: inline-flex;
  align-items: center;
  padding: 0.64rem 1.2rem;
  border-radius: var(--hx-radius);
  font-size: 0.92rem;
  font-weight: 500;
  text-decoration: none;
  color: var(--hx-ink);
  background: var(--hx-card);
  border: 1px solid var(--hx-border);
  transition: border-color 150ms ease, background 150ms ease;
}

.hx-btn-outline:hover {
  border-color: var(--hx-border-hover);
  background: var(--hx-surface);
}

.hx-btn-text {
  display: inline-flex;
  align-items: center;
  padding: 0.64rem 0.75rem;
  font-size: 0.9rem;
  font-weight: 500;
  text-decoration: none;
  color: var(--hx-ink-2);
}

.hx-btn-text:hover {
  color: var(--hx-ink);
}

/* Inline Console-Style Demo Credential Bar */
.hx-cred-bar {
  margin: 1.35rem auto 0;
  display: inline-flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: center;
  gap: 0.5rem 0.75rem;
  padding: 0.45rem 0.85rem;
  border-radius: var(--hx-radius);
  border: 1px solid var(--hx-border);
  background: var(--hx-surface);
  font-size: 0.8rem;
}

.hx-cred-label {
  font-weight: 600;
  color: var(--hx-ink-2);
}

.hx-cred-div {
  width: 1px;
  height: 14px;
  background: var(--hx-border);
}

.hx-cred-item {
  display: inline-flex;
  align-items: center;
  gap: 0.38rem;
  padding: 0.2rem 0.52rem;
  border-radius: var(--hx-radius-sm);
  border: 1px solid var(--hx-border);
  background: var(--hx-card);
  color: var(--hx-ink);
  font-size: 0.79rem;
  cursor: pointer;
}

.hx-cred-item:hover {
  border-color: var(--hx-border-hover);
}

.hx-cred-item .k {
  color: var(--hx-ink-3);
  font-size: 0.74rem;
}

.hx-cred-item code {
  font-family: var(--vp-font-family-mono);
  font-weight: 600;
}

.hx-cred-item .act {
  color: var(--hx-primary);
  font-size: 0.74rem;
  font-weight: 600;
}

.hx-cred-more {
  font-size: 0.79rem;
  font-weight: 500;
  color: var(--hx-primary);
  text-decoration: none;
}

.hx-cred-more:hover {
  text-decoration: underline;
}

/* Console Showcase (exact HexLM admin layout feel) */
.hx-console-box {
  border-radius: var(--hx-radius-lg);
  border: 1px solid var(--hx-border);
  background: var(--hx-surface);
  overflow: hidden;
}

.hx-console-toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  padding: 0.65rem 0.9rem;
  border-bottom: 1px solid var(--hx-border);
  background: var(--hx-card);
}

.hx-seg-track {
  display: inline-flex;
  flex-wrap: wrap;
  gap: 2px;
  padding: 3px;
  border-radius: 9px;
  background: var(--hx-surface-2);
}

.hx-seg-btn {
  padding: 0.34rem 0.8rem;
  border-radius: 7px;
  border: none;
  background: transparent;
  font-size: 0.82rem;
  font-weight: 500;
  color: var(--hx-ink-2);
  cursor: pointer;
  transition: background 180ms var(--hx-ease), color 180ms var(--hx-ease);
}

.hx-seg-btn:hover {
  color: var(--hx-ink);
}

.hx-seg-btn.active {
  color: #ffffff;
  background: var(--hx-primary);
  font-weight: 600;
}

.hx-console-meta {
  display: inline-flex;
  align-items: center;
  gap: 0.45rem;
}

.hx-route-pill {
  padding: 0.24rem 0.6rem;
  border-radius: var(--hx-radius-sm);
  font-family: var(--vp-font-family-mono);
  font-size: 0.75rem;
  color: var(--hx-ink-3);
  background: var(--hx-surface);
  border: 1px solid var(--hx-border);
}

.hx-tool-btn {
  padding: 0.24rem 0.6rem;
  border-radius: var(--hx-radius-sm);
  font-size: 0.76rem;
  font-weight: 500;
  color: var(--hx-ink-2);
  background: var(--hx-surface);
  border: 1px solid var(--hx-border);
  cursor: pointer;
}

.hx-tool-btn:hover {
  color: var(--hx-ink);
  border-color: var(--hx-border-hover);
}

.hx-console-viewport {
  display: block;
  width: 100%;
  padding: 0;
  border: none;
  background: #141414;
  cursor: zoom-in;
}

.hx-console-viewport img {
  display: block;
  width: 100%;
  height: auto;
  aspect-ratio: 16 / 10;
  object-fit: cover;
  object-position: top center;
}

.hx-console-foot {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  padding: 0.78rem 1rem;
  border-top: 1px solid var(--hx-border);
  background: var(--hx-card);
  font-size: 0.83rem;
  color: var(--hx-ink-2);
}

.hx-console-foot a {
  font-weight: 600;
  color: var(--hx-primary);
  text-decoration: none;
  flex-shrink: 0;
}

.hx-console-foot a:hover {
  text-decoration: underline;
}

/* Quiet 4-Cell Fact Strip */
.hx-fact-strip {
  margin-top: 1.5rem;
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  border-radius: var(--hx-radius-lg);
  border: 1px solid var(--hx-border);
  background: var(--hx-surface);
  overflow: hidden;
}

.hx-fact {
  padding: 1.15rem 1.2rem;
  border-right: 1px solid var(--hx-border);
}

.hx-fact:last-child {
  border-right: none;
}

.hx-fact strong {
  display: block;
  font-size: 1.28rem;
  font-weight: 700;
  letter-spacing: -0.02em;
  color: var(--hx-ink);
}

.hx-fact span {
  display: block;
  margin-top: 0.3rem;
  font-size: 0.8rem;
  line-height: 1.5;
  color: var(--hx-ink-2);
}

/* Shared Sections */
.hx-sec {
  padding: 4.25rem 0;
  border-top: 1px solid var(--hx-border);
  background: var(--hx-bg);
}

.hx-sec-muted {
  background: var(--hx-surface);
}

.hx-sec-head {
  margin-bottom: 2rem;
  max-width: 640px;
}

.hx-sec-head h2 {
  margin: 0;
  font-size: clamp(1.35rem, 2.4vw, 1.75rem);
  font-weight: 650;
  letter-spacing: -0.02em;
  color: var(--hx-ink);
}

.hx-sec-head p {
  margin: 0.5rem 0 0;
  font-size: 0.94rem;
  line-height: 1.65;
  color: var(--hx-ink-2);
}

.hx-kicker {
  display: inline-block;
  font-size: 0.78rem;
  font-weight: 600;
  color: var(--hx-primary);
  margin-bottom: 0.45rem;
}

/* 2x3 Capabilities Grid */
.hx-cap-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 1rem;
}

.hx-cap-card {
  display: flex;
  flex-direction: column;
  padding: 1.35rem;
  border-radius: var(--hx-radius-lg);
  border: 1px solid var(--hx-border);
  background: var(--hx-card);
  transition: border-color 150ms ease;
}

.hx-cap-card:hover {
  border-color: var(--hx-border-hover);
}

.hx-cap-icon {
  width: 34px;
  height: 34px;
  border-radius: 8px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  color: var(--hx-primary);
  background: var(--hx-primary-soft);
  margin-bottom: 0.9rem;
}

.hx-cap-icon svg {
  width: 18px;
  height: 18px;
}

.hx-cap-card h3 {
  margin: 0 0 0.45rem;
  font-size: 1rem;
  font-weight: 650;
  color: var(--hx-ink);
}

.hx-cap-card p {
  margin: 0;
  font-size: 0.86rem;
  line-height: 1.65;
  color: var(--hx-ink-2);
}

.hx-cap-link {
  margin-top: auto;
  padding-top: 0.95rem;
  font-size: 0.82rem;
  font-weight: 600;
  color: var(--hx-primary);
  text-decoration: none;
}

.hx-cap-link:hover {
  text-decoration: underline;
}

/* SDK Split Block */
.hx-sdk-layout {
  display: grid;
  grid-template-columns: minmax(0, 0.9fr) minmax(0, 1.15fr);
  gap: 2.25rem;
  align-items: start;
}

.hx-sdk-info h2 {
  margin: 0;
  font-size: clamp(1.35rem, 2.4vw, 1.75rem);
  font-weight: 650;
  letter-spacing: -0.02em;
  color: var(--hx-ink);
}

.hx-sdk-info > p {
  margin: 0.65rem 0 1.25rem;
  font-size: 0.92rem;
  line-height: 1.7;
  color: var(--hx-ink-2);
}

.hx-steps {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 0.85rem;
}

.hx-steps li {
  display: flex;
  gap: 0.75rem;
  align-items: flex-start;
}

.hx-steps code {
  padding: 0.14rem 0.42rem;
  border-radius: 5px;
  font-family: var(--vp-font-family-mono);
  font-size: 0.74rem;
  font-weight: 700;
  color: var(--hx-primary);
  background: var(--hx-primary-soft);
  margin-top: 2px;
  flex-shrink: 0;
}

.hx-steps strong {
  display: block;
  font-size: 0.9rem;
  color: var(--hx-ink);
}

.hx-steps span {
  display: block;
  margin-top: 0.15rem;
  font-size: 0.83rem;
  line-height: 1.55;
  color: var(--hx-ink-2);
}

.hx-sdk-links {
  margin-top: 1.5rem;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.65rem;
}

.hx-code-panel {
  border-radius: var(--hx-radius-lg);
  border: 1px solid var(--hx-border);
  background: var(--hx-code-bg);
  overflow: hidden;
}

.hx-code-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  padding: 0.55rem 0.8rem;
  border-bottom: 1px solid rgba(255, 255, 255, 0.08);
  background: rgba(255, 255, 255, 0.02);
}

.hx-code-tabs {
  display: inline-flex;
  gap: 2px;
}

.hx-code-tab {
  padding: 0.28rem 0.68rem;
  border-radius: 6px;
  border: none;
  background: transparent;
  font-size: 0.8rem;
  font-weight: 500;
  color: #8c8c8c;
  cursor: pointer;
}

.hx-code-tab:hover {
  color: #e5e5e5;
}

.hx-code-tab.active {
  color: #ffffff;
  background: var(--hx-primary);
  font-weight: 600;
}

.hx-code-right {
  display: inline-flex;
  align-items: center;
  gap: 0.55rem;
  font-family: var(--vp-font-family-mono);
  font-size: 0.74rem;
  color: #8c8c8c;
}

.hx-code-right button {
  padding: 0.2rem 0.55rem;
  border-radius: 5px;
  border: 1px solid rgba(255, 255, 255, 0.14);
  background: transparent;
  color: #d4d4d4;
  font-size: 0.74rem;
  cursor: pointer;
}

.hx-code-right button:hover {
  color: #ffffff;
  border-color: rgba(255, 255, 255, 0.3);
}

.hx-code-body {
  margin: 0;
  padding: 1.1rem 1.2rem;
  overflow-x: auto;
  font-family: var(--vp-font-family-mono);
  font-size: 0.81rem;
  line-height: 1.65;
  color: #e5e5e5;
}

/* Start Band */
.hx-start-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 1.25rem;
}

.hx-start-card {
  display: flex;
  flex-direction: column;
  padding: 1.65rem;
  border-radius: var(--hx-radius-lg);
  border: 1px solid var(--hx-border);
  background: var(--hx-card);
}

.hx-start-card h3 {
  margin: 0 0 0.45rem;
  font-size: 1.2rem;
  font-weight: 650;
  color: var(--hx-ink);
}

.hx-start-card p {
  margin: 0 0 1.15rem;
  font-size: 0.88rem;
  line-height: 1.65;
  color: var(--hx-ink-2);
}

.hx-start-creds {
  display: flex;
  flex-direction: column;
  gap: 0.45rem;
  margin-bottom: 1.25rem;
}

.hx-start-creds > div {
  display: flex;
  align-items: center;
  gap: 0.7rem;
  padding: 0.55rem 0.8rem;
  border-radius: var(--hx-radius);
  border: 1px solid var(--hx-border);
  background: var(--hx-surface);
  font-size: 0.84rem;
}

.hx-start-creds span {
  color: var(--hx-ink-3);
  min-width: 2.2rem;
  font-size: 0.78rem;
}

.hx-start-creds code {
  flex: 1;
  font-family: var(--vp-font-family-mono);
  font-weight: 600;
  color: var(--hx-ink);
}

.hx-start-creds button {
  padding: 0.18rem 0.52rem;
  border-radius: 5px;
  border: 1px solid var(--hx-border);
  background: var(--hx-card);
  color: var(--hx-ink-2);
  font-size: 0.74rem;
  cursor: pointer;
}

.hx-start-creds button:hover {
  color: var(--hx-ink);
  border-color: var(--hx-border-hover);
}

.hx-start-term {
  margin-bottom: 1.25rem;
  border-radius: var(--hx-radius);
  border: 1px solid var(--hx-border);
  background: var(--hx-code-bg);
  overflow: hidden;
}

.hx-start-term-bar {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 0.42rem 0.8rem;
  border-bottom: 1px solid rgba(255, 255, 255, 0.08);
  font-family: var(--vp-font-family-mono);
  font-size: 0.73rem;
  color: #8c8c8c;
}

.hx-start-term-bar button {
  padding: 0.16rem 0.5rem;
  border-radius: 5px;
  border: 1px solid rgba(255, 255, 255, 0.14);
  background: transparent;
  color: #d4d4d4;
  font-size: 0.72rem;
  cursor: pointer;
}

.hx-start-term pre {
  margin: 0;
  padding: 0.85rem 0.95rem;
  overflow-x: auto;
  font-family: var(--vp-font-family-mono);
  font-size: 0.81rem;
  line-height: 1.65;
  color: #e5e5e5;
}

.hx-start-actions {
  margin-top: auto;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.65rem;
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
  background: rgba(0, 0, 0, 0.82);
}

.hx-lightbox-box {
  max-width: min(1320px, 95vw);
  max-height: 92vh;
  border-radius: var(--hx-radius-lg);
  border: 1px solid #333;
  background: #141414;
  overflow: hidden;
}

.hx-lightbox-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0.65rem 1rem;
  border-bottom: 1px solid #262626;
  font-family: var(--vp-font-family-mono);
  font-size: 0.8rem;
  color: #a3a3a3;
}

.hx-lightbox-bar button {
  width: 28px;
  height: 28px;
  border-radius: 6px;
  border: 1px solid #333;
  background: #1f1f1f;
  color: #e5e5e5;
  cursor: pointer;
}

.hx-lightbox-box img {
  display: block;
  max-width: 100%;
  max-height: calc(92vh - 52px);
  width: auto;
  height: auto;
}

/* Responsive */
@media (max-width: 960px) {
  .hx-fact-strip {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .hx-fact:nth-child(2) {
    border-right: none;
  }

  .hx-fact:nth-child(1),
  .hx-fact:nth-child(2) {
    border-bottom: 1px solid var(--hx-border);
  }

  .hx-cap-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .hx-sdk-layout,
  .hx-start-grid {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 640px) {
  .hx-hero {
    padding: 2.5rem 0 3rem;
  }

  .hx-fact-strip,
  .hx-cap-grid {
    grid-template-columns: 1fr;
  }

  .hx-fact {
    border-right: none;
    border-bottom: 1px solid var(--hx-border);
  }

  .hx-fact:last-child {
    border-bottom: none;
  }

  .hx-route-pill {
    display: none;
  }
}
</style>
