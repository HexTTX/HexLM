<script setup lang="ts">
import { ref } from 'vue'

const copiedField = ref<string | null>(null)

async function copyText(key: string, text: string) {
  try {
    await navigator.clipboard.writeText(text)
    copiedField.value = key
    window.setTimeout(() => {
      if (copiedField.value === key) copiedField.value = null
    }, 1600)
  } catch {
    copiedField.value = null
  }
}
</script>

<template>
  <div class="demo-panel">
    <div class="demo-panel-head">
      <div>
        <div class="demo-status">
          <span class="demo-dot" />
          <span>在线沙箱运行中 · 每 6 小时自动还原</span>
        </div>
        <h2>demo.hexlm.org</h2>
        <p>
          预置 2 条示范软件线、18 个多态身份、16 个卡密批次、14 条订单与 7 天模拟流量。
          使用下方公开只读账号直接登录，无需注册。
        </p>
      </div>
      <a
        class="demo-launch"
        href="https://demo.hexlm.org/login"
        target="_blank"
        rel="noopener noreferrer"
      >
        打开演示控制台 ↗
      </a>
    </div>

    <div class="demo-grid">
      <div class="demo-cell">
        <span class="demo-label">登录地址</span>
        <div class="demo-val">
          <code>https://demo.hexlm.org/login</code>
          <button type="button" @click="copyText('url', 'https://demo.hexlm.org/login')">
            {{ copiedField === 'url' ? '已复制' : '复制' }}
          </button>
        </div>
      </div>

      <div class="demo-cell">
        <span class="demo-label">体验账号</span>
        <div class="demo-val">
          <code>demo</code>
          <button type="button" @click="copyText('user', 'demo')">
            {{ copiedField === 'user' ? '已复制' : '复制' }}
          </button>
        </div>
      </div>

      <div class="demo-cell">
        <span class="demo-label">体验密码</span>
        <div class="demo-val">
          <code>HexLM@Demo2026</code>
          <button type="button" @click="copyText('pass', 'HexLM@Demo2026')">
            {{ copiedField === 'pass' ? '已复制' : '复制' }}
          </button>
        </div>
      </div>

      <div class="demo-cell">
        <span class="demo-label">角色权限</span>
        <div class="demo-val">
          <span class="demo-role">readonly_ops · 全站只读</span>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.demo-panel {
  margin: 1.5rem 0 2rem;
  padding: 1.5rem;
  border-radius: var(--hx-radius-lg);
  border: 1px solid var(--hx-border);
  background: var(--hx-surface);
}

.demo-panel-head {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  justify-content: space-between;
  gap: 1.25rem;
  padding-bottom: 1.25rem;
  border-bottom: 1px solid var(--hx-border);
}

.demo-panel-head > div {
  max-width: 560px;
}

.demo-status {
  display: inline-flex;
  align-items: center;
  gap: 0.45rem;
  font-size: 0.78rem;
  color: var(--hx-ink-2);
}

.demo-dot {
  width: 7px;
  height: 7px;
  border-radius: 999px;
  background: var(--hx-primary);
}

.demo-panel-head h2 {
  margin: 0.5rem 0 0.4rem;
  border: none;
  padding: 0;
  font-size: 1.35rem;
  font-weight: 650;
  letter-spacing: -0.02em;
  color: var(--hx-ink);
}

.demo-panel-head p {
  margin: 0;
  font-size: 0.9rem;
  line-height: 1.65;
  color: var(--hx-ink-2);
}

.demo-launch {
  display: inline-flex;
  align-items: center;
  padding: 0.62rem 1.15rem;
  border-radius: var(--hx-radius);
  font-size: 0.9rem;
  font-weight: 600;
  text-decoration: none !important;
  color: #ffffff !important;
  background: var(--hx-primary);
  transition: background 150ms ease;
}

.demo-launch:hover {
  background: var(--hx-primary-hover);
}

.demo-grid {
  margin-top: 1.1rem;
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(210px, 1fr));
  gap: 0.75rem;
}

.demo-cell {
  padding: 0.75rem 0.9rem;
  border-radius: var(--hx-radius);
  border: 1px solid var(--hx-border);
  background: var(--hx-card);
}

.demo-label {
  display: block;
  font-size: 0.72rem;
  font-weight: 500;
  color: var(--hx-ink-3);
  margin-bottom: 0.35rem;
}

.demo-val {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
}

.demo-val code {
  font-size: 0.84rem;
  font-weight: 600;
  color: var(--hx-ink);
  background: transparent;
  padding: 0;
  word-break: break-all;
}

.demo-val button {
  flex-shrink: 0;
  padding: 0.18rem 0.52rem;
  border-radius: var(--hx-radius-sm);
  font-size: 0.74rem;
  font-weight: 500;
  color: var(--hx-ink-2);
  background: var(--hx-surface);
  border: 1px solid var(--hx-border);
  cursor: pointer;
}

.demo-val button:hover {
  color: var(--hx-ink);
  border-color: var(--hx-border-hover);
}

.demo-role {
  font-size: 0.82rem;
  font-weight: 600;
  color: var(--hx-primary);
}
</style>
