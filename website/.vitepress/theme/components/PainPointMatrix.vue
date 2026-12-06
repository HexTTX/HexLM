<script setup lang="ts">
import { computed, ref } from 'vue'

type Category = 'all' | 'commerce' | 'protocol' | 'ops'

interface PainPointItem {
  id: string
  category: Exclude<Category, 'all'>
  catLabel: string
  painTitle: string
  painDesc: string
  mechanism: string
  solveTitle: string
  solveDesc: string
}

const filters: { id: Category; label: string }[] = [
  { id: 'all', label: '全部 (8)' },
  { id: 'commerce', label: '商业变现与留存' },
  { id: 'protocol', label: '协议与防破解' },
  { id: 'ops', label: '企业与风控运维' },
]

const items: PainPointItem[] = [
  {
    id: 'login-no-rights',
    category: 'commerce',
    catLabel: '商业变现',
    painTitle: '到期或冻结直接拒登，用户连续费的门都进不去',
    painDesc: '传统方案把“身份验证”与“有效权益”绑死：一过期就登录失败，端内兑卡与扫码续费全断，冻结卡反而变成停用卡。',
    mechanism: 'LoginNoRights · 认证与权益解耦',
    solveTitle: '过期、冻结、零点数照样拿会话，消费时再按能力门控',
    solveDesc: '首次认证与续签只认凭据不看余额；客户端凭权益快照正常展示到期状态并引导端内续费，仅访问云原语或高阶功能时由服务端拦截 53 / 43。',
  },
  {
    id: 'monetization',
    category: 'commerce',
    catLabel: '商业变现',
    painTitle: '不用也掉时长、打包卖不上价、换电脑求客服解绑',
    painDesc: '按时计费短期停用白掉天数；长尾高级功能只能整体打包；设备硬绑定后用户重装或换机，开发者被迫沦为全职解绑客服。',
    mechanism: '冻结码 · 功能码 · 换机代币化 · 多版本折算',
    solveTitle: '把停用、增购、换机与版本升级全部产品化自助闭环',
    solveDesc: '买冻结码暂停计时（提前解冻自动扣回未用冻结时长防套利）；长尾功能拆成 FeatCode 二次变现；换机码可买/按周期领/点数兑；同线升级高版本按价差自动折算剩余时长。',
  },
  {
    id: 'commerce-trust',
    category: 'commerce',
    catLabel: '商业变现',
    painTitle: '公开网店收密码留隐患、平台代收涉二清、多级代理抽穿利润',
    painDesc: '网页商城强制注册留 PII；平台经手资金存在二次清算合规风险；多级代理每级各抽一刀把毛利抽穿，买家退款后佣金已提现变坏账。',
    mechanism: '无密码出卡 · 零托管三道对账 · 差额分润',
    solveTitle: '资金直进自有商户号，商城零口令出卡、分润封顶不抽穿',
    solveDesc: '公开商城只管收钱出卡（老客在软件内直接续费）；回调 + 2 分钟补单 + 每日 10:00 官方账单对账；三级分销采用费率差额法（总佣金恒等于顶层费率）并锁定 30 天退款保护期。',
  },
  {
    id: 'heartbeat',
    category: 'protocol',
    catLabel: '协议防破',
    painTitle: '为低频推送另养一条 WebSocket，或心跳狂写库锁死单机',
    painDesc: '每拍心跳 UPDATE 数据库把 SQLite 锁死；为了发端内消息多常驻一条长连接吃穿小主机内存；或长开客户端靠心跳绕过版本吊销。',
    mechanism: '仿车站调度心跳 · 车与灯各管一段',
    solveTitle: '错峰发车 + 395B 零写库旁路 + HintFlag 信号灯按需派专列',
    solveDesc: '±10% 班次抖动、跳过加密与去重零落库，过站同步校验冻结与版本吊销；有挂起消息才亮 HintFlag 触发标准 AEAD MsgFetch 取件，正在办业务则直接顺路搭车。',
  },
  {
    id: 'host-hardening',
    category: 'protocol',
    catLabel: '协议防破',
    painTitle: '主程序加了强壳却被假 DLL 秒破，纯离线狗丢了收不回',
    painDesc: '只保护 EXE 却信任外部动态库返回值，换一个同名 DLL 即可绕过；纯离线加密狗丢狗补发后旧狗找回照样能用；叶证书 Pin 一进企业代理就断网。',
    mechanism: '静态入壳 · 宿主内联验签 · 网络附魔硬狗',
    solveTitle: '壳内独立 Ed25519 验签 + 功能交付 + 服务端视角判 Pin',
    solveDesc: 'C++ 支持 hexlm_static.lib 静态入壳，动态宿主壳内独立核验 hexlm/lease/v1\\0 与随机挑战；核心数据放付费门控云原语；硬狗支持联网吊销与防回拨宽限；SPKI 支持 strict 与 report 跨身份判别代理。',
  },
  {
    id: 'floating-seats',
    category: 'ops',
    catLabel: '企业运维',
    painTitle: '50 台机房被迫买 50 份死授权，员工离职账号收不回',
    painDesc: '按机器绑死后员工出差腾不出位子；按个人账号发放，离职后依然白用且无审计追踪，企业 IT 根本无法自行调度。',
    mechanism: '企业浮动席位池 · /org-portal · OIDC SSO',
    solveTitle: '名单管资格、席位管并发，断网 3 拍自动还位且不露隐私 IP',
    solveDesc: '机房 Shared 模式挂设备链，办公 PerUser 模式对接企业 OIDC SSO（HR 一停即失效）；独立企业门户自助管理名单与 180 天席位日志，且彻底隐藏员工机器 IP 与归属地。',
  },
  {
    id: 'fair-risk',
    category: 'ops',
    catLabel: '企业运维',
    painTitle: '换个 VPN 就被一刀切永封，真实付费用户被误杀无处申诉',
    painDesc: '传统风控把单次异地跳变当成作弊直接封号，黑产试用机与长期付费老用户共用一条红线，误杀后只能线下找作者扯皮。',
    mechanism: '梯度起点分 · 7 天线性回升 · 在线申诉闭环',
    solveTitle: '按身份分层起步、信号只扣分不定罪，误判端内一键申诉',
    solveDesc: '账密 100 / 硬狗 90 / 卡密 80 / 试用 60 差异化起步；异常信号仅累计扣分且 7 天自然衰减回升；端内收到含 record_id 的处置通知后可直接调用 SubmitAppeal 在线申诉。',
  },
  {
    id: 'ops-guard',
    category: 'ops',
    catLabel: '企业运维',
    painTitle: '配错一个参数埋下重放漏洞，小主机跑不动、AI 运维难控权',
    painDesc: '调大时间窗忘了改去重 TTL 留下防重放空窗；装套授权先配齐 PHP+MySQL+Redis 吃掉 2G 内存；接入自动化助手又怕误触发退款吊销。',
    mechanism: '跨参数互锁强检 · 单二进制三库 · /mcp 沙箱',
    solveTitle: '启动自检防配置自杀、SQLite 平滑扩容、MCP 隔离高危写操作',
    solveDesc: '启动强检 TimeWindow <= DedupeTTL、SessionTTL > Heartbeat 与 7 项生产红线；单二进制内嵌前端即开即用，长大后经 dbmigrate 迁 MySQL/PG + Redis；内置 /mcp 令牌硬隔离吊销、退款与密钥变更。',
  },
]

