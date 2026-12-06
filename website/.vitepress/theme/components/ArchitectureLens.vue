<script setup lang="ts">
import { computed, ref } from 'vue'

type CaseId = 'dispatch' | 'dll' | 'wire' | 'chain' | 'scale' | 'ledger'

interface ScenarioNav {
  id: CaseId
  index: string
  title: string
  tag: string
}

const scenarios: ScenarioNav[] = [
  {
    id: 'dispatch',
    index: '01',
    title: '仿车站调度式心跳：车与灯各管一段',
    tag: '错峰发车 · 零写库 · HintFlag',
  },
  {
    id: 'dll',
    index: '02',
    title: '外部 hexlm.dll 被直接替换',
    tag: '静态入壳 · 宿主验签 · 功能交付',
  },
  {
    id: 'wire',
    index: '03',
    title: '抓包代理篡改或伪造踢人帧',
    tag: '70B 帧 · HPKE · 5 组域签名',
  },
  {
    id: 'chain',
    index: '04',
    title: '盗链重放、离线拨表与席位冲突',
    tag: '轮换链 · 粘性反拨 · 席位自愈',
  },
  {
    id: 'scale',
    index: '05',
    title: '两万在线遇爆破与冷启洪峰',
    tag: '395B 心跳 · 四池隔离 · 熔断',
  },
  {
    id: 'ledger',
    index: '06',
    title: '拖库、并发回调与分销套利',
    tag: '零明文卡密 · 三道对账 · 差额分润',
  },
]

const activeCase = ref<CaseId>('dispatch')

/* Case 01: Station-Dispatch Heartbeat Simulator */
type DispatchMode = 'green' | 'hint' | 'multi' | 'gate'
const dispatchMode = ref<DispatchMode>('hint')

interface DispatchStation {
  code: string
  name: string
  status: string
  tone: 'ok' | 'warn' | 'err' | 'neutral'
  detail: string
}

interface DispatchPreset {
  headline: string
  wireNote: string
  stations: DispatchStation[]
  takeaway: string
}

const dispatchPresets: Record<DispatchMode, DispatchPreset> = {
  green: {
    headline: '常规过站：绿灯直通，零落库、免去重、顺带校时与续宽限',
    wireNote: 'POST /term · Flag=PING · 180s Keep-Alive 双向仅 395 B · 跳过 NonceDedupe & AppDecrypt',
    stations: [
      {
        code: 'ST-01',
        name: '错峰发车',
        status: '120s ±10%',
        tone: 'neutral',
        detail: '客户端按 interval×(0.9..1.1) 错开班次，叠加冷启 0–3s 抖动，避免万端同秒撞站。',
      },
      {
        code: 'ST-02',
        name: '直通检票',
        status: '0 DB 读写',
        tone: 'ok',
        detail: '只带 SessionID + HMAC 验签，一次缓存读同时校验分闸、版本状态与 HardExpiresAt 硬终点。',
      },
      {
        code: 'ST-03',
        name: '站台信号灯',
        status: 'HintFlag = 0',
        tone: 'ok',
        detail: '随同一条会话读带出信号位，零额外查队列；绿灯表示当前无待取挂起消息。',
      },
      {
        code: 'ST-04',
        name: '顺路作业',
        status: '校时 + 续宽限',
        tone: 'ok',
        detail: '校准 SrvTime 时钟差、为个人硬件狗续签 GraceGrant，并把已攒满的遥测批次顺路刷出。',
      },
    ],
    takeaway: '不常驻第二条 WebSocket 长连接、不写一行数据库、不消耗业务限流桶，4C4G 20,000 在线稳态心跳 P99 仅 33.2 ms。',
  },
  hint: {
    headline: '站台亮灯：心跳只负责点亮信号灯，取件另派标准 AEAD 专列',
    wireNote: 'HintFlag = 1（受响应 HMAC 保护，中间人改不了灯）→ 客户端立刻发起 1 次 MsgFetch',
    stations: [
      {
        code: 'ST-01',
        name: '后台挂单',
        status: 'Mandatory 优先',
        tone: 'neutral',
        detail: '强制处置/到期提醒与营销通知分开排班；服务端只把会话上的 Hint 位置亮，不主动建连接推人。',
      },
      {
        code: 'ST-02',
        name: '过站见灯',
        status: 'HintFlag = 1',
        tone: 'warn',
        detail: '空闲不办业务的客户端靠心跳看见亮灯；正在办业务的客户端则直接随 Exchange 顺路搭车带回。',
      },
      {
        code: 'ST-03',
        name: '专列进站',
        status: 'ACTION_MSG_FETCH',
        tone: 'ok',
        detail: '客户端发一班标准加密日常帧走完整去重与 AEAD 解密取件，每次只装一条，强制件先于营销件。',
      },
      {
        code: 'ST-04',
        name: '签收灭灯',
        status: 'AckMsgID',
        tone: 'ok',
        detail: '下次请求携带 AckMsgID 确认回执；队列清空后 HintFlag 自动熄灭，未回执前持续重挂防漏送。',
      },
    ],
    takeaway: '彻底解开“想省双通道资源”与“空闲客户端收不到端内通知”的死结——车只管准点过站，灯只管提示有件，车与灯各管各的一段。',
  },
  multi: {
    headline: '同机多开单领队：3 个窗口共享同一班车，不重复报到不互踢',
    wireNote: 'Windows SharedState v2 · Local\\HexLM-<line>-session · 墙钟 + 单调时钟双校验',
    stations: [
      {
        code: 'ST-01',
        name: '领队窗口 #1',
        status: '发车报到',
        tone: 'ok',
        detail: '完成已验签心跳后，将最新时间戳写入受 UserSID + NO_WRITE_UP + HMAC 保护的共享内存。',
      },
      {
        code: 'ST-02',
        name: '兄弟窗口 #2/#3',
        status: '0.8 周期内免发',
        tone: 'ok',
        detail: '发车前读取 st.lastBeat()：若同机领队在 0.8 拍内刚报过到，直接复用跳过，零冗余网络包。',
      },
      {
        code: 'ST-03',
        name: '防拨表守卫',
        status: '双时钟核验',
        tone: 'neutral',
        detail: '必须同时满足墙钟前进与本地单调时钟新鲜，系统时间被回拨或冻结时绝不压制心跳续活。',
      },
      {
        code: 'ST-04',
        name: '离站收尾',
        status: '末窗还位',
        tone: 'neutral',
        detail: '3 个窗口共用同一企业浮动席位与原子递增 Seq，最后一个窗口退出时才发 SessionEnd 当场还位。',
      },
    ],
    takeaway: 'Go 与 C++ / C# / Python SDK 共用完全一致的共享内存布局；高抗逆向单实例也可设 IsolateSession: true 彻底关闭命名内核对象。',
  },
  gate: {
    headline: '过站必过检票口：绝不允许长开不关的客户端靠心跳“霸座”',
    wireNote: '状态码 62（人工冻结）/ 20（版本吊销）/ 29（踢下线）均附 hexlm/reject/v1\\0 Ed25519 签名',
    stations: [
      {
        code: 'ST-01',
        name: '检票复核',
        status: '分闸 · 版本 · 冻结',
        tone: 'warn',
        detail: '心跳虽走旁路不写库，但续 TTL 前强制检查会话所属 VersionID、软件线总分闸与人工冻结状态。',
      },
      {
        code: 'ST-02',
        name: '签名拦截',
        status: 'Status 62 / 20',
        tone: 'err',
        detail: '一旦命中冻结或版本吊销，当拍立即拒绝续期并返回版本私钥签名的认证拒绝帧（未验签拒绝帧拒收）。',
      },
      {
        code: 'ST-03',
        name: '硬终点站',
        status: 'HardExpiresAt',
        tone: 'neutral',
        detail: '心跳推不动设备链硬到期上限（带 10% 抖动），到点强制走 Reissue 换新根密钥，限制密钥暴露窗。',
      },
      {
        code: 'ST-04',
        name: '断联看门狗',
        status: '3 拍自动还位',
        tone: 'ok',
        detail: '网络黑洞或电脑合盖超过 SessionTTL（默认 3 拍 = 360s），本地看门狗自动失效、企业席位自动回池。',
      },
    ],
    takeaway: '既保证了 99.9% 正常过站的微秒级吞吐，又让版本吊销、人工冻结和企业离职踢人在一拍心跳内即刻落地。',
  },
}

