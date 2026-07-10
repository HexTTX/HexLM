<script setup lang="ts">
import { ref, onMounted } from 'vue';
import { useUserStore } from '@/stores/user';
import { authApi } from '@/lib/axios';
import { getErrorMessage } from '@/utils/errors';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { Loader2, User as UserIcon } from 'lucide-vue-next';
import { validateEmail, validateUsername } from '@/utils/validators';
import { accountPasswordMaxLength, accountPasswordPolicyHint, validateAccountPassword } from '@/utils/passwordPolicy';

const userStore = useUserStore();

const loading = ref(false);
const saving = ref(false);
const message = ref('');

const form = ref({
  username: '',
  email: '',
  oldPassword: '',
  newPassword: '',
  confirmPassword: ''
});

onMounted(async () => {
  loading.value = true;
  try {
    const res = await authApi.get('/auth/me', { timeout: 5000 });
    form.value.username = res.data.username;
    form.value.email = res.data.email || '';
    userStore.updateUser({
      username: res.data.username,
      email: res.data.email || '',
    });
  } catch (error) {
    console.error(error);
  } finally {
    loading.value = false;
  }
});

const handleUpdateProfile = async () => {
  const trimmedUsername = form.value.username.trim();

  const usernameError = validateUsername(trimmedUsername, 3, 20);
  if (usernameError) {
    message.value = usernameError;
    return;
  }
  
  if (form.value.email) {
    const emailError = validateEmail(form.value.email);
    if (emailError) {
      message.value = emailError;
      return;
    }
  }
  
  saving.value = true;
  message.value = '';
  try {
    await authApi.put('/auth/me', {
      username: trimmedUsername,
      email: form.value.email
    }, { timeout: 5000 });
    // 更新本地存储的用户信息
    form.value.username = trimmedUsername;
    userStore.updateUser({ 
      username: trimmedUsername, 
      email: form.value.email 
    });
    message.value = '基本信息更新成功';
  } catch (error: unknown) {
    message.value = getErrorMessage(error, '更新失败');
  } finally {
    saving.value = false;
  }
};

const handleChangePassword = async () => {
  if (form.value.newPassword !== form.value.confirmPassword) {
    message.value = '两次输入的密码不一致';
    return;
  }
  const passwordError = validateAccountPassword(form.value.newPassword);
  if (passwordError) {
    message.value = passwordError;
    return;
  }
  
  saving.value = true;
  message.value = '';
  try {
    await authApi.put('/auth/me', {
      old_password: form.value.oldPassword,
      new_password: form.value.newPassword
    }, { timeout: 5000 });
    message.value = '密码修改成功，请重新登录';
    setTimeout(() => {
        userStore.logout();
        window.location.reload();
    }, 1500);
  } catch (error: unknown) {
    message.value = getErrorMessage(error, '密码修改失败');
  } finally {
    saving.value = false;
  }
};
</script>

<template>
  <div class="space-y-4 p-6">
    <Tabs defaultValue="account" class="space-y-4">
      <div class="flex items-end justify-between">
        <div>
          <h3 class="text-lg font-medium flex items-center gap-2">
            <UserIcon class="h-5 w-5 text-primary" />
            个人资料
          </h3>
          <p data-testid="profile-summary" class="text-sm text-muted-foreground max-sm:hidden">管理您的账号设置和偏好。</p>
        </div>
        <TabsList class="bg-primary/10">
          <TabsTrigger value="account" class="data-[state=active]:bg-primary data-[state=active]:text-primary-foreground">基本信息</TabsTrigger>
          <TabsTrigger value="password" class="data-[state=active]:bg-primary data-[state=active]:text-primary-foreground">安全设置</TabsTrigger>
        </TabsList>
      </div>
      
      <TabsContent value="account" class="mt-0">
        <Card>
          <CardHeader>
            <CardTitle>账号信息</CardTitle>
            <CardDescription>更新您的公开名称和联系方式。</CardDescription>
          </CardHeader>
          <CardContent class="space-y-4">
            <div class="space-y-2">
              <div class="flex items-center justify-between">
                <Label for="username">用户名</Label>
                <span class="text-xs text-muted-foreground">{{ form.username.trim().length }}/20</span>
              </div>
              <Input id="username" v-model="form.username" maxlength="20" placeholder="3-20位字母、数字、下划线或中划线" />
            </div>
            <div class="space-y-2">
              <div class="flex items-center justify-between">
                <Label for="email">邮箱</Label>
                <span class="text-xs text-muted-foreground">{{ form.email.length }}/128</span>
              </div>
              <Input id="email" type="email" v-model="form.email" maxlength="128" placeholder="example@hexon.com" />
            </div>
            <div class="flex items-center justify-end mt-4">
                 <p class="text-sm text-green-600 font-medium mr-auto" v-if="message && !message.includes('失败') && !message.includes('不一致')">{{ message }}</p>
                 <p class="text-sm text-destructive font-medium mr-auto" v-else-if="message">{{ message }}</p>
                 <Button @click="handleUpdateProfile" :disabled="saving">
                    <Loader2 v-if="saving" class="mr-2 h-4 w-4 animate-spin" />
                    保存更改
                 </Button>
            </div>
          </CardContent>
        </Card>
      </TabsContent>
      
      <TabsContent value="password" class="mt-0">
        <Card>
          <CardHeader>
            <CardTitle>修改密码</CardTitle>
            <CardDescription>定期修改密码以保护账号安全。</CardDescription>
          </CardHeader>
          <CardContent class="space-y-4">
            <div class="space-y-2">
              <Label for="old">当前密码</Label>
              <Input id="old" type="password" v-model="form.oldPassword" />
            </div>
            <div class="space-y-2">
              <div class="flex items-center justify-between">
                <Label for="new">新密码</Label>
                <span data-testid="profile-password-policy" class="text-xs text-muted-foreground max-sm:hidden">{{ accountPasswordPolicyHint }}</span>
              </div>
              <Input id="new" type="password" v-model="form.newPassword" :maxlength="accountPasswordMaxLength" />
            </div>
            <div class="space-y-2">
              <div class="flex items-center justify-between">
                <Label for="confirm">确认新密码</Label>
                <span class="text-xs text-muted-foreground">{{ form.confirmPassword.length }}/{{ accountPasswordMaxLength }}</span>
              </div>
              <Input id="confirm" type="password" v-model="form.confirmPassword" :maxlength="accountPasswordMaxLength" placeholder="请再次输入新密码" />
            </div>
             <div class="flex items-center justify-end mt-4">
                 <p class="text-sm text-green-600 font-medium mr-auto" v-if="message && !message.includes('失败') && !message.includes('不一致')">{{ message }}</p>
                 <p class="text-sm text-destructive font-medium mr-auto" v-else-if="message">{{ message }}</p>
                 <Button @click="handleChangePassword" :disabled="saving" variant="destructive">
                    <Loader2 v-if="saving" class="mr-2 h-4 w-4 animate-spin" />
                    修改密码
                 </Button>
            </div>
          </CardContent>
        </Card>
      </TabsContent>
    </Tabs>
  </div>
</template>
