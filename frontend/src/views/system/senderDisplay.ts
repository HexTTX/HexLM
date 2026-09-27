import type { Component } from 'vue';
import { Cloud, Mail, MessageSquare, Zap } from 'lucide-vue-next';
import type { SenderConfigView, SenderProvider } from '@/types/senderConfig';

// Icon and colors of each provider, shared by the 发信通道 list and form.
export const senderProviderStyles: Record<SenderProvider, { icon: Component; text: string; bg: string; border: string }> = {
    smtp: { icon: Mail, text: 'text-sky-500', bg: 'bg-sky-500/10', border: 'border-sky-500' },
    aliyun: { icon: Cloud, text: 'text-orange-500', bg: 'bg-orange-500/10', border: 'border-orange-500' },
    tencent: { icon: MessageSquare, text: 'text-blue-500', bg: 'bg-blue-500/10', border: 'border-blue-500' },
    juhe: { icon: Zap, text: 'text-emerald-500', bg: 'bg-emerald-500/10', border: 'border-emerald-500' },
};

export const senderProviderHints: Record<SenderProvider, string> = {
    smtp: '邮箱服务商的 SMTP 发信',
    aliyun: '阿里云短信服务',
    tencent: '腾讯云短信 SMS',
    juhe: '聚合数据短信接口',
};

// One line that tells services of the same channel apart in the list.
export const senderSummary = (config: SenderConfigView) => {
    if (config.channel === 'email') {
        return [config.account, config.endpoint && `${config.endpoint}:${config.port}`].filter(Boolean).join(' · ');
    }
    return [config.sender_name && `签名 ${config.sender_name}`, config.template_id && `模板 ${config.template_id}`].filter(Boolean).join(' · ');
};