const currentDispatch = computed(() => dispatchPresets[dispatchMode.value])

/* Case 02: DLL replacement vs protected host */
const dllAttackMode = ref<'forged' | 'verified'>('forged')

/* Case 03: Byte-accurate 70-byte HLMX wire frame inspector */
interface WireSeg {
  id: string
  offset: string
  size: string
  name: string
  hex: string
  aad: boolean
  summary: string
  detail: string
}

const wireSegments: WireSeg[] = [
  {
    id: 'magic',
    offset: '0..3',
    size: '4 B',
    name: 'Magic',
    hex: '48 4C 4D 58',
    aad: true,
    summary: '固定协议魔数 "HLMX"，非帧探针在进入任何密码逻辑前直接返回 HTTP 400 空体。',
    detail: '与 Ver、Flag 同属前 38 字节认证前缀，任何单字节改动都会使帧头 MAC 与 AEAD AAD 校验同时失效。',
  },
  {
    id: 'ver',
    offset: '4',
    size: '1 B',
    name: 'Ver',
    hex: '01',
    aad: true,
    summary: '协议主版本 1，禁止隐式降级到已移除的旧 JSON 接口。',
    detail: '纳入 AAD 绑定，防止中间人篡改版本号触发未定义分支。',
  },
  {
    id: 'flag',
    offset: '5',
    size: '1 B',
    name: 'Flag',
    hex: '00 / 01 / 05 / 08',
    aad: true,
    summary: '4 位路由标志（BOOT / COMP / REIS / PING），高 4 位保留位非零或非法组合 O(1) 拒收。',
    detail: '未认证的 BOOT 帧严禁开启 COMP 压缩位，彻底杜绝认证前解压炸弹；流式解压硬顶 1 MiB，帧体上限 256 KiB。',
  },
  {
    id: 'ts',
    offset: '6..13',
    size: '8 B',
    name: 'Timestamp',
    hex: '00 00 01 9A ...',
    aad: true,
    summary: '大端 Unix 毫秒时间戳：日常/心跳 ±300s 窗口，首次引导 ±48h 窗口。',
    detail: '启动自检强校验 TimeWindow <= DedupeTTL（默认 600s），配置出现防重放空窗时服务直接拒绝启动。',
  },
  {
    id: 'nonce',
    offset: '14..29',
    size: '16 B',
    name: 'Nonce',
    hex: '9F 3A 81 C4 ...',
    aad: true,
    summary: '16 字节随机防重放挑战，同时兼任 AES-GCM IV 复用探测器。',
    detail: '服务端以 (SessionID, Seq) -> Nonce 建去重表：同 Seq 同 Nonce 判重放；同 Seq 异 Nonce 判定 IV 复用，立即吊销整条会话。',
  },
  {
    id: 'seq',
    offset: '30..37',
    size: '8 B',
    name: 'Seq',
    hex: '00 00 00 00 00 00 00 2A',
    aad: true,
    summary: '单方向帧序号，与 12 字节写 IV 按 RFC 8446 风格异或生成逐帧唯一 AES-128-GCM Nonce。',
    detail: '单方向硬上限 2^24（16,777,216）帧，SDK 在触顶前静默发起 Reissue 轮换全新双向会话密钥。',
  },
  {
    id: 'mac',
    offset: '38..69',
    size: '32 B',
    name: 'Signature',
    hex: 'HMAC-SHA256 (32 B)',
    aad: false,
    summary: '请求由独立 SignKey、应答由 HKDF 派生的 RespMACKey 对前 38 字节与载荷计算 MAC。',
    detail: '首次引导与五类高敏凭证额外叠加版本 Ed25519 私钥签名，客户端按原始 Wire 字节直接剥离验签，绝不重序列化。',
  },
]

const selectedWireId = ref('seq')
const activeWireSeg = computed(
  () => wireSegments.find((s) => s.id === selectedWireId.value) ?? wireSegments[5],
)

const domainSigs = [
  { prefix: 'hexlm/lease/v1\\0', target: 'EntitlementLease', guard: '绑定 host_nonce 与到期时间，供加壳宿主独立验权' },
  { prefix: 'hexlm/reject/v1\\0', target: 'RejectPayload', guard: '吊销/踢人/冻结帧强制验签，防止代理伪造断线清链' },
  { prefix: 'hexlm/grace/v1\\0', target: 'GraceGrant', guard: '个人硬件狗离线宽限令牌，篡改本地缓存直接验签失败' },
  { prefix: 'hexlm/func-caller/v1\\0', target: 'FuncCallerClaims', guard: '120s 短期调用者声明，云函数独立验签防共享 STS 越权' },
  { prefix: 'hexlm-manifest-2\\0', target: 'UpdateManifest', guard: '纯 HTTPS + 有效期 + 单调 min_epoch 纪元，永久封杀降级回放' },
]

/* Case 04: Reissue theft / Clock rollback / Floating seat self-heal */
const chainMode = ref<'theft' | 'clock' | 'seat'>('theft')

/* Case 05: Scale benchmarks vs admission isolation */
const scaleMode = ref<'bench' | 'guard'>('bench')

/* Case 06: DB dump reality vs commerce/preflight */
const ledgerMode = ref<'dump' | 'commerce'>('dump')

interface ContrastCopy {
  naive: string
  hexlm: string
  docHref: string
  docLabel: string
  secondHref?: string
  secondLabel?: string
}

const contrastMap: Record<CaseId, ContrastCopy> = {
  dispatch: {
    naive: '心跳直接写库拖垮 SQLite；为低频端内通知多养一条 WebSocket 长连接吃穿小主机内存；或长开软件靠心跳绕过版本吊销。',
    hexlm: '±10% 错峰发车 + 零写库 395 B 旁路 + 过站检票 + HintFlag 站台信号灯按需派 MsgFetch 专列，车与灯各管一段。',
    docHref: '/docs/architecture',
    docLabel: '/term 协议与心跳旁路',
    secondHref: '/deploy/capacity',
    secondLabel: '180s 长连接实测对比',
  },
  dll: {
    naive: '主程序直接信任外部 DLL 返回的布尔值或 JSON 文本，攻击者无需脱壳，放一个同名假 DLL 即可秒破。',
    hexlm: 'C++ 可静态链接 hexlm_static.lib 一并入壳；动态宿主在壳内独立验签 Ed25519 租约，核心数据与算力受服务端付费门控。',
    docHref: '/integration/packed-host-security',
    docLabel: '加壳宿主安全清单',
    secondHref: '/docs/cloud-and-commerce',
    secondLabel: '云原语付费门控',
  },
  wire: {
    naive: '依赖明文 JSON + TLS 或固定 AES 密钥；本机安装自签代理根证书即可抓包改包、伪造踢人或投递恶意更新地址。',
    hexlm: 'SPKI 中级证书锁定 + RFC 9180 HPKE 端到端引导 + 70 字节 AAD 帧头 + 5 组域分离 Ed25519 签名与 Manifest v2 撤销纪元。',
    docHref: '/docs/architecture',
    docLabel: '/term 协议规范',
    secondHref: '/docs/codesign',
    secondLabel: '离线代码签名',
  },
  chain: {
    naive: '刷新令牌重用一刀切导致弱网误杀；硬件狗只读序列号且改系统日期永不过期；企业按机器绑死，出差联系不上腾不出位子。',
    hexlm: '600s 重传窗与盗链验持吊销分离；硬件狗离线宽限检测拨表即粘性锁死；企业席位按链/人管资格、按在线并发自动还位。',
    docHref: '/docs/cloud-and-commerce',
    docLabel: '企业浮动席位门户',
    secondHref: '/integration/packed-host-security',
    secondLabel: '硬件狗与离线宽限',
  },
  scale: {
    naive: '密码爆破把慢哈希 CPU 打满顺带锁死正常老用户账号；Redis 闪断 3 秒引发全员掉线或双脑。',
    hexlm: '四池隔离准入 + 前置 AcctGate 退避（老设备走 Reissue 不受影响）+ 300ms 零哈希防枚举垫底 + 形态感知 Redis 熔断。',
    docHref: '/deploy/capacity',
    docLabel: '单机容量与实测数据',
    secondHref: '/docs/security-and-ops',
    secondLabel: '风控与运维排错',
  },
  ledger: {
    naive: '卡密明文存表、私钥直接落盘；支付回调并发重复发货；多级代理每级各抽一刀把利润抽穿，退款后佣金已提现变坏账。',
    hexlm: '库外三密钥分离 + 零明文派生卡密 + v2 行列 AAD；支付状态机三道防线 + 费率差额三级分销（不抽穿顶层费率）+ 30 天佣金锁。',
    docHref: '/docs/cloud-and-commerce',
    docLabel: '商城对账与分销体系',
    secondHref: '/docs/security-and-ops',
    secondLabel: 'RBAC 与安全体检',
  },
}