const activeFilter = ref<Category>('all')

const visibleItems = computed(() => {
  if (activeFilter.value === 'all') return items
  return items.filter((item) => item.category === activeFilter.value)
})
</script>

<template>
  <section class="hx-pp-sec">
    <div class="hx-pp-wrap">
      <div class="hx-pp-head">
        <div>
          <span class="hx-pp-kicker">痛点与破局 · 为什么重写一套网络授权</span>
          <h2>告别传统网络授权的 8 个顽疾</h2>
          <p>
            每一项机制都来自真实商业软件运营中踩过的坑，拒绝“纸面架构”，下方全部条目均已在当前开源版本源码落地。
          </p>
        </div>

        <div class="hx-pp-filters" role="tablist" aria-label="痛点分类筛选">
          <button
            v-for="f in filters"
            :key="f.id"
            type="button"
            role="tab"
            :aria-selected="activeFilter === f.id"
            class="hx-pp-filter"
            :class="{ active: activeFilter === f.id }"
            @click="activeFilter = f.id"
          >
            {{ f.label }}
          </button>
        </div>
      </div>

      <div class="hx-pp-board">
        <div class="hx-pp-cols" aria-hidden="true">
          <span>传统网络授权方案常见痛点</span>
          <span>HexLM v3.8.3 已落地破局方案</span>
        </div>

        <article v-for="item in visibleItems" :key="item.id" class="hx-pp-row">
          <div class="hx-pp-cell pain">
            <div class="hx-pp-meta">
              <span class="hx-pp-cat">{{ item.catLabel }}</span>
              <span class="hx-pp-mark" aria-hidden="true">痛点</span>
            </div>
            <h3>{{ item.painTitle }}</h3>
            <p>{{ item.painDesc }}</p>
          </div>

          <div class="hx-pp-arrow" aria-hidden="true">→</div>

          <div class="hx-pp-cell solve">
            <div class="hx-pp-meta">
              <code class="hx-pp-mech">{{ item.mechanism }}</code>
            </div>
            <h3>{{ item.solveTitle }}</h3>
            <p>{{ item.solveDesc }}</p>
          </div>
        </article>
      </div>
    </div>
  </section>
</template>

<style scoped>
.hx-pp-sec {
  padding: 4.25rem 0;
  border-top: 1px solid var(--hx-border);
  background: var(--hx-bg);
  color: var(--hx-ink);
}

