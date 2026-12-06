<script setup lang="ts">
import { ref } from 'vue'

const copiedField = ref<string | null>(null)

async function copyText(key: string, text: string) {
  try {
    await navigator.clipboard.writeText(text)
    copiedField.value = key
    window.setTimeout(() => {
      if (copiedField.value === key) {
        copiedField.value = null
      }
    }, 1800)
  } catch {
    copiedField.value = null
  }
}
</script>

<template>
  <div class="demo-card">
    <div class="demo-card-top">
      <div class="demo-card-head">
        <span class="demo-live-pill">
          <span class="demo-live-dot" />
          Official Live Sandbox · 运行中
        </span>
        <h2>在线演示控制台 · demo.hexlm.org</h2>
        <p>
          已预置完整商业软件线、多态授权身份、卡密批次、商城订单与 7 天全国/海外流量数据。
          使用下方公开只读体验账号即可直接登录浏览全站模块，无需注册。
        </p>
      </div>
      <div class="demo-card-cta">
        <a
          class="demo-btn-launch"
          href="https://demo.hexlm.org/login"
          target="_blank"
          rel="noopener noreferrer"
        >
          立即打开演示控制台
          <span aria-hidden="true">↗</span>
        </a>
        <span class="demo-reset-note">每 6 小时自动还原 · 支持多人同时登录</span>
      </div>
    </div>

    <div class="demo-cred-grid">
      <div class="demo-cred-item">
        <span class="demo-cred-label">登录地址</span>
        <div class="demo-cred-row">
          <code>https://demo.hexlm.org/login</code>
          <button
            type="button"
            class="demo-copy-btn"
            @click="copyText('url', 'https://demo.hexlm.org/login')"
          >
            {{ copiedField === 'url' ? '已复制 ✓' : '复制' }}
          </button>
        </div>
      </div>

      <div class="demo-cred-item">
        <span class="demo-cred-label">体验账号</span>
        <div class="demo-cred-row">
          <code>demo</code>
          <button type="button" class="demo-copy-btn" @click="copyText('user', 'demo')">
            {{ copiedField === 'user' ? '已复制 ✓' : '复制' }}
          </button>
        </div>
      </div>

      <div class="demo-cred-item">
        <span class="demo-cred-label">体验密码</span>
        <div class="demo-cred-row">
          <code>HexLM@Demo2026</code>
          <button
            type="button"
            class="demo-copy-btn"
            @click="copyText('pass', 'HexLM@Demo2026')"
          >
            {{ copiedField === 'pass' ? '已复制 ✓' : '复制' }}
          </button>
        </div>
      </div>

      <div class="demo-cred-item">
        <span class="demo-cred-label">角色权限</span>
        <div class="demo-cred-row">
          <span class="demo-role-badge">readonly_ops · 全站只读</span>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.demo-card {
  margin: 1.5rem 0 2rem;
  padding: 1.65rem;
  border-radius: 18px;
  border: 1px solid var(--hexlm-border-strong);
  background:
    radial-gradient(640px 260px at 100% 0%, var(--hexlm-emerald-glow), transparent 62%),
    var(--hexlm-surface-elevated);
  box-shadow: 0 18px 44px -26px rgba(16, 185, 129, 0.35);
}

.demo-card-top {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  align-items: flex-start;
  gap: 1.25rem;
  padding-bottom: 1.35rem;
  border-bottom: 1px solid var(--hexlm-border);
}

.demo-card-head {
  max-width: 560px;
}

.demo-live-pill {
  display: inline-flex;
  align-items: center;
  gap: 0.45rem;
  padding: 0.25rem 0.7rem;
  border-radius: 999px;
  font-size: 0.75rem;
  font-weight: 600;
  color: var(--vp-c-brand-1);
  background: var(--vp-c-brand-soft);
  border: 1px solid var(--hexlm-border);
}

.demo-live-dot {
  width: 7px;
  height: 7px;
  border-radius: 999px;
  background: #10b981;
  box-shadow: 0 0 0 3px rgba(16, 185, 129, 0.25);
}

.demo-card-head h2 {
  margin: 0.75rem 0 0.45rem;
  border: none;
  padding: 0;
  font-size: 1.45rem;
  font-weight: 700;
  letter-spacing: -0.02em;
  color: var(--hexlm-ink);
}

.demo-card-head p {
  margin: 0;
  font-size: 0.94rem;
  line-height: 1.65;
  color: var(--hexlm-ink-muted);
}

.demo-card-cta {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 0.5rem;
}

.demo-btn-launch {
  display: inline-flex;
  align-items: center;
  gap: 0.45rem;
  padding: 0.72rem 1.35rem;
  border-radius: 12px;
  font-size: 0.94rem;
  font-weight: 600;
  text-decoration: none !important;
  color: #ffffff !important;
  background: linear-gradient(135deg, #10b981 0%, #059669 100%);
  box-shadow: 0 10px 26px -10px rgba(16, 185, 129, 0.75);
  transition: transform 0.16s ease, box-shadow 0.16s ease;
}

.demo-btn-launch:hover {
  transform: translateY(-1px);
  box-shadow: 0 14px 30px -10px rgba(16, 185, 129, 0.9);
}

.demo-reset-note {
  font-size: 0.78rem;
  color: var(--hexlm-ink-muted);
}

.demo-cred-grid {
  margin-top: 1.25rem;
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(210px, 1fr));
  gap: 0.85rem;
}

.demo-cred-item {
  padding: 0.8rem 0.95rem;
  border-radius: 12px;
  border: 1px solid var(--hexlm-border);
  background: var(--hexlm-surface);
}

.demo-cred-label {
  display: block;
  font-size: 0.72rem;
  font-weight: 600;
  letter-spacing: 0.04em;
  text-transform: uppercase;
  color: var(--hexlm-ink-muted);
  margin-bottom: 0.4rem;
}

.demo-cred-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
}

.demo-cred-row code {
  font-size: 0.86rem;
  font-weight: 600;
  color: var(--hexlm-ink);
  background: transparent;
  padding: 0;
  word-break: break-all;
}

.demo-copy-btn {
  flex-shrink: 0;
  padding: 0.22rem 0.58rem;
  border-radius: 7px;
  font-size: 0.75rem;
  font-weight: 600;
  color: var(--vp-c-brand-1);
  background: var(--vp-c-brand-soft);
  border: 1px solid var(--hexlm-border);
  cursor: pointer;
  transition: background 0.15s ease, border-color 0.15s ease;
}

.demo-copy-btn:hover {
  border-color: var(--hexlm-border-strong);
}

.demo-role-badge {
  display: inline-flex;
  align-items: center;
  padding: 0.2rem 0.55rem;
  border-radius: 7px;
  font-size: 0.8rem;
  font-weight: 600;
  color: var(--vp-c-brand-1);
  background: var(--vp-c-brand-soft);
}

@media (max-width: 640px) {
  .demo-card-cta {
    align-items: flex-start;
    width: 100%;
  }
}
</style>