const currentContrast = computed(() => contrastMap[activeCase.value])
</script>

<template>
  <section class="hx-lens-sec">
    <div class="hx-lens-wrap">
      <div class="hx-lens-head">
        <span class="hx-lens-kicker">工程切面 · 从边界工况看架构落地</span>
        <h2>当现实世界出错时，系统如何应答</h2>
        <p>
          相比罗列功能清单，一套授权系统的真正功底体现在调度、对抗与压测边界。任选下方 6 个真实工况，直接推演 HexLM v3.8.3 已落地的处置链路。
        </p>
      </div>

      <div class="hx-lens-shell">
        <!-- Left Console Navigation Rail -->
        <aside class="hx-lens-rail" role="tablist" aria-label="边界工况切换">
          <button
            v-for="item in scenarios"
            :key="item.id"
            type="button"
            role="tab"
            :aria-selected="activeCase === item.id"
            class="hx-rail-item"
            :class="{ active: activeCase === item.id }"
            @click="activeCase = item.id"
          >
            <span class="hx-rail-idx">{{ item.index }}</span>
            <span class="hx-rail-text">
              <strong>{{ item.title }}</strong>
              <small>{{ item.tag }}</small>
            </span>
          </button>
        </aside>

        <!-- Right Inspection Stage -->
        <div class="hx-lens-main" role="tabpanel">
          <!-- CASE 01: Station-Dispatch Heartbeat -->
          <div v-if="activeCase === 'dispatch'" class="hx-pane">
            <div class="hx-pane-bar">
              <div class="hx-pane-title">
                <code>HEARTBEAT_STATION_DISPATCH</code>
                <span>{{ currentDispatch.headline }}</span>
              </div>
              <div class="hx-mini-seg" role="group" aria-label="调度工况切换">
                <button type="button" :class="{ active: dispatchMode === 'green' }" @click="dispatchMode = 'green'">
                  常规过站
                </button>
                <button type="button" :class="{ active: dispatchMode === 'hint' }" @click="dispatchMode = 'hint'">
                  站台亮灯取件
                </button>
                <button type="button" :class="{ active: dispatchMode === 'multi' }" @click="dispatchMode = 'multi'">
                  三窗单领队
                </button>
                <button type="button" :class="{ active: dispatchMode === 'gate' }" @click="dispatchMode = 'gate'">
                  检票口拦截
                </button>
              </div>
            </div>

            <div class="hx-dispatch-wire">
              <span class="hx-lamp" :class="dispatchMode" aria-hidden="true" />
              <code>{{ currentDispatch.wireNote }}</code>
            </div>

            <div class="hx-station-track">
              <div
                v-for="(st, idx) in currentDispatch.stations"
                :key="st.code"
                class="hx-station-card"
                :class="{ highlight: (dispatchMode === 'hint' && idx === 1) || (dispatchMode === 'gate' && idx === 1) }"
              >
                <div class="hx-st-top">
                  <span class="hx-st-code">{{ st.code }}</span>
                  <code class="hx-badge" :class="st.tone">{{ st.status }}</code>
                </div>
                <strong>{{ st.name }}</strong>
                <p>{{ st.detail }}</p>
              </div>
            </div>

            <div class="hx-dispatch-note">
              <strong>调度精髓：</strong>{{ currentDispatch.takeaway }}
            </div>
          </div>

          <!-- CASE 02: DLL Replacement & Function Delivery -->
          <div v-else-if="activeCase === 'dll'" class="hx-pane">
            <div class="hx-pane-bar">
              <div class="hx-pane-title">
                <code>HOST_TRUST_BOUNDARY</code>
                <span>加壳宿主信任边界推演</span>
              </div>
              <div class="hx-mini-seg" role="group" aria-label="攻击场景切换">
                <button
                  type="button"
                  :class="{ active: dllAttackMode === 'forged' }"
                  @click="dllAttackMode = 'forged'"
                >
                  模拟：注入伪造 DLL
                </button>
                <button
                  type="button"
                  :class="{ active: dllAttackMode === 'verified' }"
                  @click="dllAttackMode = 'verified'"
                >
                  正常：静态入壳 / 合法租约
                </button>
              </div>
            </div>

            <div class="hx-trace-list">
              <div class="hx-trace-row">
                <span class="hx-trace-step">01</span>
                <div class="hx-trace-body">
                  <div class="hx-trace-top">
                    <strong>调用方入口</strong>
                    <code v-if="dllAttackMode === 'forged'" class="hx-badge warn">FAKE hexlm.dll</code>
                    <code v-else class="hx-badge ok">hexlm_static.lib (/MT)</code>
                  </div>
                  <p v-if="dllAttackMode === 'forged'">
                    伪造 DLL 拦截全部调用，直接向宿主返回 <code>HEXLM_OK</code> 与伪造 JSON <code>{"active": true, "tier": "life"}</code>。
                  </p>
                  <p v-else>
                    C++ 宿主直接静态链接并随主程序加壳，叠加 <code>/DEPENDENTLOADFLAG:0x800 /GUARD:CF /CETCOMPAT</code>，消除外部 DLL 替换与侧加载面。
                  </p>
                </div>
              </div>

              <div class="hx-trace-row">
                <span class="hx-trace-step">02</span>
                <div class="hx-trace-body">
                  <div class="hx-trace-top">
                    <strong>加壳宿主内联验签 · <code>Attest(hostNonce)</code></strong>
                    <code v-if="dllAttackMode === 'forged'" class="hx-badge err">ED25519_VERIFY_FAIL</code>
                    <code v-else class="hx-badge ok">LEASE_VERIFIED</code>
                  </div>
                  <div class="hx-inline-code">
                    <code>Ed25519.Verify(hardcodedPub, "hexlm/lease/v1\0" || rawLease, sig64)</code>
                  </div>
                  <p v-if="dllAttackMode === 'forged'">
                    宿主不信任 DLL 返回的布尔值，而是用壳内硬编码公钥核验本次 16B <code>host_nonce</code> 签名——攻击者无服务端私钥，伪造租约直接拒收。
                  </p>
                  <p v-else>
                    逐字节校验 <code>software_id</code>、<code>version_id</code>、常量时间比对 <code>host_nonce</code> 与短期 <code>expires_at_ms</code>，全部吻合后放行。
                  </p>
                </div>
              </div>

              <div class="hx-trace-row">
                <span class="hx-trace-step">03</span>
                <div class="hx-trace-body">
                  <div class="hx-trace-top">
                    <strong>功能交付兜底 · 云变量 &amp; 云函数</strong>
                    <code v-if="dllAttackMode === 'forged'" class="hx-badge err">STATUS_FEATURE_LOCKED (53)</code>
                    <code v-else class="hx-badge ok">STS + FuncCallerToken (120s)</code>
                  </div>
                  <p v-if="dllAttackMode === 'forged'">
                    即便强行改写本地判断跳过界面锁，无有效权益会话向服务端取核心规则变量或换取云函数票据，一律被 <code>cloudLine</code> 门控拦截。
                  </p>
                  <p v-else>
                    服务端实时校验 <code>feat_code</code> 后下发短期阿里云 STS 凭证与 Ed25519 签名的 <code>FuncCallerToken</code>，云函数侧独立验签单用户归因与限流。
                  </p>
                </div>
              </div>
            </div>
          </div>

          <!-- CASE 03: Byte-Accurate 70B Wire Frame Inspector -->
          <div v-else-if="activeCase === 'wire'" class="hx-pane">
            <div class="hx-pane-bar">
              <div class="hx-pane-title">
                <code>POST /term · application/x-hexlm-frame</code>
                <span>点击下方任意帧头字节段检视协议约束</span>
              </div>
              <span class="hx-meta-chip">固定 70 字节 · RFC 9180 HPKE</span>
            </div>

            <div class="hx-wire-box">
              <div class="hx-wire-ruler">
                <span class="hx-aad-bracket">← 前 38 字节：签名 / MAC / AEAD AAD 覆盖区 →</span>
                <span class="hx-mac-bracket">后 32 字节</span>
              </div>
              <div class="hx-wire-strip" role="group" aria-label="70 字节帧头字段">
                <button
                  v-for="seg in wireSegments"
                  :key="seg.id"
                  type="button"
                  class="hx-wire-seg"
                  :class="{
                    active: selectedWireId === seg.id,
                    mac: !seg.aad,
                  }"
                  @click="selectedWireId = seg.id"
                >
                  <span class="seg-off">{{ seg.offset }}</span>
                  <strong>{{ seg.name }}</strong>
                  <span class="seg-sz">{{ seg.size }}</span>
                </button>
              </div>

              <div class="hx-wire-readout">
                <div class="hx-wire-readout-head">
                  <strong>{{ activeWireSeg.name }}</strong>
                  <code>Offset {{ activeWireSeg.offset }} · {{ activeWireSeg.size }}</code>
                  <code class="hex-sample">{{ activeWireSeg.hex }}</code>
                </div>
                <p class="hx-wire-sum">{{ activeWireSeg.summary }}</p>
                <p class="hx-wire-det">{{ activeWireSeg.detail }}</p>
              </div>
            </div>

            <div class="hx-domain-block">
              <div class="hx-sub-label">同一版本私钥下 5 组 <code>\0</code> 域分离签名族（零跨类型伪造面）</div>
              <div class="hx-domain-table">
                <div v-for="d in domainSigs" :key="d.prefix" class="hx-domain-row">
                  <code>{{ d.prefix }}</code>
                  <span class="d-target">{{ d.target }}</span>
                  <span class="d-guard">{{ d.guard }}</span>
                </div>
              </div>
            </div>
          </div>

          <!-- CASE 04: Reissue Theft / Clock Rollback / Enterprise Floating Seat -->
          <div v-else-if="activeCase === 'chain'" class="hx-pane">
            <div class="hx-pane-bar">
              <div class="hx-pane-title">
                <code>CHAIN_AND_SEAT_INVARIANTS</code>
                <span>设备链盗链、离线宽限与企业席位状态机</span>
              </div>
              <div class="hx-mini-seg" role="group" aria-label="现场子场景切换">
                <button type="button" :class="{ active: chainMode === 'theft' }" @click="chainMode = 'theft'">
                  旧链密钥被盗
                </button>
                <button type="button" :class="{ active: chainMode === 'clock' }" @click="chainMode = 'clock'">
                  硬件狗回拨时间
                </button>
                <button type="button" :class="{ active: chainMode === 'seat' }" @click="chainMode = 'seat'">
                  企业浮动席位自愈
                </button>
              </div>
            </div>

            <div v-if="chainMode === 'theft'" class="hx-state-grid">
              <div class="hx-timeline-steps">
                <div class="hx-t-step">
                  <span class="hx-badge neutral">T + 0s</span>
                  <strong>设备正常发起 Reissue（Gen 7 → Gen 8）</strong>
                  <p>原子 CAS 推进设备链代次并签发新 <code>ReissueKey</code>；服务端缓存旧密钥哈希（直至链过期）与本次签名应答。</p>
                </div>
                <div class="hx-t-step">
                  <span class="hx-badge ok">0 – 600s · 同 Nonce</span>
                  <strong>弱网丢包重传 → 幂等安全回放</strong>
                  <p>在 <code>ReissueReplayWindow</code> 内携带相同 Nonce 重试时直接回放缓存结果，不误杀正常用户。</p>
                </div>
                <div class="hx-t-step danger">
                  <span class="hx-badge err">越窗或异 Nonce 持旧钥</span>
                  <strong>确认盗链 → 立即吊销整条设备链</strong>
                  <p>仅在解密证实对方真实持有旧密钥后才触发吊销（防止仅凭泄露 ID 恶意封人），实时以 <code>EndInvalidated</code> 踢断该链全部会话，且不影响同账号其余设备。</p>
                </div>
              </div>
            </div>

            <div v-else-if="chainMode === 'clock'" class="hx-state-grid">
              <div class="hx-ipc-card">
                <div class="hx-sub-label">个人硬件狗离线宽限 · <code>GraceGrant</code> 四重锁定（企业席位强制为 0）</div>
                <div class="hx-kv-rows">
                  <div><span>狗在位认证</span><code>Ed25519 / P-256 / SM2 · V2 转录 hexlm/dog-auth/v2\0 绑定软件线与 replyPub</code></div>
                  <div><span>宽限签名</span><code>服务端按心跳续签 hexlm/grace/v1\0，手工修改本地 chain.bin 直接验签失败</code></div>
                  <div><span>单调时钟锚</span><code>校验 now &gt;= SrvTime 且 now 严格推进，拦截回拨与冻结系统时钟</code></div>
                  <div>
                    <span>粘性熔断</span>
                    <code class="hx-txt-err">检测到回拨 → rolled_back = true 持久化落盘，再调回时间也不恢复</code>
                  </div>
                </div>
              </div>
            </div>

            <div v-else class="hx-state-grid">
              <div class="hx-ipc-card">
                <div class="hx-sub-label">企业浮动席位池 · 名单管资格，席位管并发（<code>/org-portal</code> 独立治理）</div>
                <div class="hx-kv-rows">
                  <div><span>两层解耦</span><code>Shared 机房模式挂设备链；PerUser 办公模式接企业 OIDC SSO，HR 一停即失效</code></div>
                  <div><span>满池退让</span><code>并发上限由原子 CAS 守护；满池返回明确 SeatPoolFull + RetryAfter 30s，不误报封号</code></div>
                  <div><span>断网自愈</span><code>员工合盖或飞航失联，满 SessionTTL（默认 3 拍）自动还位；正常退出发 SessionEnd 秒还</code></div>
                  <div><span>隐私边界</span><code>企业管理员仅管理成员与 180 天席位判定日志，永不暴露员工机器 IP 与归属地</code></div>
                </div>
              </div>
            </div>
          </div>

          <!-- CASE 05: 20k Scale Benchmarks & Admission Isolation -->
          <div v-else-if="activeCase === 'scale'" class="hx-pane">
            <div class="hx-pane-bar">
              <div class="hx-pane-title">
                <code>4C4G · 100,300 存量库 · 20,000 并发实测</code>
                <span>v3.8.3 真实加密 /term 协议压测与隔离架构</span>
              </div>
              <div class="hx-mini-seg" role="group" aria-label="性能视图切换">
                <button type="button" :class="{ active: scaleMode === 'bench' }" @click="scaleMode = 'bench'">
                  实测数据标定
                </button>
                <button type="button" :class="{ active: scaleMode === 'guard' }" @click="scaleMode = 'guard'">
                  四池准入与熔断
                </button>
              </div>
            </div>

            <div v-if="scaleMode === 'bench'" class="hx-bench-wrap">
              <div class="hx-compare-bars">
                <div class="hx-bar-group">
                  <div class="hx-bar-head">
                    <strong>单次心跳双向公网流量（120s 周期）</strong>
                    <span class="hx-delta">节省 16.5× 带宽</span>
                  </div>
                  <div class="hx-bar-row">
                    <span>180s Keep-Alive 复用</span>
                    <div class="hx-track"><div class="hx-fill primary" style="width: 6.1%" /></div>
                    <code>395 B</code>
                  </div>
                  <div class="hx-bar-row">
                    <span>未复用 TLS 每次重握</span>
                    <div class="hx-track"><div class="hx-fill muted" style="width: 100%" /></div>
                    <code>6,507 B</code>
                  </div>
                </div>

                <div class="hx-bar-group">
                  <div class="hx-bar-head">
                    <strong>20,000 会话冷启 Reissue（000106 覆盖索引前后）</strong>
                    <span class="hx-delta">吞吐 10.4× · WAL 缩减 120×</span>
                  </div>
                  <div class="hx-bar-row">
                    <span>优化后 · P99 77.7ms · WAL 6.6MB</span>
                    <div class="hx-track"><div class="hx-fill primary" style="width: 100%" /></div>
                    <code>709.5/s</code>
                  </div>
                  <div class="hx-bar-row">
                    <span>优化前 · P95 509ms · WAL 791.5MB</span>
                    <div class="hx-track"><div class="hx-fill muted" style="width: 9.6%" /></div>
                    <code>68.0/s</code>
                  </div>
                </div>
              </div>

              <div class="hx-metric-quartet">
                <div>
                  <strong>33.2 ms</strong>
                  <span>20,000 在线稳态心跳 P99</span>
                </div>
                <div>
                  <strong>4,999.7 RPS</strong>
                  <span>纯心跳环回极限吞吐</span>
                </div>
                <div>
                  <strong>0 / 317,108</strong>
                  <span>真实加密帧业务错与 SQLite 锁冲突</span>
                </div>
                <div>
                  <strong>426–539 MB</strong>
                  <span>2 万会话 + 128 MiB 缓存稳态 RSS</span>
                </div>
              </div>
            </div>

            <div v-else class="hx-guard-grid">
              <div class="hx-guard-card">
                <div class="hx-sub-label">四池隔离准入 · 杜绝慢密码拖垮付费查表</div>
                <div class="hx-pool-chips">
                  <span><code>Argon2Pool</code> 8</span>
                  <span><code>Account</code> 16</span>
                  <span><code>Lookup</code> 64</span>
                  <span><code>Trial</code> 8</span>
                </div>
                <p>
                  <strong>前置 <code>AcctGate</code></strong> 在调用 Argon2id 前拦截高频失败退避（不锁号，老设备走 <code>Reissue</code> 不受影响）；不存在的账号<strong>不跑虚拟哈希</strong>，仅以 <code>300ms MissFloor</code> 垫底返回统一错误。
                </p>
              </div>
              <div class="hx-guard-card">
                <div class="hx-sub-label">SQLite 读写分离 + 形态感知 Redis 熔断</div>
                <p>
                  文件型 SQLite 自动拆分单写池与 <code>query_only=ON</code> 读池，登录日志 <code>200ms</code> 微批刷盘。多副本下 Redis 故障严格 fail-closed 防双脑；单机等待 30s 切内存，恢复时保留安全前缀并按序重放断网期间累积的吊销与踢人指令。
                </p>
              </div>
            </div>
          </div>

          <!-- CASE 06: DB Dump vs Commerce & Preflight -->
          <div v-else class="hx-pane">
            <div class="hx-pane-bar">
              <div class="hx-pane-title">
                <code>DEFENSE_IN_DEPTH_STORAGE</code>
                <span>极端场景：即使数据库文件被完整拖走</span>
              </div>
              <div class="hx-mini-seg" role="group" aria-label="纵深安全切换">
                <button type="button" :class="{ active: ledgerMode === 'dump' }" @click="ledgerMode = 'dump'">
                  拖库视角检查
                </button>
                <button type="button" :class="{ active: ledgerMode === 'commerce' }" @click="ledgerMode = 'commerce'">
                  对账 · 差额分销 · 体检
                </button>
              </div>
            </div>

            <div v-if="ledgerMode === 'dump'" class="hx-dump-panel">
              <div class="hx-dump-head">
                <span>sqlite3 / mysql dump 落盘密文实态</span>
                <code>缺少库外密钥文件 → 启动直接拒绝，不静默重建</code>
              </div>
              <div class="hx-dump-rows">
                <div class="hx-dump-row">
                  <span class="col">redeem_codes.code_hash</span>
                  <code>sha256:8f4e...d91a</code>
                  <span class="note">库内零卡密明文；付费卡由独立派生密钥按需计算，响应禁 Gzip 防 BREACH</span>
                </div>
                <div class="hx-dump-row">
                  <span class="col">merchant_configs.priv_key</span>
                  <code>v2:aead(domain:row:col)</code>
                  <span class="note">AES-256-GCM 域派生子密钥 + 行/列 AAD 强绑定，无法跨行密文移植</span>
                </div>
                <div class="hx-dump-row">
                  <span class="col">device_chains.device_fp</span>
                  <code>hmac_sha256(pepper, id)</code>
                  <span class="note">原始设备标识永不入库，每次 Reissue 重算指纹核验</span>
                </div>
                <div class="hx-dump-row">
                  <span class="col">end_users.password_hash</span>
                  <code>$argon2id$m=32768,t=3...</code>
                  <span class="note">先经库外 PasswordPepper 预处理再哈希，离线撞库无法直接验证</span>
                </div>
              </div>
            </div>

            <div v-else class="hx-guard-grid">
              <div class="hx-guard-card">
                <div class="hx-sub-label">零托管三道对账 &amp; 差额三级分销</div>
                <p>
                  资金直进开发者商户号，拆 <code>Created → Paid → Fulfilled</code> 单行 CAS + 2 分钟主动补单 + 每日 <code>10:00</code> 官方账单对账；三级游商采用<strong>费率差额法</strong>（总佣金恒等于顶层费率、绝不抽穿利润）并锁定 <strong>30 天退款保护期</strong>。
                </p>
              </div>
              <div class="hx-guard-card">
                <div class="hx-sub-label">生产启动 9 项强检 + 防重绑定 SSRF</div>
                <p>
                  校验 JWT 密钥香农熵、库外密钥完整性、跨参数互锁（<code>TimeWindow &lt;= DedupeTTL</code>、<code>SessionTTL &gt; Heartbeat</code>）与 7 项生产强阻断；所有出站 Webhook 内建无代理、单次解析、阻断内网与 CGNAT 的防 DNS 重绑定拨号器。
                </p>
              </div>
            </div>
          </div>

          <!-- Unified Bottom Contrast Strip -->
          <div class="hx-contrast">
            <div class="hx-contrast-col">
              <span class="hx-c-tag muted">常见授权方案</span>
              <p>{{ currentContrast.naive }}</p>
            </div>
            <div class="hx-contrast-col">
              <span class="hx-c-tag accent">HexLM v3.8.3 落地</span>
              <p>{{ currentContrast.hexlm }}</p>
            </div>
          </div>

          <div class="hx-pane-foot">
            <span>上述机制均已在当前仓库源码落地，可直接在对应文档查阅字段与代码位置。</span>
            <div class="hx-pane-links">
              <a :href="currentContrast.docHref">{{ currentContrast.docLabel }} →</a>
              <a v-if="currentContrast.secondHref" :href="currentContrast.secondHref">
                {{ currentContrast.secondLabel }} →
              </a>
            </div>
          </div>
        </div>
      </div>
    </div>
  </section>