.hx-pp-wrap {
  max-width: 1120px;
  margin: 0 auto;
  padding: 0 1.5rem;
}

.hx-pp-head {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  justify-content: space-between;
  gap: 1.25rem;
  margin-bottom: 1.85rem;
}

.hx-pp-head > div:first-child {
  max-width: 620px;
}

.hx-pp-kicker {
  display: inline-block;
  font-size: 0.78rem;
  font-weight: 600;
  color: var(--hx-primary);
  margin-bottom: 0.45rem;
}

.hx-pp-head h2 {
  margin: 0;
  font-size: clamp(1.35rem, 2.4vw, 1.75rem);
  font-weight: 650;
  letter-spacing: -0.02em;
  color: var(--hx-ink);
}

.hx-pp-head p {
  margin: 0.5rem 0 0;
  font-size: 0.94rem;
  line-height: 1.65;
  color: var(--hx-ink-2);
}

/* Segmented Filter Track matching HexLM Console */
.hx-pp-filters {
  display: inline-flex;
  flex-wrap: wrap;
  gap: 2px;
  padding: 3px;
  border-radius: 9px;
  background: var(--hx-surface-2);
}

.hx-pp-filter {
  padding: 0.34rem 0.78rem;
  border-radius: 7px;
  border: none;
  background: transparent;
  font-size: 0.8rem;
  font-weight: 500;
  color: var(--hx-ink-2);
  cursor: pointer;
  transition: background 150ms ease, color 150ms ease;
}

.hx-pp-filter:hover {
  color: var(--hx-ink);
}

.hx-pp-filter.active {
  background: var(--hx-primary);
  color: #ffffff;
  font-weight: 600;
}

/* Console Ledger Board */
.hx-pp-board {
  border-radius: var(--hx-radius-lg);
  border: 1px solid var(--hx-border);
  background: var(--hx-card);
  overflow: hidden;
}

.hx-pp-cols {
  display: grid;
  grid-template-columns: minmax(0, 0.92fr) 36px minmax(0, 1.15fr);
  padding: 0.72rem 1.25rem;
  border-bottom: 1px solid var(--hx-border);
  background: var(--hx-surface);
  font-size: 0.75rem;
  font-weight: 650;
  color: var(--hx-ink-3);
  letter-spacing: 0.01em;
}

.hx-pp-cols span:last-child {
  grid-column: 3;
  color: var(--hx-primary);
}

.hx-pp-row {
  display: grid;
  grid-template-columns: minmax(0, 0.92fr) 36px minmax(0, 1.15fr);
  align-items: start;
  padding: 1.2rem 1.25rem;
  border-bottom: 1px solid var(--hx-border);
  transition: background 140ms ease;
}

.hx-pp-row:last-child {
  border-bottom: none;
}

.hx-pp-row:hover {
  background: var(--hx-surface);
}

.hx-pp-cell {
  min-width: 0;
}

.hx-pp-meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.4rem;
  margin-bottom: 0.42rem;
}

.hx-pp-cat {
  display: inline-block;
  padding: 0.12rem 0.46rem;
  border-radius: 5px;
  background: var(--hx-surface-2);
  font-size: 0.71rem;
  font-weight: 600;
  color: var(--hx-ink-2);
}

.hx-pp-mark {
  font-size: 0.71rem;
  color: var(--hx-ink-3);
}

.hx-pp-mech {
  display: inline-block;
  padding: 0.14rem 0.5rem;
  border-radius: 5px;
  background: var(--hx-primary-soft);
  font-family: var(--vp-font-family-mono);
  font-size: 0.72rem;
  font-weight: 600;
  color: var(--hx-primary);
}

.hx-pp-cell h3 {
  margin: 0 0 0.35rem;
  font-size: 0.94rem;
  font-weight: 650;
  line-height: 1.45;
  color: var(--hx-ink);
}

.hx-pp-cell.pain h3 {
  color: var(--hx-ink-2);
  font-weight: 600;
}

.hx-pp-cell p {
  margin: 0;
  font-size: 0.82rem;
  line-height: 1.62;
  color: var(--hx-ink-2);
}

.hx-pp-cell.pain p {
  color: var(--hx-ink-3);
}

.hx-pp-arrow {
  display: flex;
  align-items: center;
  justify-content: center;
  padding-top: 1.7rem;
  font-family: var(--vp-font-family-mono);
  font-size: 0.9rem;
  color: var(--hx-ink-3);
}

@media (max-width: 860px) {
  .hx-pp-cols {
    display: none;
  }

  .hx-pp-row {
    grid-template-columns: 1fr;
    gap: 0.7rem;
    padding: 1.1rem 1rem;
  }

  .hx-pp-arrow {
    display: none;
  }

  .hx-pp-cell.solve {
    padding-top: 0.7rem;
    border-top: 1px dashed var(--hx-border);
  }
}
</style>
