import { defineConfig } from 'vitepress'

export default defineConfig({
  lang: 'zh-CN',
  title: 'HexLM',
  titleTemplate: ':title · HexLM',
  description: '面向商业软件的高安全授权、分发与云原语底座 — RFC 9180 HPKE 二进制终端协议、Ed25519 租约验签、四端原生 SDK 与自托管商业计费平台。',
  cleanUrls: true,
  lastUpdated: false,
  sitemap: {
    hostname: 'https://hexlm.org',
  },

  head: [
    ['link', { rel: 'icon', type: 'image/svg+xml', href: '/logo.svg' }],
    ['meta', { name: 'theme-color', content: '#3b5bdb' }],
    ['meta', { property: 'og:type', content: 'website' }],
    ['meta', { property: 'og:site_name', content: 'HexLM' }],
    ['meta', { property: 'og:title', content: 'HexLM — 面向商业软件的高安全授权、分发与云原语底座' }],
    [
      'meta',
      {
        property: 'og:description',
        content: '自托管商业软件授权、二进制终端协议 (/term)、加壳宿主 Ed25519 租约验签、Go/C++/C#/Python 四端原生 SDK 与软件分发平台。',
      },
    ],
    ['meta', { property: 'og:url', content: 'https://hexlm.org' }],
  ],

  themeConfig: {
    logo: '/logo.svg',
    siteTitle: 'HexLM',

    nav: [
      { text: '首页', link: '/' },
      { text: '部署', link: '/deploy/', activeMatch: '^/deploy/' },
      { text: '接入', link: '/integration/', activeMatch: '^/integration/' },
      { text: '文档', link: '/docs/', activeMatch: '^/docs/' },
      { text: '更改', link: '/changelog/', activeMatch: '^/changelog/' },
      { text: '测试', link: '/demo/', activeMatch: '^/demo/' },
    ],

    sidebar: {
      '/deploy/': [
        {
          text: '部署与运维',
          items: [
            { text: '快速部署', link: '/deploy/' },
            { text: '配置与密钥管理', link: '/deploy/configuration' },
            { text: '生产 + Demo 双容器隔离', link: '/deploy/dual-instance' },
            { text: '单机容量边界与扩容', link: '/deploy/capacity' },
          ],
        },
      ],
      '/integration/': [
        {
          text: '客户端接入',
          items: [
            { text: '接入总览与快速开始', link: '/integration/' },
            { text: '加壳宿主安全接入清单', link: '/integration/packed-host-security' },
            { text: '四端原生 SDK 速查', link: '/integration/sdks' },
          ],
        },
      ],
      '/docs/': [
        {
          text: '技术文档',
          items: [
            { text: '文档导航总览', link: '/docs/' },
            { text: '系统架构与 /term 终端协议', link: '/docs/architecture' },
            { text: '代码签名与更新分发', link: '/docs/codesign' },
            { text: '云原语、企业席位与商业计费', link: '/docs/cloud-and-commerce' },
            { text: '访问控制、风控与运维排错', link: '/docs/security-and-ops' },
          ],
        },
      ],
    },

    socialLinks: [
      { icon: 'github', link: 'https://github.com/HexTTX/HexLM' },
    ],

    search: {
      provider: 'local',
      options: {
        translations: {
          button: {
            buttonText: '搜索文档',
            buttonAriaLabel: '搜索文档',
          },
          modal: {
            noResultsText: '未找到相关结果',
            resetButtonTitle: '清除查询条件',
            footer: {
              selectText: '选择',
              navigateText: '切换',
              closeText: '关闭',
            },
          },
        },
      },
    },

    outline: {
      level: [2, 3],
      label: '本页目录',
    },

    docFooter: {
      prev: '上一页',
      next: '下一页',
    },

    darkModeSwitchLabel: '外观主题',
    lightModeSwitchTitle: '切换到浅色模式',
    darkModeSwitchTitle: '切换到深色模式',
    sidebarMenuLabel: '菜单',
    returnToTopLabel: '回到顶部',

    footer: {
      message: '基于 Apache License 2.0 开源 · 面向商业软件的自托管授权基础设施',
      copyright: 'Copyright © 2026 HexLM · hexlm.org',
    },
  },
})