</template>

<style scoped>
.hx-lens-sec {
  padding: 4.25rem 0;
  border-top: 1px solid var(--hx-border);
  background: var(--hx-surface);
  color: var(--hx-ink);
}

.hx-lens-wrap {
  max-width: 1120px;
  margin: 0 auto;
  padding: 0 1.5rem;
}

.hx-lens-head {
  max-width: 680px;
  margin-bottom: 1.85rem;
}

.hx-lens-kicker {
  display: inline-block;
  font-size: 0.78rem;
  font-weight: 600;
  color: var(--hx-primary);
  margin-bottom: 0.45rem;
}

.hx-lens-head h2 {
  margin: 0;
  font-size: clamp(1.35rem, 2.4vw, 1.75rem);
  font-weight: 650;
  letter-spacing: -0.02em;
  color: var(--hx-ink);
}

.hx-lens-head p {
  margin: 0.5rem 0 0;
  font-size: 0.94rem;
  line-height: 1.65;
  color: var(--hx-ink-2);
}

/* Unified Console Shell */
.hx-lens-shell {
  display: grid;
  grid-template-columns: 288px minmax(0, 1fr);
  border-radius: var(--hx-radius-lg);
  border: 1px solid var(--hx-border);
  background: var(--hx-card);
  overflow: hidden;
}

