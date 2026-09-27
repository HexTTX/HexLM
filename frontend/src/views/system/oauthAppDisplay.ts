import type { Component } from 'vue';
import { MessageCircle, Music2, Smile } from 'lucide-vue-next';
import type { OAuthIssuer } from '@/types/oauthApp';

// Icon and colors of each sign-in platform, shared by the 登录应用 list and form.
export const oauthIssuerStyles: Record<OAuthIssuer, { icon: Component; text: string; bg: string; border: string }> = {
    wechat: { icon: MessageCircle, text: 'text-green-500', bg: 'bg-green-500/10', border: 'border-green-500' },
    qq: { icon: Smile, text: 'text-sky-500', bg: 'bg-sky-500/10', border: 'border-sky-500' },
    douyin: { icon: Music2, text: 'text-pink-500', bg: 'bg-pink-500/10', border: 'border-pink-500' },
};

// The server gives a path when it does not know its public address; the console's own origin fills it in.
export const oauthCallbackUrl = (url: string) => (url.startsWith('/') ? `${window.location.origin}${url}` : url);
