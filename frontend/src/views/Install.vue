/******************************************************************************
 *  File: frontend/src/views/Install.vue
 *  Description: Vue component admin for admin, with script setup and template
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { publicApi } from '@/lib/axios'
import { getErrorMessage } from '@/utils/errors'
import { accountPasswordPolicyHint, validateAccountPassword } from '@/utils/passwordPolicy'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { ShieldCheck, Loader2, Hexagon, Sun, Moon, Server } from 'lucide-vue-next'
import { usePublicEntryTheme } from '@/composables/usePublicEntryTheme'
import HexLMBrandMark from '@/components/HexLMBrandMark.vue'

const appVersion = __APP_VERSION__
const loading = ref(false)
const error = ref('')
const success = ref('')
const isInstallPreview = computed(() =>
  import.meta.env.DEV && new URLSearchParams(window.location.href.split('?')[1] ?? '').get('preview') === '1'
)

const { isDark, setLight, setDark } = usePublicEntryTheme()
const defaultSqlitePath = ref('data/hexlm.db')

const form = reactive({
  database_type: 'sqlite',
  sqlite_path: defaultSqlitePath.value,
  mysql_host: '127.0.0.1',
  mysql_port: 3306,
  mysql_user: '',
  mysql_pass: '',
  mysql_db: '',
  postgres_host: '127.0.0.1',
  postgres_port: 5432,
  postgres_user: '',
  postgres_pass: '',
  postgres_db: '',
  postgres_ssl_mode: 'require',
  admin_username: 'admin',
  admin_password: '',
  admin_email: '',
  // 服务器配置
  server_port: 8080,
  // Redis 配置
  redis_enabled: false,
  redis_addr: 'localhost:6379',
  redis_password: '',
  redis_db: 0,
})

const isMySQL = computed(() => form.database_type === 'mysql')
const isPostgres = computed(() => form.database_type === 'postgres')
const cacheType = computed({
  get: () => form.redis_enabled ? 'redis' : 'memory',
  set: (type: string) => {
    form.redis_enabled = type === 'redis'
  },
})

const installInputClass =
  'h-9 bg-slate-50/90 border-slate-200 text-slate-900 placeholder:text-slate-400 focus-visible:ring-emerald-500/20 focus-visible:border-emerald-500/40 dark:bg-slate-800/50 dark:border-white/10 dark:text-white dark:placeholder:text-white/35'

const installSelectTriggerClass =
  'h-9 bg-slate-50/90 border-slate-200 text-slate-900 focus:ring-emerald-500/20 focus:border-emerald-500/40 dark:bg-slate-800/50 dark:border-white/10 dark:text-white'

const loadInstallDefaults = async () => {
  try {
    const { data } = await publicApi.get('/api/install/status')
    if (data?.database_type === 'sqlite' || data?.database_type === 'mysql' || data?.database_type === 'postgres' || data?.database_type === 'postgresql') {
      form.database_type = data.database_type === 'postgresql' ? 'postgres' : data.database_type
    }
    if (typeof data?.sqlite_path === 'string' && data.sqlite_path.trim() !== '') {
      defaultSqlitePath.value = data.sqlite_path
      form.sqlite_path = data.sqlite_path
    }
  } catch {
    // 安装状态不可用时保留内置默认值，避免阻塞首次安装。
  }
}

const handleInstall = async () => {
  if (isInstallPreview.value) return

  const passwordError = validateAccountPassword(form.admin_password)
  if (passwordError) {
    error.value = passwordError
    success.value = ''
    return
  }
  loading.value = true
  error.value = ''
  success.value = ''
  try {
    await publicApi.post('/api/install/setup', form)
    success.value = '安装完成，正在跳转到登录页...'
    setTimeout(() => {
      window.location.href = '/login'
    }, 1200)
  } catch (e: unknown) {
    error.value = getErrorMessage(e, '安装失败，请检查配置后重试')
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  void loadInstallDefaults()
})
</script>

<template>
  <div class="public-entry-viewport install-page-scrollbar relative flex items-start justify-center overflow-x-hidden overflow-y-auto bg-slate-100 px-4 py-6 dark:bg-gradient-to-br dark:from-slate-950 dark:via-slate-900 dark:to-slate-950">
    <!-- 动态渐变背景 -->
    <div class="fixed inset-0 pointer-events-none bg-gradient-to-br from-slate-100 via-white to-slate-200 dark:from-slate-950 dark:via-slate-900 dark:to-slate-950">
      <!-- 渐变光晕 -->
      <div class="absolute top-0 left-1/4 w-96 h-96 bg-emerald-200/50 dark:bg-emerald-500/20 rounded-full blur-3xl animate-pulse"></div>
      <div class="absolute bottom-0 right-1/4 w-96 h-96 bg-emerald-100/30 dark:bg-emerald-500/10 rounded-full blur-3xl animate-pulse" style="animation-delay: 1s;"></div>
      <div class="absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 w-[800px] h-[800px] bg-emerald-50/20 dark:bg-emerald-500/5 rounded-full blur-3xl"></div>
    </div>

    <!-- 浮动几何图形 -->
    <div class="absolute inset-0 overflow-hidden pointer-events-none">
      <div
        v-for="i in 8"
        :key="i"
        class="absolute opacity-[0.03] dark:opacity-[0.03]"
        :style="{
          left: (i * 12) % 100 + '%',
          top: (i * 15) % 100 + '%',
          width: 60 + (i * 20) + 'px',
          height: 60 + (i * 20) + 'px',
          animation: `float ${8 + i}s ease-in-out infinite`,
          animationDelay: i * 0.5 + 's',
        }"
      >
        <Hexagon class="w-full h-full text-slate-800 dark:text-white" />
      </div>
    </div>

    <!-- 主内容 -->
    <div class="relative z-10 my-auto w-full max-w-4xl space-y-4">
      <!-- Logo & 标题 -->
      <div class="text-center space-y-2 mb-4">
        <div class="flex justify-center items-center gap-3">
          <HexLMBrandMark data-testid="install-brand-icon" class="h-12 w-12 animate-heartbeat text-slate-800 drop-shadow-lg dark:text-white" view-box="36 34 128 134" />
          <div class="text-left">
            <h1 class="text-2xl font-bold text-slate-800 dark:text-white">Hex<span class="text-hexlm-brand-accent">LM</span> 安装向导</h1>
            <p class="text-sm text-slate-500 dark:text-white/50">完成以下配置后即可进入后台管理系统</p>
          </div>
        </div>
      </div>

      <!-- 提示信息 -->
      <Alert v-if="error" variant="destructive" class="bg-red-50 dark:bg-red-500/10 border-red-200 dark:border-red-500/20">
        <AlertTitle>安装失败</AlertTitle>
        <AlertDescription>{{ error }}</AlertDescription>
      </Alert>

      <Alert v-if="success" class="bg-emerald-50 dark:bg-emerald-500/10 border-emerald-200 dark:border-emerald-500/20">
        <AlertTitle>安装成功</AlertTitle>
        <AlertDescription>{{ success }}</AlertDescription>
      </Alert>

      <div data-testid="install-settings-grid" class="grid gap-4 lg:grid-cols-2 lg:items-start">
      <!-- 系统配置卡片（服务器 + 数据库 + Redis） -->
      <Card data-testid="install-system-settings-card" class="bg-white/80 dark:bg-white/5 border-slate-200 dark:border-white/10 backdrop-blur-sm shadow-lg dark:shadow-none">
        <CardHeader class="pb-3">
          <CardTitle class="flex items-center gap-2 text-base text-slate-800 dark:text-white">
            <Server class="w-4 h-4 text-emerald-500 dark:text-emerald-400" />
            系统配置
          </CardTitle>
        </CardHeader>
        <CardContent class="space-y-4">
          <div data-testid="install-configuration-controls" class="grid gap-3 lg:grid-cols-3">
            <div data-testid="install-server-port-control" class="min-w-0 space-y-1.5">
              <Label for="install-server-port" class="text-xs text-slate-600 dark:text-white/70">服务端口</Label>
              <Input id="install-server-port" v-model.number="form.server_port" type="number" placeholder="8080" :class="installInputClass" />
            </div>
            <div data-testid="install-data-source-controls" class="grid grid-cols-2 gap-3 lg:contents">
              <div data-testid="install-database-mode-control" class="min-w-0 space-y-1.5">
                <Label id="install-database-label" for="install-database-select" class="text-xs text-slate-600 dark:text-white/70">数据库类型</Label>
                <Select id="install-database-select" v-model="form.database_type" data-testid="install-database-select">
                  <SelectTrigger id="install-database-trigger" aria-labelledby="install-database-label" data-testid="install-database-trigger" :class="installSelectTriggerClass">
                    <SelectValue placeholder="选择数据库" />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="sqlite">SQLite</SelectItem>
                    <SelectItem value="mysql">MySQL</SelectItem>
                    <SelectItem value="postgres">PostgreSQL</SelectItem>
                  </SelectContent>
                </Select>
              </div>
              <div data-testid="install-cache-mode-control" class="min-w-0 space-y-1.5">
                <Label id="install-cache-label" for="install-cache-select" class="text-xs text-slate-600 dark:text-white/70">缓存类型</Label>
                <Select id="install-cache-select" v-model="cacheType" data-testid="install-cache-select">
                  <SelectTrigger id="install-cache-trigger" aria-labelledby="install-cache-label" data-testid="install-cache-trigger" :class="installSelectTriggerClass">
                    <SelectValue placeholder="选择缓存" />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="memory">内存</SelectItem>
                    <SelectItem value="redis">Redis</SelectItem>
                  </SelectContent>
                </Select>
              </div>
            </div>
          </div>

          <p v-if="!form.redis_enabled" class="text-xs text-slate-400 dark:text-white/40">未启用时使用内存缓存，适合中小规模部署</p>

          <div v-if="!isMySQL && !isPostgres" class="space-y-1.5 border-t border-slate-200 pt-4 dark:border-white/10">
            <Label for="install-sqlite-path" class="text-xs text-slate-600 dark:text-white/70">数据库路径</Label>
            <Input id="install-sqlite-path" v-model="form.sqlite_path" :placeholder="defaultSqlitePath" :class="installInputClass" />
          </div>

          <div v-else-if="isMySQL" class="grid grid-cols-1 gap-3 border-t border-slate-200 pt-4 sm:grid-cols-2 dark:border-white/10">
            <div class="space-y-1.5">
              <Label for="install-mysql-host" class="text-xs text-slate-600 dark:text-white/70">主机</Label>
              <Input id="install-mysql-host" v-model="form.mysql_host" placeholder="127.0.0.1" :class="installInputClass" />
            </div>
            <div class="space-y-1.5">
              <Label for="install-mysql-port" class="text-xs text-slate-600 dark:text-white/70">端口</Label>
              <Input id="install-mysql-port" v-model.number="form.mysql_port" type="number" placeholder="3306" :class="installInputClass" />
            </div>
            <div class="space-y-1.5">
              <Label for="install-mysql-user" class="text-xs text-slate-600 dark:text-white/70">用户名</Label>
              <Input id="install-mysql-user" v-model="form.mysql_user" placeholder="root" :class="installInputClass" />
            </div>
            <div class="space-y-1.5">
              <Label for="install-mysql-pass" class="text-xs text-slate-600 dark:text-white/70">密码</Label>
              <Input id="install-mysql-pass" v-model="form.mysql_pass" type="password" placeholder="密码" :class="installInputClass" />
            </div>
            <div class="space-y-1.5 sm:col-span-2">
              <Label for="install-mysql-db" class="text-xs text-slate-600 dark:text-white/70">数据库名</Label>
              <Input id="install-mysql-db" v-model="form.mysql_db" placeholder="HEXLM" :class="installInputClass" />
            </div>
          </div>

          <div v-if="isPostgres" class="grid grid-cols-1 gap-3 border-t border-slate-200 pt-4 sm:grid-cols-2 dark:border-white/10">
            <div class="space-y-1.5">
              <Label for="install-postgres-host" class="text-xs text-slate-600 dark:text-white/70">主机</Label>
              <Input id="install-postgres-host" v-model="form.postgres_host" placeholder="127.0.0.1" :class="installInputClass" />
            </div>
            <div class="space-y-1.5">
              <Label for="install-postgres-port" class="text-xs text-slate-600 dark:text-white/70">端口</Label>
              <Input id="install-postgres-port" v-model.number="form.postgres_port" type="number" placeholder="5432" :class="installInputClass" />
            </div>
            <div class="space-y-1.5">
              <Label for="install-postgres-user" class="text-xs text-slate-600 dark:text-white/70">用户名</Label>
              <Input id="install-postgres-user" v-model="form.postgres_user" placeholder="postgres" :class="installInputClass" />
            </div>
            <div class="space-y-1.5">
              <Label for="install-postgres-pass" class="text-xs text-slate-600 dark:text-white/70">密码</Label>
              <Input id="install-postgres-pass" v-model="form.postgres_pass" type="password" placeholder="密码" :class="installInputClass" />
            </div>
            <div class="space-y-1.5">
              <Label for="install-postgres-db" class="text-xs text-slate-600 dark:text-white/70">数据库名</Label>
              <Input id="install-postgres-db" v-model="form.postgres_db" placeholder="HEXLM" :class="installInputClass" />
            </div>
            <div class="space-y-1.5">
              <Label id="install-postgres-ssl-label" for="install-postgres-ssl-select" class="text-xs text-slate-600 dark:text-white/70">SSL 模式</Label>
              <Select id="install-postgres-ssl-select" v-model="form.postgres_ssl_mode">
                <SelectTrigger id="install-postgres-ssl-trigger" aria-labelledby="install-postgres-ssl-label" :class="installSelectTriggerClass">
                  <SelectValue placeholder="选择 SSL 模式" />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="disable">disable</SelectItem>
                  <SelectItem value="prefer">prefer</SelectItem>
                  <SelectItem value="require">require</SelectItem>
                  <SelectItem value="verify-ca">verify-ca</SelectItem>
                  <SelectItem value="verify-full">verify-full</SelectItem>
                </SelectContent>
              </Select>
            </div>
          </div>

          <div v-if="form.redis_enabled" class="grid grid-cols-1 gap-3 border-t border-slate-200 pt-4 sm:grid-cols-3 dark:border-white/10">
              <div class="space-y-1.5">
                <Label for="install-redis-addr" class="text-xs text-slate-600 dark:text-white/70">地址</Label>
                <Input id="install-redis-addr" v-model="form.redis_addr" placeholder="localhost:6379" :class="installInputClass" />
              </div>
              <div class="space-y-1.5">
                <Label for="install-redis-password" class="text-xs text-slate-600 dark:text-white/70">密码</Label>
                <Input id="install-redis-password" v-model="form.redis_password" type="password" placeholder="无密码留空" :class="installInputClass" />
              </div>
              <div class="space-y-1.5">
                <Label for="install-redis-db" class="text-xs text-slate-600 dark:text-white/70">DB</Label>
                <Input id="install-redis-db" v-model.number="form.redis_db" type="number" placeholder="0" :class="installInputClass" />
              </div>
          </div>
        </CardContent>
      </Card>

      <!-- 管理员账号卡片 -->
      <Card data-testid="install-account-settings-card" class="bg-white/80 dark:bg-white/5 border-slate-200 dark:border-white/10 backdrop-blur-sm shadow-lg dark:shadow-none">
        <CardHeader class="pb-3">
          <CardTitle class="flex items-center gap-2 text-base text-slate-800 dark:text-white">
            <ShieldCheck class="w-4 h-4 text-emerald-500 dark:text-emerald-400" />
            账户设置
          </CardTitle>
        </CardHeader>
        <CardContent>
          <div data-testid="install-admin-fields" class="grid grid-cols-1 gap-3">
            <div class="space-y-1.5">
              <Label for="install-admin-username" class="text-xs text-slate-600 dark:text-white/70">用户名</Label>
              <Input id="install-admin-username" v-model="form.admin_username" placeholder="admin" :class="installInputClass" />
            </div>
            <div class="space-y-1.5">
              <Label for="install-admin-email" class="text-xs text-slate-600 dark:text-white/70">邮箱</Label>
              <Input id="install-admin-email" v-model="form.admin_email" placeholder="admin@example.com" :class="installInputClass" />
            </div>
            <div data-testid="install-admin-password-field" class="space-y-1.5">
              <Label data-testid="install-admin-password-label" for="install-admin-password" class="text-xs text-slate-600 dark:text-white/70">密码</Label>
              <Input id="install-admin-password" v-model="form.admin_password" type="password" data-testid="install-admin-password" maxlength="16" :class="installInputClass" />
              <p data-testid="install-admin-password-hint" class="text-[11px] leading-snug text-slate-500 dark:text-white/50">{{ accountPasswordPolicyHint }}</p>
            </div>
          </div>
        </CardContent>
      </Card>
      </div>

      <!-- 安装按钮 -->
      <div class="flex justify-center pt-2">
        <Button 
          :disabled="loading || isInstallPreview"
          data-testid="install-submit-button"
          size="lg"
          class="px-16 bg-emerald-500 hover:bg-emerald-600 shadow-xl shadow-emerald-500/30 hover:shadow-2xl hover:shadow-emerald-500/40 transition-all duration-300" 
          @click="handleInstall"
        >
          <Loader2 v-if="loading" class="w-4 h-4 mr-2 animate-spin" />
          {{ loading ? '正在安装...' : '开始安装' }}
        </Button>
      </div>

      <div data-testid="install-footer" class="mt-6 text-center text-xs text-slate-400 dark:text-white/30">
        <span>v{{ appVersion }}</span>
        <span class="mx-2">·</span>
        <span>© 2025 HexLM</span>
      </div>
    </div>

    <!-- 主题切换按钮 -->
    <button
      v-if="isDark"
      type="button"
      data-testid="install-theme-toggle"
      aria-label="切换为浅色模式"
      @click="setLight"
      class="absolute z-20 top-4 right-4 p-2.5 rounded-full bg-white/80 dark:bg-slate-800/80 border border-slate-200 dark:border-slate-700 shadow-lg hover:scale-110 transition-transform duration-200"
    >
      <Sun class="w-4 h-4 text-amber-500" />
    </button>
    <button
      v-else
      type="button"
      data-testid="install-theme-toggle"
      aria-label="切换为深色模式"
      @click="setDark"
      class="absolute z-20 top-4 right-4 p-2.5 rounded-full bg-white/80 dark:bg-slate-800/80 border border-slate-200 dark:border-slate-700 shadow-lg hover:scale-110 transition-transform duration-200"
    >
      <Moon class="w-4 h-4 text-slate-600" />
    </button>
  </div>
</template>

<style>
.install-page-scrollbar {
  scrollbar-color: rgb(100 116 139 / 0.32) transparent;
  scrollbar-width: thin;
}

.install-page-scrollbar::-webkit-scrollbar {
  width: 6px;
}

.install-page-scrollbar::-webkit-scrollbar-track {
  background: transparent;
}

.install-page-scrollbar::-webkit-scrollbar-thumb {
  background: rgb(100 116 139 / 0.32);
  border: 1px solid transparent;
  border-radius: 999px;
  background-clip: padding-box;
}

.install-page-scrollbar::-webkit-scrollbar-thumb:hover {
  background: rgb(71 85 105 / 0.5);
}

.dark .install-page-scrollbar {
  scrollbar-color: rgb(255 255 255 / 0.2) transparent;
}

.dark .install-page-scrollbar::-webkit-scrollbar-thumb {
  background: rgb(255 255 255 / 0.2);
}

.dark .install-page-scrollbar::-webkit-scrollbar-thumb:hover {
  background: rgb(255 255 255 / 0.34);
}

@keyframes float {
  0%, 100% {
    transform: translateY(0) rotate(0deg);
  }
  50% {
    transform: translateY(-20px) rotate(5deg);
  }
}
</style>