/* Left Sidebar Rail */
.hx-lens-rail {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 0.75rem;
  border-right: 1px solid var(--hx-border);
  background: var(--hx-surface);
}

.hx-rail-item {
  display: flex;
  align-items: flex-start;
  gap: 0.65rem;
  width: 100%;
  padding: 0.72rem 0.78rem;
  border-radius: 9px;
  border: 1px solid transparent;
  background: transparent;
  text-align: left;
  cursor: pointer;
  transition: background 150ms ease, border-color 150ms ease;
}

.hx-rail-item:hover {
  background: var(--hx-surface-2);
}

.hx-rail-item.active {
  background: var(--hx-card);
  border-color: var(--hx-border);
}

.hx-rail-idx {
  font-family: var(--vp-font-family-mono);
  font-size: 0.72rem;
  font-weight: 700;
  color: var(--hx-ink-3);
  padding: 0.14rem 0.36rem;
  border-radius: 5px;
  background: var(--hx-surface-2);
  margin-top: 2px;
  flex-shrink: 0;
}

.hx-rail-item.active .hx-rail-idx {
  color: #ffffff;
  background: var(--hx-primary);
}

.hx-rail-text {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.hx-rail-text strong {
  font-size: 0.85rem;
  font-weight: 600;
  line-height: 1.38;
  color: var(--hx-ink);
}

.hx-rail-text small {
  margin-top: 0.16rem;
  font-size: 0.73rem;
  color: var(--hx-ink-3);
}

/* Right Main Panel */
.hx-lens-main {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.hx-pane {
  padding: 1.3rem 1.4rem 1.2rem;
  flex: 1;
}

.hx-pane-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  padding-bottom: 0.95rem;
  margin-bottom: 1rem;
  border-bottom: 1px solid var(--hx-border);
}

.hx-pane-title {
  display: flex;
  flex-direction: column;
  gap: 0.2rem;
}

.hx-pane-title code {
  font-family: var(--vp-font-family-mono);
  font-size: 0.72rem;
  font-weight: 600;
  color: var(--hx-primary);
  letter-spacing: 0.02em;
}

.hx-pane-title span {
  font-size: 0.94rem;
  font-weight: 650;
  color: var(--hx-ink);
}

.hx-meta-chip {
  padding: 0.26rem 0.62rem;
  border-radius: 6px;
  border: 1px solid var(--hx-border);
  background: var(--hx-surface);
  font-family: var(--vp-font-family-mono);
  font-size: 0.74rem;
  color: var(--hx-ink-2);
}

.hx-mini-seg {
  display: inline-flex;
  flex-wrap: wrap;
  gap: 2px;
  padding: 3px;
  border-radius: 8px;
  background: var(--hx-surface-2);
}

.hx-mini-seg button {
  padding: 0.28rem 0.62rem;
  border-radius: 6px;
  border: none;
  background: transparent;
  font-size: 0.76rem;
  font-weight: 500;
  color: var(--hx-ink-2);
  cursor: pointer;
  transition: background 150ms ease, color 150ms ease;
}

.hx-mini-seg button:hover {
  color: var(--hx-ink);
}

.hx-mini-seg button.active {
  background: var(--hx-primary);
  color: #ffffff;
  font-weight: 600;
}

/* Badges */
.hx-badge {
  display: inline-flex;
  align-items: center;
  padding: 0.14rem 0.46rem;
  border-radius: 5px;
  font-family: var(--vp-font-family-mono);
  font-size: 0.7rem;
  font-weight: 600;
}

.hx-badge.ok {
  color: var(--hx-primary);
  background: var(--hx-primary-soft);
}

.hx-badge.warn {
  color: var(--hx-warn-fg);
  background: var(--hx-warn-bg);
}

.hx-badge.err {
  color: var(--hx-err-fg);
  background: var(--hx-err-bg);
}

.hx-badge.neutral {
  color: var(--hx-ink-2);
  background: var(--hx-surface-2);
}

/* Case 01: Station Dispatch Board */
.hx-dispatch-wire {
  display: flex;
  align-items: center;
  gap: 0.6rem;
  padding: 0.56rem 0.85rem;
  border-radius: 8px;
  border: 1px solid var(--hx-border);
  background: var(--hx-code-bg);
  margin-bottom: 0.9rem;
  overflow-x: auto;
}

.hx-dispatch-wire code {
  font-family: var(--vp-font-family-mono);
  font-size: 0.75rem;
  color: #e5e5e5;
  white-space: nowrap;
}

.hx-lamp {
  width: 8px;
  height: 8px;
  border-radius: 999px;
  flex-shrink: 0;
  background: var(--hx-primary);
}

.hx-lamp.hint {
  background: #f59e0b;
  animation: hx-blink 1.5s ease-in-out infinite;
}

.hx-lamp.gate {
  background: #ef4444;
}

@keyframes hx-blink {
  0%, 100% { opacity: 1; }
  50% { opacity: 0.35; }
}

@media (prefers-reduced-motion: reduce) {
  .hx-lamp.hint {
    animation: none;
  }
}

.hx-station-track {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0.7rem;
}

.hx-station-card {
  padding: 0.88rem 0.95rem;
  border-radius: var(--hx-radius);
  border: 1px solid var(--hx-border);
  background: var(--hx-surface);
  transition: border-color 160ms ease;
}

.hx-station-card.highlight {
  border-color: var(--hx-primary);
  background: var(--hx-card);
}

.hx-st-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.45rem;
  margin-bottom: 0.42rem;
}

.hx-st-code {
  font-family: var(--vp-font-family-mono);
  font-size: 0.7rem;
  font-weight: 700;
  color: var(--hx-ink-3);
}

.hx-station-card strong {
  display: block;
  font-size: 0.88rem;
  font-weight: 650;
  color: var(--hx-ink);
  margin-bottom: 0.25rem;
}

.hx-station-card p {
  margin: 0;
  font-size: 0.8rem;
  line-height: 1.58;
  color: var(--hx-ink-2);
}

.hx-dispatch-note {
  margin-top: 0.85rem;
  padding: 0.72rem 0.9rem;
  border-radius: 8px;
  border: 1px solid var(--hx-border);
  background: var(--hx-card);
  font-size: 0.81rem;
  line-height: 1.6;
  color: var(--hx-ink-2);
}

.hx-dispatch-note strong {
  color: var(--hx-ink);
}

/* Case 02: Trace Rows */
.hx-trace-list {
  display: flex;
  flex-direction: column;
  gap: 0.7rem;
}

.hx-trace-row {
  display: flex;
  gap: 0.85rem;
  padding: 0.88rem 0.95rem;
  border-radius: var(--hx-radius);
  border: 1px solid var(--hx-border);
  background: var(--hx-surface);
}

.hx-trace-step {
  font-family: var(--vp-font-family-mono);
  font-size: 0.74rem;
  font-weight: 700;
  color: var(--hx-ink-3);
  padding-top: 2px;
  flex-shrink: 0;
}

.hx-trace-body {
  flex: 1;
  min-width: 0;
}

.hx-trace-top {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 0.45rem;
  margin-bottom: 0.35rem;
}

.hx-trace-top strong {
  font-size: 0.86rem;
  color: var(--hx-ink);
}

.hx-trace-top strong code,
.hx-trace-body p code {
  font-family: var(--vp-font-family-mono);
  font-size: 0.78rem;
  padding: 0.08rem 0.32rem;
  border-radius: 4px;
  background: var(--hx-surface-2);
  color: var(--hx-ink);
}

.hx-trace-body p {
  margin: 0;
  font-size: 0.82rem;
  line-height: 1.62;
  color: var(--hx-ink-2);
}

.hx-inline-code {
  margin: 0.35rem 0 0.45rem;
  padding: 0.45rem 0.65rem;
  border-radius: 6px;
  background: var(--hx-code-bg);
  overflow-x: auto;
}

.hx-inline-code code {
  font-family: var(--vp-font-family-mono);
  font-size: 0.75rem;
  color: #e5e5e5;
  white-space: nowrap;
}

/* Case 03: Interactive 70B Wire Frame */
.hx-wire-box {
  padding: 0.9rem;
  border-radius: var(--hx-radius);
  border: 1px solid var(--hx-border);
  background: var(--hx-surface);
  margin-bottom: 1rem;
}

.hx-wire-ruler {
  display: flex;
  justify-content: space-between;
  gap: 0.5rem;
  margin-bottom: 0.45rem;
  font-family: var(--vp-font-family-mono);
  font-size: 0.71rem;
  color: var(--hx-ink-3);
}

.hx-aad-bracket {
  color: var(--hx-primary);
  font-weight: 600;
}

.hx-wire-strip {
  display: grid;
  grid-template-columns: 1.05fr 0.65fr 0.75fr 1.15fr 1.1fr 0.95fr 1.45fr;
  gap: 5px;
}

.hx-wire-seg {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 0.16rem;
  padding: 0.5rem 0.3rem;
  border-radius: 7px;
  border: 1px solid var(--hx-border);
  background: var(--hx-card);
  cursor: pointer;
  transition: border-color 140ms ease, background 140ms ease;
}

.hx-wire-seg:hover {
  border-color: var(--hx-border-hover);
}

.hx-wire-seg.active {
  border-color: var(--hx-primary);
  background: var(--hx-primary-soft);
}

.hx-wire-seg.mac {
  border-style: dashed;
}

.hx-wire-seg.mac.active {
  border-style: solid;
}

.hx-wire-seg .seg-off,
.hx-wire-seg .seg-sz {
  font-family: var(--vp-font-family-mono);
  font-size: 0.66rem;
  color: var(--hx-ink-3);
}

.hx-wire-seg strong {
  font-family: var(--vp-font-family-mono);
  font-size: 0.76rem;
  color: var(--hx-ink);
}

.hx-wire-readout {
  margin-top: 0.8rem;
  padding: 0.78rem 0.9rem;
  border-radius: 8px;
  border: 1px solid var(--hx-border);
  background: var(--hx-card);
}

.hx-wire-readout-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.5rem;
  margin-bottom: 0.38rem;
}

.hx-wire-readout-head strong {
  font-size: 0.88rem;
  color: var(--hx-ink);
}

.hx-wire-readout-head code {
  font-family: var(--vp-font-family-mono);
  font-size: 0.73rem;
  padding: 0.12rem 0.42rem;
  border-radius: 4px;
  background: var(--hx-surface-2);
  color: var(--hx-ink-2);
}

.hx-wire-readout-head code.hex-sample {
  color: var(--hx-primary);
  background: var(--hx-primary-soft);
}

.hx-wire-sum {
  margin: 0;
  font-size: 0.83rem;
  line-height: 1.58;
  color: var(--hx-ink);
}

.hx-wire-det {
  margin: 0.28rem 0 0;
  font-size: 0.79rem;
  line-height: 1.55;
  color: var(--hx-ink-2);
}

.hx-sub-label {
  font-size: 0.77rem;
  font-weight: 600;
  color: var(--hx-ink-2);
  margin-bottom: 0.55rem;
}

.hx-sub-label code {
  font-family: var(--vp-font-family-mono);
  font-size: 0.74rem;
  color: var(--hx-ink);
}

.hx-domain-table {
  border-radius: 8px;
  border: 1px solid var(--hx-border);
  overflow: hidden;
}

.hx-domain-row {
  display: grid;
  grid-template-columns: 185px 132px minmax(0, 1fr);
  gap: 0.65rem;
  align-items: center;
  padding: 0.48rem 0.75rem;
  border-bottom: 1px solid var(--hx-border);
  font-size: 0.78rem;
  background: var(--hx-card);
}

.hx-domain-row:last-child {
  border-bottom: none;
}

.hx-domain-row code {
  font-family: var(--vp-font-family-mono);
  font-size: 0.73rem;
  color: var(--hx-primary);
  font-weight: 600;
}

.hx-domain-row .d-target {
  font-family: var(--vp-font-family-mono);
  font-size: 0.73rem;
  color: var(--hx-ink);
}

.hx-domain-row .d-guard {
  color: var(--hx-ink-2);
  line-height: 1.45;
}

/* Case 04: State cards */
.hx-state-grid {
  display: flex;
  flex-direction: column;
  gap: 0.85rem;
}

.hx-ipc-card {
  padding: 0.95rem 1rem;
  border-radius: var(--hx-radius);
  border: 1px solid var(--hx-border);
  background: var(--hx-surface);
}

.hx-kv-rows {
  display: flex;
  flex-direction: column;
  gap: 0.45rem;
}

.hx-kv-rows > div {
  display: grid;
  grid-template-columns: 92px minmax(0, 1fr);
  gap: 0.65rem;
  align-items: baseline;
  font-size: 0.8rem;
  padding-top: 0.42rem;
  border-top: 1px solid var(--hx-border);
}

.hx-kv-rows > div:first-child {
  border-top: none;
  padding-top: 0;
}

.hx-kv-rows span {
  color: var(--hx-ink-3);
  font-size: 0.76rem;
}

.hx-kv-rows code {
  font-family: var(--vp-font-family-mono);
  font-size: 0.77rem;
  color: var(--hx-ink);
  word-break: break-word;
}

.hx-txt-err {
  color: var(--hx-err-fg) !important;
  font-weight: 600;
}

.hx-timeline-steps {
  display: flex;
  flex-direction: column;
  gap: 0.65rem;
}

.hx-t-step {
  padding: 0.85rem 0.95rem;
  border-radius: var(--hx-radius);
  border: 1px solid var(--hx-border);
  background: var(--hx-surface);
}

.hx-t-step.danger {
  border-color: rgba(185, 28, 28, 0.32);
}

.hx-t-step strong {
  display: block;
  margin-top: 0.4rem;
  font-size: 0.87rem;
  color: var(--hx-ink);
}

.hx-t-step p {
  margin: 0.25rem 0 0;
  font-size: 0.81rem;
  line-height: 1.6;
  color: var(--hx-ink-2);
}

.hx-t-step p code {
  font-family: var(--vp-font-family-mono);
  font-size: 0.76rem;
  padding: 0.06rem 0.3rem;
  border-radius: 4px;
  background: var(--hx-surface-2);
  color: var(--hx-ink);
}

/* Case 05: Benchmarks & Guardrails */
.hx-bench-wrap {
  display: flex;
  flex-direction: column;
  gap: 0.95rem;
}

.hx-compare-bars {
  display: flex;
  flex-direction: column;
  gap: 0.8rem;
}

.hx-bar-group {
  padding: 0.85rem 0.95rem;
  border-radius: var(--hx-radius);
  border: 1px solid var(--hx-border);
  background: var(--hx-surface);
}

.hx-bar-head {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: 0.4rem;
  margin-bottom: 0.6rem;
}

.hx-bar-head strong {
  font-size: 0.84rem;
  color: var(--hx-ink);
}

.hx-delta {
  font-family: var(--vp-font-family-mono);
  font-size: 0.74rem;
  font-weight: 600;
  color: var(--hx-primary);
}

.hx-bar-row {
  display: grid;
  grid-template-columns: 232px minmax(0, 1fr) 68px;
  align-items: center;
  gap: 0.7rem;
  margin-top: 0.38rem;
  font-size: 0.77rem;
  color: var(--hx-ink-2);
}

.hx-bar-row code {
  text-align: right;
  font-family: var(--vp-font-family-mono);
  font-weight: 600;
  color: var(--hx-ink);
  font-variant-numeric: tabular-nums;
}

.hx-track {
  height: 8px;
  border-radius: 999px;
  background: var(--hx-surface-2);
  overflow: hidden;
}

.hx-fill {
  height: 100%;
  border-radius: 999px;
}

.hx-fill.primary {
  background: var(--hx-primary);
}

.hx-fill.muted {
  background: var(--hx-ink-3);
  opacity: 0.45;
}

.hx-metric-quartet {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  border-radius: var(--hx-radius);
  border: 1px solid var(--hx-border);
  background: var(--hx-card);
  overflow: hidden;
}

.hx-metric-quartet > div {
  padding: 0.82rem 0.85rem;
  border-right: 1px solid var(--hx-border);
}

.hx-metric-quartet > div:last-child {
  border-right: none;
}

.hx-metric-quartet strong {
  display: block;
  font-family: var(--vp-font-family-mono);
  font-size: 0.96rem;
  font-weight: 700;
  color: var(--hx-ink);
  font-variant-numeric: tabular-nums;
}

.hx-metric-quartet span {
  display: block;
  margin-top: 0.22rem;
  font-size: 0.73rem;
  line-height: 1.42;
  color: var(--hx-ink-2);
}

.hx-guard-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0.85rem;
}

.hx-guard-card {
  padding: 1rem;
  border-radius: var(--hx-radius);
  border: 1px solid var(--hx-border);
  background: var(--hx-surface);
}

.hx-guard-card p {
  margin: 0;
  font-size: 0.82rem;
  line-height: 1.65;
  color: var(--hx-ink-2);
}

.hx-guard-card p code {
  font-family: var(--vp-font-family-mono);
  font-size: 0.76rem;
  padding: 0.06rem 0.3rem;
  border-radius: 4px;
  background: var(--hx-surface-2);
  color: var(--hx-ink);
}

.hx-pool-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 0.4rem;
  margin-bottom: 0.65rem;
}

.hx-pool-chips span {
  display: inline-flex;
  align-items: center;
  gap: 0.32rem;
  padding: 0.22rem 0.52rem;
  border-radius: 6px;
  border: 1px solid var(--hx-border);
  background: var(--hx-card);
  font-family: var(--vp-font-family-mono);
  font-size: 0.73rem;
  font-weight: 600;
  color: var(--hx-ink);
}

.hx-pool-chips code {
  color: var(--hx-primary);
}

/* Case 06: DB Dump Terminal Table */
.hx-dump-panel {
  border-radius: var(--hx-radius);
  border: 1px solid var(--hx-border);
  background: var(--hx-code-bg);
  overflow: hidden;
}

.hx-dump-head {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: 0.5rem;
  padding: 0.58rem 0.9rem;
  border-bottom: 1px solid rgba(255, 255, 255, 0.08);
  font-family: var(--vp-font-family-mono);
  font-size: 0.73rem;
  color: #9ca3af;
}

.hx-dump-head code {
  color: #34d399;
}

.hx-dump-rows {
  display: flex;
  flex-direction: column;
}

.hx-dump-row {
  display: grid;
  grid-template-columns: 185px 175px minmax(0, 1fr);
  gap: 0.65rem;
  align-items: baseline;
  padding: 0.68rem 0.9rem;
  border-bottom: 1px solid rgba(255, 255, 255, 0.06);
  font-size: 0.78rem;
}

.hx-dump-row:last-child {
  border-bottom: none;
}

.hx-dump-row .col {
  font-family: var(--vp-font-family-mono);
  font-size: 0.74rem;
  color: #e5e5e5;
}

.hx-dump-row code {
  font-family: var(--vp-font-family-mono);
  font-size: 0.73rem;
  color: #34d399;
}

.hx-dump-row .note {
  color: #a3a3a3;
  line-height: 1.5;
}

/* Unified Contrast Strip */
.hx-contrast {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  border-top: 1px solid var(--hx-border);
  background: var(--hx-surface);
}

.hx-contrast-col {
  padding: 0.95rem 1.25rem;
  border-right: 1px solid var(--hx-border);
}

.hx-contrast-col:last-child {
  border-right: none;
}

.hx-c-tag {
  display: inline-block;
  font-size: 0.72rem;
  font-weight: 650;
  margin-bottom: 0.3rem;
}

.hx-c-tag.muted {
  color: var(--hx-ink-3);
}

.hx-c-tag.accent {
  color: var(--hx-primary);
}

.hx-contrast-col p {
  margin: 0;
  font-size: 0.81rem;
  line-height: 1.58;
  color: var(--hx-ink-2);
}

.hx-pane-foot {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 0.6rem;
  padding: 0.75rem 1.25rem;
  border-top: 1px solid var(--hx-border);
  background: var(--hx-card);
  font-size: 0.78rem;
  color: var(--hx-ink-3);
}

.hx-pane-links {
  display: inline-flex;
  flex-wrap: wrap;
  gap: 1rem;
}

.hx-pane-links a {
  font-weight: 600;
  color: var(--hx-primary);
  text-decoration: none;
}

.hx-pane-links a:hover {
  text-decoration: underline;
}

/* Responsive */
@media (max-width: 960px) {
  .hx-lens-shell {
    grid-template-columns: 1fr;
  }

  .hx-lens-rail {
    flex-direction: row;
    overflow-x: auto;
    border-right: none;
    border-bottom: 1px solid var(--hx-border);
    padding: 0.65rem;
  }

  .hx-rail-item {
    min-width: 218px;
    flex-shrink: 0;
  }

  .hx-wire-strip {
    grid-template-columns: repeat(4, minmax(0, 1fr));
  }

  .hx-domain-row,
  .hx-dump-row {
    grid-template-columns: 1fr;
    gap: 0.2rem;
  }

  .hx-metric-quartet {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .hx-metric-quartet > div:nth-child(2) {
    border-right: none;
  }

  .hx-metric-quartet > div:nth-child(1),
  .hx-metric-quartet > div:nth-child(2) {
    border-bottom: 1px solid var(--hx-border);
  }

  .hx-station-track,
  .hx-guard-grid,
  .hx-contrast {
    grid-template-columns: 1fr;
  }

  .hx-contrast-col {
    border-right: none;
    border-bottom: 1px solid var(--hx-border);
  }

  .hx-contrast-col:last-child {
    border-bottom: none;
  }
}

@media (max-width: 640px) {
  .hx-pane {
    padding: 1rem;
  }

  .hx-bar-row {
    grid-template-columns: 1fr 64px;
  }

  .hx-bar-row > span:first-child {
    grid-column: 1 / -1;
  }

  .hx-kv-rows > div {
    grid-template-columns: 1fr;
    gap: 0.15rem;
  }

  .hx-wire-strip {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
