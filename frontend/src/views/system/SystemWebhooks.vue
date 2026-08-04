<script setup lang="ts">
import { computed, defineAsyncComponent, onMounted, ref } from "vue";
import type { Component } from "vue";
import {
	AlertTriangle,
    Bell,
    Bot,
    Building2,
    ChevronDown,
    MoreHorizontal,
    Hash,
    Loader2,
    MessageCircle,
    MessagesSquare,
    Network,
    RotateCcw,
    Save,
    Send,
    Trash2,
    Webhook,
} from "lucide-vue-next";
import { Button, TooltipButton } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
} from "@/components/ui/select";
import { Switch } from "@/components/ui/switch";
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    TooltipDropdownMenuTriggerButton,
} from "@/components/ui/dropdown-menu";
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogHeader,
    DialogTitle,
} from "@/components/ui/dialog";
import {
    Tooltip,
    TooltipContent,
    TooltipProvider,
    TooltipTrigger,
} from "@/components/ui/tooltip";
import api from "@/lib/axios";
import { cn } from "@/lib/utils";
import { useToast } from "@/composables/useToast";
import { formatDateTime } from "@/utils/formatters";
import { formatWebhookEventType } from "./webhookEventLabels";
import { getWebhookDeliveryStatusLabel } from "@/utils/displayLabels";

const WebhookBarkAdvancedDialog = defineAsyncComponent(() => import("./WebhookBarkAdvancedDialog.vue"));
const WebhookDingtalkAdvancedDialog = defineAsyncComponent(() => import("./WebhookDingtalkAdvancedDialog.vue"));
const WebhookDiscordAdvancedDialog = defineAsyncComponent(() => import("./WebhookDiscordAdvancedDialog.vue"));
const WebhookFeishuAdvancedDialog = defineAsyncComponent(() => import("./WebhookFeishuAdvancedDialog.vue"));
const WebhookGenericAdvancedDialog = defineAsyncComponent(() => import("./WebhookGenericAdvancedDialog.vue"));
const WebhookSlackAdvancedDialog = defineAsyncComponent(() => import("./WebhookSlackAdvancedDialog.vue"));
const WebhookTelegramAdvancedDialog = defineAsyncComponent(() => import("./WebhookTelegramAdvancedDialog.vue"));
const WebhookDeliveryDetailDialog = defineAsyncComponent(() => import("./WebhookDeliveryDetailDialog.vue"));

type WebhookChannelKey =
    | "generic"
    | "slack"
    | "discord"
    | "dingtalk"
    | "telegram"
    | "bark"
    | "teams"
    | "feishu"
    | "matrix"
    | "wecom";
type WebhookConfigFieldKind =
    | "text"
    | "password"
    | "url"
    | "switch"
    | "alertItems"
    | "checkbox";

interface WebhookChannel {
    key: WebhookChannelKey;
    label: string;
    icon: Component;
    iconClass: string;
}

interface WebhookConfigField {
    key: string;
    label: string;
    kind: WebhookConfigFieldKind;
    placeholder?: string;
    autocomplete?: string;
    configKey?: string;
    required?: boolean;
}

interface WebhookAlertItem {
    key: string;
    label: string;
}

interface WebhookAlertGroup {
    key: string;
    label: string;
    items: WebhookAlertItem[];
}

type WebhookTemplateKind =
    | "general"
    | "security"
    | "payment"
    | "system"
    | "audit"
    | "test";

interface WebhookTemplateOption {
    key: WebhookTemplateKind;
    label: string;
    formKey: string;
    configKey: string;
    defaultTemplate: string;
}

interface SavedWebhookChannel {
    id: string;
    provider: WebhookChannelKey;
    name: string;
    enabled: boolean;
    status: string;
    minLevel: string;
    eventTypes: string[];
    config: Record<string, string>;
    sortOrder: number;
    maxRetries: number;
    retryStrategy: string;
    retryIntervalSeconds: number;
    maxRetryDelaySeconds: number;
}

interface SystemWebhookChannelDTO {
    channel_id: string;
    name: string;
    provider: string;
    enabled: boolean;
    status?: string;
    min_level?: string;
    event_types?: string;
    config?: string;
    sort_order?: number;
    max_retries?: number;
    retry_strategy?: string;
    retry_interval_seconds?: number;
    max_retry_delay_seconds?: number;
}

interface SystemWebhookChannelListResponse {
    total: number;
    items: SystemWebhookChannelDTO[];
}

interface WebhookDeliveryDTO {
    delivery_id: string;
    channel_id: string;
    event_type: string;
    level: string;
    status: string;
    attempts: number;
    request_summary?: string;
    response_status?: number;
    response_body_excerpt?: string;
    error_message?: string;
    created_at?: string;
}

interface SystemWebhookDeliveryListResponse {
    total: number;
    items: WebhookDeliveryDTO[];
}

const toast = useToast();

const selectedWebhookChannel = ref<WebhookChannelKey>("telegram");
const selectedSavedWebhookChannelId = ref("");
const savedWebhookChannels = ref<SavedWebhookChannel[]>([]);
const webhookDeliveries = ref<WebhookDeliveryDTO[]>([]);
const savedWebhookChannelsLoadError = ref(false);
const webhookDeliveriesLoadError = ref(false);
const selectedWebhookDeliveryId = ref("");
const isAlertItemsExpanded = ref(true);
const isWebhookTemplateSettingsExpanded = ref(false);
const isWebhookRetrySettingsExpanded = ref(false);
const selectedWebhookTemplateKind = ref<WebhookTemplateKind>("general");
const isTestingWebhookChannel = ref(false);
const barkAdvancedDialogOpen = ref(false);
const dingtalkAdvancedDialogOpen = ref(false);
const discordAdvancedDialogOpen = ref(false);
const feishuAdvancedDialogOpen = ref(false);
const genericAdvancedDialogOpen = ref(false);
const slackAdvancedDialogOpen = ref(false);
const telegramAdvancedDialogOpen = ref(false);
const deleteDialogOpen = ref(false);
const deletingWebhookChannel = ref<SavedWebhookChannel | null>(null);
const deletingWebhookChannelId = ref("");
const webhookDeliveryDetailOpen = ref(false);
const isReplayingWebhookDelivery = ref(false);
const webhookDeliveryDetailTab = ref<"request" | "response">("request");
const webhookTestError = ref("");
const webhookConfigForm = ref<Record<string, string | boolean>>({
    name: "",
    enabled: true,
});
const defaultWebhookRetryPolicy = () => ({
    maxRetries: 3,
    retryStrategy: "quadratic",
    retryIntervalSeconds: 60,
    maxRetryDelaySeconds: 0,
});
const webhookRetryPolicy = ref(defaultWebhookRetryPolicy());
const webhookChannelPageSize = 100;

const defaultWebhookChannel: WebhookChannel = {
    key: "telegram",
    label: "Telegram",
    icon: Send,
    iconClass: "text-[#2aabee]",
};

const webhookChannels: WebhookChannel[] = [
    defaultWebhookChannel,
    { key: "bark", label: "Bark", icon: Bell, iconClass: "text-[#ff6b35]" },
    {
        key: "discord",
        label: "Discord",
        icon: MessageCircle,
        iconClass: "text-[#5865f2]",
    },
    { key: "dingtalk", label: "钉钉", icon: Bot, iconClass: "text-[#1683ff]" },
    {
        key: "wecom",
        label: "企业微信",
        icon: MessageCircle,
        iconClass: "text-[#2f7dff]",
    },
    { key: "slack", label: "Slack", icon: Hash, iconClass: "text-[#4a154b]" },
    {
        key: "teams",
        label: "Microsoft Teams",
        icon: Building2,
        iconClass: "text-[#6264a7]",
    },
    {
        key: "feishu",
        label: "飞书/Lark Suite",
        icon: MessagesSquare,
        iconClass: "text-[#00b8d9]",
    },
    {
        key: "matrix",
        label: "Matrix",
        icon: Network,
        iconClass: "text-[#0dbd8b]",
    },
    {
        key: "generic",
        label: "通用钩子",
        icon: Webhook,
        iconClass: "text-primary",
    },
];

const selectedWebhookChannelMeta = computed<WebhookChannel>(
    () =>
        webhookChannels.find(
            (channel) => channel.key === selectedWebhookChannel.value,
        ) ?? defaultWebhookChannel,
);

const webhookChannelMetaByKey = (key: WebhookChannelKey) =>
    webhookChannels.find((channel) => channel.key === key) ??
    defaultWebhookChannel;

const isWebhookChannelKey = (value: string): value is WebhookChannelKey =>
    webhookChannels.some((channel) => channel.key === value);

const commonWebhookConfigFields: WebhookConfigField[] = [
    {
        key: "name",
        label: "渠道名称",
        kind: "text",
        placeholder: "用于区分这条通知渠道",
    },
    { key: "enabled", label: "启用状态", kind: "switch" },
];

const webhookAlertGroups: WebhookAlertGroup[] = [
    {
        key: "security",
        label: "核心安全",
        items: [
            { key: "auth.admin_login_failed", label: "管理员登录失败过多" },
            { key: "auth.agent_login_failed", label: "代理登录失败过多" },
            { key: "auth.token_abuse", label: "Token 异常请求" },
            { key: "auth.disabled_account_login", label: "停用账号尝试登录" },
            { key: "auth.client_login_locked", label: "客户端用户被锁定" },
        ],
    },
    {
        key: "payment",
        label: "资金链路",
        items: [
            { key: "payment.callback_failed", label: "支付回调处理失败" },
            { key: "payment.verify_failed", label: "支付验签失败" },
            { key: "order.delivery_failed", label: "订单发货失败" },
            { key: "refund.exhausted", label: "退款重试耗尽" },
            { key: "reconciliation.mismatch", label: "支付对账异常" },
        ],
    },
    {
        key: "system",
        label: "系统运行",
        items: [
            { key: "system.alert", label: "系统通用告警" },
            { key: "system.scheduler_panic", label: "定时任务异常" },
            { key: "system.slow_query", label: "慢查询" },
            { key: "system.rate_limited", label: "触发限流阈值" },
            { key: "system.script_error", label: "脚本错误上报" },
        ],
    },
    {
        key: "business",
        label: "业务事件",
        items: [
            { key: "user.registered", label: "用户注册成功" },
            { key: "user.disabled", label: "用户已停用" },
            { key: "payment.succeeded", label: "支付成功" },
        ],
    },
];

const selectedWebhookAlertKeys = ref<string[]>([
    "auth.admin_login_failed",
    "auth.agent_login_failed",
    "auth.token_abuse",
    "auth.disabled_account_login",
    "auth.client_login_locked",
    "payment.callback_failed",
    "payment.verify_failed",
    "order.delivery_failed",
    "refund.exhausted",
    "reconciliation.mismatch",
    "system.alert",
    "system.scheduler_panic",
]);

const webhookTemplateOptions: WebhookTemplateOption[] = [
    {
        key: "general",
        label: "通用模板",
        formKey: "templateGeneral",
        configKey: "template_general",
        defaultTemplate:
            "{{title}}\n级别：{{level}}\n事件：{{event_type}}\n内容：{{message}}\n时间：{{time}}",
    },
    {
        key: "security",
        label: "安全告警",
        formKey: "templateSecurity",
        configKey: "template_security",
        defaultTemplate:
            "安全告警：{{title}}\n级别：{{level}}\n事件：{{event_type}}\n账号：{{fields.username}}\nIP：{{ip}}\n内容：{{message}}\n时间：{{time}}",
    },
    {
        key: "payment",
        label: "支付订单",
        formKey: "templatePayment",
        configKey: "template_payment",
        defaultTemplate:
            "支付订单：{{title}}\n级别：{{level}}\n订单：{{order_no}}\n金额：{{amount}}\n内容：{{message}}\n时间：{{time}}",
    },
    {
        key: "system",
        label: "系统运行",
        formKey: "templateSystem",
        configKey: "template_system",
        defaultTemplate:
            "系统运行：{{title}}\n级别：{{level}}\n事件：{{event_type}}\n内容：{{message}}\n时间：{{time}}",
    },
    {
        key: "audit",
        label: "审计操作",
        formKey: "templateAudit",
        configKey: "template_audit",
        defaultTemplate:
            "审计操作：{{title}}\n级别：{{level}}\n事件：{{event_type}}\n操作人：{{user_name}}\n内容：{{message}}\n时间：{{time}}",
    },
    {
        key: "test",
        label: "测试模版",
        formKey: "templateTest",
        configKey: "template_test",
        defaultTemplate:
            "HexLM Webhook Test\n渠道：{{provider}}\n内容：{{message}}\n时间：{{time}}",
    },
];

const channelConfigFields: Record<WebhookChannelKey, WebhookConfigField[]> = {
    generic: [
        {
            key: "webhookUrl",
            label: "Webhook URL",
            kind: "url",
            placeholder: "https://example.com/webhook",
            configKey: "url",
            required: true,
        },
    ],
    telegram: [
        {
            key: "botToken",
            label: "Bot Token",
            kind: "password",
            placeholder: "123456:ABC-DEF...",
            configKey: "bot_token",
            required: true,
        },
        {
            key: "chatId",
            label: "Chat ID",
            kind: "text",
            placeholder: "-1001234567890",
            configKey: "chat_id",
            required: true,
        },
    ],
    bark: [
        {
            key: "barkUrl",
            label: "Bark URL",
            kind: "url",
            placeholder: "https://api.day.app/xxxx",
            configKey: "bark_url",
            required: true,
        },
    ],
    discord: [
        {
            key: "webhookUrl",
            label: "Webhook URL",
            kind: "url",
            placeholder: "https://discord.com/api/webhooks/...",
            configKey: "webhook_url",
            required: true,
        },
    ],
    dingtalk: [
        {
            key: "webhookUrl",
            label: "Webhook URL",
            kind: "url",
            placeholder: "https://oapi.dingtalk.com/robot/send?...",
            configKey: "webhook_url",
            required: true,
        },
    ],
    wecom: [
        {
            key: "webhookUrl",
            label: "Webhook URL",
            kind: "url",
            placeholder: "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?...",
            configKey: "webhook_url",
            required: true,
        },
    ],
    slack: [
        {
            key: "webhookUrl",
            label: "Webhook URL",
            kind: "url",
            placeholder: "https://hooks.slack.com/services/...",
            configKey: "webhook_url",
            required: true,
        },
    ],
    teams: [
        {
            key: "webhookUrl",
            label: "Webhook URL",
            kind: "url",
            placeholder: "https://*.webhook.office.com/...",
            configKey: "webhook_url",
            required: true,
        },
    ],
    feishu: [
        {
            key: "webhookUrl",
            label: "Webhook URL",
            kind: "url",
            placeholder: "https://open.feishu.cn/open-apis/bot/v2/hook/...",
            configKey: "webhook_url",
            required: true,
        },
    ],
    matrix: [
        {
            key: "homeserverUrl",
            label: "Homeserver URL",
            kind: "url",
            placeholder: "https://matrix.example.com",
            configKey: "homeserver_url",
            required: true,
        },
        {
            key: "roomId",
            label: "Room ID",
            kind: "text",
            placeholder: "!roomid:matrix.example.com",
            configKey: "room_id",
            required: true,
        },
        {
            key: "accessToken",
            label: "Access Token",
            kind: "password",
            placeholder: "syt_...",
            configKey: "access_token",
            required: true,
        },
    ],
};

const selectedWebhookConfigFields = computed<WebhookConfigField[]>(() => [
    ...commonWebhookConfigFields,
    ...channelConfigFields[selectedWebhookChannel.value],
]);
const selectedWebhookTemplateOption = computed<WebhookTemplateOption>(
    () =>
        webhookTemplateOptions.find(
            (option) => option.key === selectedWebhookTemplateKind.value,
        ) ?? webhookTemplateOptions[0]!,
);
const selectedWebhookTemplateText = computed({
    get: () =>
        String(
            webhookConfigForm.value[
                selectedWebhookTemplateOption.value.formKey
            ] || selectedWebhookTemplateOption.value.defaultTemplate,
        ),
    set: (value: string) => {
        webhookConfigForm.value[selectedWebhookTemplateOption.value.formKey] =
            value;
    },
});

const webhookFieldDomId = (fieldIndex: number) =>
    `webhook-config-control-${selectedWebhookChannel.value}-${fieldIndex}`;
const webhookFieldDomName = (fieldIndex: number) =>
    `hexlm-webhook-config-${selectedWebhookChannel.value}-${fieldIndex}`;
const webhookFieldAutocomplete = (field: WebhookConfigField) =>
    field.kind === "password" ? "off" : (field.autocomplete ?? "off");
const isSensitiveWebhookField = (field: WebhookConfigField) =>
    field.kind === "password";
const webhookFieldType = (field: WebhookConfigField) => {
    if (field.kind === "password") return "password";
    if (field.kind === "url") return "url";
    return "text";
};

const webhookFieldErrors = ref<Record<string, string>>({});

const clearWebhookFieldError = (key: string) => {
    delete webhookFieldErrors.value[key];
};

const validateWebhookConfigFields = (): boolean => {
    const errors: Record<string, string> = {};
    const fields = [
        ...commonWebhookConfigFields,
        ...channelConfigFields[selectedWebhookChannel.value],
    ];
    for (const field of fields) {
        if (field.required) {
            const value = String(webhookConfigForm.value[field.key] ?? "").trim();
            if (!value) {
                errors[field.key] = `${field.label} 不能为空`;
            }
        }
    }
    webhookFieldErrors.value = errors;
    return Object.keys(errors).length === 0;
};

const configFieldKey = (field: WebhookConfigField) =>
    field.configKey ?? field.key;
const barkAdvancedFieldMappings: { key: string; configKey?: string }[] = [
    { key: "group", configKey: "group" },
    { key: "subtitle" },
    { key: "sound" },
    { key: "level" },
    { key: "icon" },
    { key: "url" },
    { key: "copy" },
    { key: "badge" },
    { key: "autoCopy", configKey: "auto_copy" },
    { key: "isArchive", configKey: "is_archive" },
    { key: "groupMapSecurity", configKey: "group_map_security" },
    { key: "groupMapPayment", configKey: "group_map_payment" },
    { key: "groupMapSystem", configKey: "group_map_system" },
];
const telegramAdvancedFieldMappings: { key: string; configKey?: string }[] = [
    { key: "apiBase", configKey: "api_base" },
    { key: "messageThreadId", configKey: "message_thread_id" },
    { key: "parseMode", configKey: "parse_mode" },
    {
        key: "disableWebPagePreview",
        configKey: "disable_web_page_preview",
    },
    { key: "disableNotification", configKey: "disable_notification" },
];
const discordAdvancedFieldMappings: { key: string; configKey?: string }[] = [
    { key: "username" },
    { key: "avatarUrl", configKey: "avatar_url" },
    { key: "apiBase", configKey: "api_base" },
    { key: "color" },
];
const dingtalkAdvancedFieldMappings: { key: string; configKey?: string }[] = [
    { key: "secret" },
    { key: "keyword" },
];
const feishuAdvancedFieldMappings: { key: string; configKey?: string }[] = [
    { key: "secret" },
];
const genericAdvancedFieldMappings: { key: string; configKey?: string }[] = [
    { key: "headersJson", configKey: "headers_json" },
];
const slackAdvancedFieldMappings: { key: string; configKey?: string }[] = [
    { key: "channel" },
    { key: "username" },
    { key: "iconEmoji", configKey: "icon_emoji" },
    { key: "iconUrl", configKey: "icon_url" },
    { key: "color" },
];
const webhookConfigFieldsForProvider = (provider: WebhookChannelKey) => [
    ...channelConfigFields[provider],
    ...(provider === "bark" ? barkAdvancedFieldMappings : []),
    ...(provider === "telegram" ? telegramAdvancedFieldMappings : []),
    ...(provider === "dingtalk" ? dingtalkAdvancedFieldMappings : []),
    ...(provider === "discord" ? discordAdvancedFieldMappings : []),
    ...(provider === "feishu" ? feishuAdvancedFieldMappings : []),
    ...(provider === "generic" ? genericAdvancedFieldMappings : []),
    ...(provider === "slack" ? slackAdvancedFieldMappings : []),
] as WebhookConfigField[];
const hasWebhookAdvancedConfig = computed(
    () =>
        selectedWebhookChannel.value === "bark" ||
        selectedWebhookChannel.value === "dingtalk" ||
        selectedWebhookChannel.value === "discord" ||
        selectedWebhookChannel.value === "feishu" ||
        selectedWebhookChannel.value === "generic" ||
        selectedWebhookChannel.value === "slack" ||
        selectedWebhookChannel.value === "telegram",
);
const webhookAdvancedButtonTestId = computed(() => {
    if (selectedWebhookChannel.value === "telegram") {
        return "webhook-telegram-advanced-button";
    }
    if (selectedWebhookChannel.value === "discord") {
        return "webhook-discord-advanced-button";
    }
    if (selectedWebhookChannel.value === "dingtalk") {
        return "webhook-dingtalk-advanced-button";
    }
    if (selectedWebhookChannel.value === "feishu") {
        return "webhook-feishu-advanced-button";
    }
    if (selectedWebhookChannel.value === "generic") {
        return "webhook-generic-advanced-button";
    }
    if (selectedWebhookChannel.value === "slack") {
        return "webhook-slack-advanced-button";
    }
    return "webhook-bark-advanced-button";
});
const openWebhookAdvancedConfigDialog = () => {
    if (selectedWebhookChannel.value === "bark") {
        barkAdvancedDialogOpen.value = true;
        return;
    }
    if (selectedWebhookChannel.value === "discord") {
        discordAdvancedDialogOpen.value = true;
        return;
    }
    if (selectedWebhookChannel.value === "dingtalk") {
        dingtalkAdvancedDialogOpen.value = true;
        return;
    }
    if (selectedWebhookChannel.value === "feishu") {
        feishuAdvancedDialogOpen.value = true;
        return;
    }
    if (selectedWebhookChannel.value === "generic") {
        genericAdvancedDialogOpen.value = true;
        return;
    }
    if (selectedWebhookChannel.value === "slack") {
        slackAdvancedDialogOpen.value = true;
        return;
    }
    if (selectedWebhookChannel.value === "telegram") {
        telegramAdvancedDialogOpen.value = true;
    }
};
const isTruthyConfigValue = (value: string | boolean | undefined) =>
    value === true || value === "true" || value === "1";
const resetWebhookTemplateConfig = () => {
    webhookConfigForm.value.templateEnabled = false;
    webhookTemplateOptions.forEach((option) => {
        webhookConfigForm.value[option.formKey] = option.defaultTemplate;
    });
};
const applyWebhookTemplateConfig = (config: Record<string, string>) => {
    webhookConfigForm.value.templateEnabled = isTruthyConfigValue(
        config.template_enabled,
    );
    webhookTemplateOptions.forEach((option) => {
        webhookConfigForm.value[option.formKey] =
            config[option.configKey] || option.defaultTemplate;
    });
};
const appendWebhookTemplateConfig = (config: Record<string, string>) => {
    config.template_enabled = isTruthyConfigValue(
        webhookConfigForm.value.templateEnabled,
    )
        ? "true"
        : "";
    webhookTemplateOptions.forEach((option) => {
        config[option.configKey] = String(
            webhookConfigForm.value[option.formKey] || option.defaultTemplate,
        );
    });
};
const applyDefaultWebhookTemplate = () => {
    selectedWebhookTemplateText.value =
        selectedWebhookTemplateOption.value.defaultTemplate;
};

const parseWebhookConfig = (raw?: string): Record<string, string> => {
    if (!raw) return {};
    try {
        const parsed = JSON.parse(raw) as Record<string, unknown>;
        return Object.fromEntries(
            Object.entries(parsed).map(([key, value]) => [
                key,
                typeof value === "string" ? value : String(value ?? ""),
            ]),
        );
    } catch {
        return {};
    }
};

const parseWebhookEventTypes = (raw?: string): string[] => {
    if (!raw) return [];
    try {
        const parsed = JSON.parse(raw) as unknown;
        return Array.isArray(parsed)
            ? parsed.filter((item): item is string => typeof item === "string")
            : [];
    } catch {
        return [];
    }
};

const resetWebhookForm = (
    provider: WebhookChannelKey = selectedWebhookChannel.value,
) => {
    webhookConfigForm.value = { name: "", enabled: true };
    webhookRetryPolicy.value = defaultWebhookRetryPolicy();
    webhookConfigFieldsForProvider(provider).forEach((field) => {
        webhookConfigForm.value[field.key] = "";
    });
    resetWebhookTemplateConfig();
    if (provider === "bark") {
        webhookConfigForm.value.level = "timeSensitive";
    }
};

const mapWebhookChannelDTO = (
    channel: SystemWebhookChannelDTO,
): SavedWebhookChannel | null => {
    if (!channel.channel_id || !isWebhookChannelKey(channel.provider))
        return null;

    return {
        id: channel.channel_id,
        provider: channel.provider,
        name:
            channel.name ||
            `${webhookChannelMetaByKey(channel.provider).label} 通道`,
        enabled: channel.enabled,
        status: channel.status || "active",
        minLevel: channel.min_level || "warning",
        eventTypes: parseWebhookEventTypes(channel.event_types),
        config: parseWebhookConfig(channel.config),
        sortOrder: Number(channel.sort_order ?? 0),
        maxRetries: Number(channel.max_retries ?? 3) || 3,
        retryStrategy: channel.retry_strategy || "quadratic",
        retryIntervalSeconds: Number(channel.retry_interval_seconds ?? 60) || 60,
        maxRetryDelaySeconds: Number(channel.max_retry_delay_seconds ?? 0),
    };
};

const applyWebhookChannelToForm = (channel: SavedWebhookChannel) => {
    selectedSavedWebhookChannelId.value = channel.id;
    selectedWebhookChannel.value = channel.provider;
    webhookDeliveries.value = [];
    webhookDeliveriesLoadError.value = false;
    selectedWebhookDeliveryId.value = "";
    webhookDeliveryDetailOpen.value = false;
    webhookTestError.value = "";
    webhookFieldErrors.value = {};
    webhookConfigForm.value = {
        name: channel.name,
        enabled: channel.enabled,
    };
    webhookRetryPolicy.value = {
        maxRetries: channel.maxRetries,
        retryStrategy: channel.retryStrategy,
        retryIntervalSeconds: channel.retryIntervalSeconds,
        maxRetryDelaySeconds: channel.maxRetryDelaySeconds,
    };
    webhookConfigFieldsForProvider(channel.provider).forEach((field) => {
        webhookConfigForm.value[field.key] =
            channel.config[configFieldKey(field)] ?? "";
    });
    applyWebhookTemplateConfig(channel.config);
    if (channel.provider === "bark" && !String(webhookConfigForm.value.level ?? "").trim()) {
        webhookConfigForm.value.level = "timeSensitive";
    }
    selectedWebhookAlertKeys.value =
        channel.eventTypes.length > 0 ? [...channel.eventTypes] : [];
    void loadWebhookDeliveries({ selectFirst: true });
};

const startNewWebhookChannel = (provider: WebhookChannelKey) => {
    selectedWebhookChannel.value = provider;
    selectedSavedWebhookChannelId.value = "";
    selectedWebhookDeliveryId.value = "";
    webhookDeliveryDetailOpen.value = false;
    webhookDeliveries.value = [];
    webhookDeliveriesLoadError.value = false;
    webhookTestError.value = "";
    webhookFieldErrors.value = {};
    resetWebhookForm(provider);
};

const loadSavedWebhookChannels = async () => {
    try {
        const channels: SavedWebhookChannel[] = [];
        let page = 1;
        let total = 0;
        let fetched = 0;

        do {
            const response = await api.get<SystemWebhookChannelListResponse>(
                "system/webhooks",
                {
                    params: { page, page_size: webhookChannelPageSize },
                },
            );
            const items = response.data.items;
            total = response.data.total;
            fetched += items.length;
            if (items.length === 0 && fetched < total) {
                throw new Error("webhook channel page returned no items");
            }
            channels.push(
                ...items
                    .map(mapWebhookChannelDTO)
                    .filter(
                        (channel): channel is SavedWebhookChannel =>
                            channel !== null,
                    ),
            );
            page += 1;
        } while (fetched < total && fetched > 0);

        savedWebhookChannels.value = channels;
        savedWebhookChannelsLoadError.value = false;
        const selected = channels[0];
        if (selected) {
            applyWebhookChannelToForm(selected);
        }
    } catch {
        savedWebhookChannelsLoadError.value = true;
    }
};

const nextWebhookChannelName = () => {
    const channelMeta = selectedWebhookChannelMeta.value;
    const sameProviderCount = savedWebhookChannels.value.filter(
        (channel) => channel.provider === channelMeta.key,
    ).length;
    return `${channelMeta.label} 通道 ${sameProviderCount + 1}`;
};

const buildWebhookConfigPayload = () => {
    const config: Record<string, string> = {};
    webhookConfigFieldsForProvider(selectedWebhookChannel.value).forEach(
        (field) => {
            config[configFieldKey(field)] = String(
                webhookConfigForm.value[field.key] ?? "",
            );
        },
    );
    appendWebhookTemplateConfig(config);
    return config;
};

const buildWebhookPayload = () => ({
    name:
        String(webhookConfigForm.value.name || "").trim() ||
        nextWebhookChannelName(),
    provider: selectedWebhookChannel.value,
    enabled: Boolean(webhookConfigForm.value.enabled),
    status: "active",
    min_level: "warning",
    event_types: selectedWebhookAlertKeys.value,
    config: buildWebhookConfigPayload(),
    max_retries: webhookRetryPolicy.value.maxRetries,
    retry_strategy: webhookRetryPolicy.value.retryStrategy,
    retry_interval_seconds: webhookRetryPolicy.value.retryIntervalSeconds,
    max_retry_delay_seconds: webhookRetryPolicy.value.maxRetryDelaySeconds,
});

const saveDraftWebhookChannel = async () => {
    if (!validateWebhookConfigFields()) {
        toast.warning('请填写必填字段');
        return;
    }
    try {
        const payload = buildWebhookPayload();
        const savedChannelId = selectedSavedWebhookChannelId.value;
        const isUpdate = Boolean(savedChannelId);
        const response = isUpdate
            ? await api.put<SystemWebhookChannelDTO>(
                  `system/webhooks/${savedChannelId}`,
                  payload,
              )
            : await api.post<SystemWebhookChannelDTO>(
                  "system/webhooks",
                  payload,
              );
        const savedChannel = mapWebhookChannelDTO(response.data);
        if (!savedChannel) return;

        const existingIndex = savedWebhookChannels.value.findIndex(
            (channel) => channel.id === savedChannel.id,
        );
        if (existingIndex >= 0) {
            savedWebhookChannels.value.splice(existingIndex, 1, savedChannel);
        } else {
            savedWebhookChannels.value = [savedChannel, ...savedWebhookChannels.value];
        }
        applyWebhookChannelToForm(savedChannel);
        toast.success(isUpdate ? '渠道配置已更新' : '渠道配置已保存');
    } catch {
        toast.error('保存失败，请检查配置后重试');
        return;
    }
};

const persistSavedWebhookChannelOrder = async (
    channels: SavedWebhookChannel[],
) => {
    await api.post("system/webhooks/sort", {
        orders: channels.map((channel, index) => ({
            id: channel.id,
            sort_order: index,
        })),
    });
};

const moveSavedWebhookChannel = async (
    channel: SavedWebhookChannel,
    direction: "up" | "down",
) => {
    const currentIndex = savedWebhookChannels.value.findIndex(
        (item) => item.id === channel.id,
    );
    const targetIndex =
        direction === "up" ? currentIndex - 1 : currentIndex + 1;
    if (
        currentIndex < 0 ||
        targetIndex < 0 ||
        targetIndex >= savedWebhookChannels.value.length
    )
        return;

    const nextChannels = [...savedWebhookChannels.value];
    const current = nextChannels[currentIndex]!;
    nextChannels[currentIndex] = nextChannels[targetIndex]!;
    nextChannels[targetIndex] = current;
    savedWebhookChannels.value = nextChannels;

    try {
        await persistSavedWebhookChannelOrder(nextChannels);
    } catch {
        await loadSavedWebhookChannels();
    }
};

const openDeleteSavedWebhookChannelDialog = (channel: SavedWebhookChannel) => {
    deletingWebhookChannel.value = channel;
    deleteDialogOpen.value = true;
};

const closeDeleteSavedWebhookChannelDialog = () => {
    if (deletingWebhookChannelId.value) return;

    deleteDialogOpen.value = false;
    deletingWebhookChannel.value = null;
};

const updateDeleteDialogOpen = (open: boolean) => {
    if (open) {
        deleteDialogOpen.value = true;
    } else if (!deletingWebhookChannelId.value) {
        deleteDialogOpen.value = false;
        deletingWebhookChannel.value = null;
    }
};

const confirmDeleteSavedWebhookChannel = async () => {
    const channel = deletingWebhookChannel.value;
    if (!channel || deletingWebhookChannelId.value) return;

    deletingWebhookChannelId.value = channel.id;
    try {
        await api.delete(`system/webhooks/${channel.id}`);
        const remaining = savedWebhookChannels.value.filter(
            (item) => item.id !== channel.id,
        );
        savedWebhookChannels.value = remaining;
        deleteDialogOpen.value = false;
        deletingWebhookChannel.value = null;
        const nextSelected = remaining[0];
        if (nextSelected) {
            applyWebhookChannelToForm(nextSelected);
        } else {
            startNewWebhookChannel(selectedWebhookChannel.value);
        }
    } catch {
        return;
    } finally {
        deletingWebhookChannelId.value = "";
    }
};

const testSelectedWebhookChannel = async () => {
    if (!selectedSavedWebhookChannelId.value) return;

    try {
        isTestingWebhookChannel.value = true;
        webhookTestError.value = "";
        await api.post(
            `system/webhooks/${selectedSavedWebhookChannelId.value}/test`,
        );
    } catch (error) {
        const message = resolveWebhookTestError(error);
        webhookTestError.value = message;
        toast.error(message);
    } finally {
        await loadWebhookDeliveries({ selectFirst: true }).catch(
            () => undefined,
        );
        isTestingWebhookChannel.value = false;
    }
};

const resolveWebhookTestError = (error: unknown) => {
    const maybeResponse = error as {
        response?: {
            data?: { error?: string; message?: string; status_code?: number };
        };
        message?: string;
    };
    const responseMessage =
        maybeResponse.response?.data?.error ||
        maybeResponse.response?.data?.message ||
        maybeResponse.message ||
        "";
    return /[\u3400-\u9FFF]/.test(responseMessage)
        ? responseMessage
        : "测试失败，请检查渠道配置后重试";
};

interface LoadWebhookDeliveriesOptions {
    selectFirst?: boolean;
}

const loadWebhookDeliveries = async (
    options: LoadWebhookDeliveriesOptions = {},
) => {
    const channelID = selectedSavedWebhookChannelId.value;
    if (!channelID) {
        webhookDeliveries.value = [];
        webhookDeliveriesLoadError.value = false;
        selectedWebhookDeliveryId.value = "";
        webhookDeliveryDetailOpen.value = false;
        return;
    }

    try {
        const deliveries: WebhookDeliveryDTO[] = [];
        let page = 1;
        let total = 0;
        let fetched = 0;

        do {
            const response = await api.get<SystemWebhookDeliveryListResponse>(
                "system/webhook-deliveries",
                {
                    params: { page, page_size: 20, channel_id: channelID },
                },
            );
            const items = response.data.items;
            total = response.data.total;
            fetched += items.length;
            if (items.length === 0 && fetched < total) {
                throw new Error("webhook delivery page returned no items");
            }
            deliveries.push(...items);
            page += 1;
        } while (fetched < total && fetched > 0);

        webhookDeliveries.value = deliveries;
        webhookDeliveriesLoadError.value = false;
        if (
            options.selectFirst ||
            !selectedWebhookDeliveryId.value ||
            !deliveries.some(
                (item) => item.delivery_id === selectedWebhookDeliveryId.value,
            )
        ) {
            selectedWebhookDeliveryId.value =
                deliveries[0]?.delivery_id || "";
        }
    } catch {
        webhookDeliveriesLoadError.value = true;
    }
};

const selectedWebhookDelivery = computed(
    () =>
        webhookDeliveries.value.find(
            (delivery) =>
                delivery.delivery_id === selectedWebhookDeliveryId.value,
        ) || null,
);

const selectWebhookDelivery = (delivery: WebhookDeliveryDTO) => {
    const wasClosed = !webhookDeliveryDetailOpen.value;
    selectedWebhookDeliveryId.value = delivery.delivery_id;
    if (wasClosed) {
        webhookDeliveryDetailTab.value = "request";
    }
    webhookDeliveryDetailOpen.value = true;
};

const formatWebhookDeliveryTime = (value?: string) => {
    const formatted = formatDateTime(value);
    return formatted === "-" ? "" : formatted;
};

const clearSelectedWebhookDeliveries = async () => {
    const channelID = selectedSavedWebhookChannelId.value;
    if (!channelID || webhookDeliveries.value.length === 0) return;

    try {
        await api.delete("system/webhook-deliveries", {
            params: { channel_id: channelID },
        });
        webhookDeliveries.value = [];
        selectedWebhookDeliveryId.value = "";
        webhookDeliveryDetailOpen.value = false;
    } catch {
        return;
    }
};

const replayWebhookDelivery = async (deliveryID: string) => {
    if (!deliveryID || isReplayingWebhookDelivery.value) return;

    try {
        isReplayingWebhookDelivery.value = true;
        await api.post(`system/webhook-deliveries/${deliveryID}/replay`);
        webhookDeliveryDetailOpen.value = false;
        await loadWebhookDeliveries();
        toast.success("投递已加入重放队列");
    } catch {
        toast.error("重放投递失败");
    } finally {
        isReplayingWebhookDelivery.value = false;
    }
};

onMounted(() => {
    void loadSavedWebhookChannels();
    void loadWebhookDeliveries();
});
</script>

<template>
    <div
        class="flex flex-1 overflow-y-auto p-3 md:p-4"
        data-testid="system-webhooks-page"
    >
        <div
            class="flex flex-1 flex-col items-stretch gap-4 xl:flex-row"
        >
            <section
                class="flex min-w-0 flex-1 rounded-lg border border-border/70 p-2 text-card-foreground shadow-sm"
                data-testid="system-settings-content-card"
            >
                <div class="flex h-full w-full flex-col gap-3 xl:flex-row">
                    <div
                        class="flex w-full shrink-0 flex-col xl:h-full xl:w-48"
                        data-testid="webhook-channel-panel"
                    >
                        <div
                            class="mb-2 text-center text-[13px] font-semibold leading-[18px] text-muted-foreground"
                            data-testid="webhook-channel-title"
                        >
                            钩子渠道
                        </div>
                        <div
                            class="flex min-h-0 flex-1 flex-col gap-2 rounded-md border border-border/60 bg-background/60 p-2"
                            data-testid="system-settings-inner-card"
                        >
                            <div class="flex shrink-0 items-center">
                                <Label
                                    id="webhook-channel-select-label"
                                    for="webhook-channel-select"
                                    class="sr-only"
                                >
                                    钩子渠道
                                </Label>
                                <Select
                                    id="webhook-channel-select"
                                    :model-value="selectedWebhookChannel"
                                    @update:model-value="
                                        startNewWebhookChannel(
                                            $event as WebhookChannelKey,
                                        )
                                    "
                                >
                                    <SelectTrigger
                                        id="webhook-channel-select-trigger"
                                        aria-labelledby="webhook-channel-select-label"
                                        class="h-8 w-full min-w-0 border-border/60 bg-background/80 text-xs shadow-none"
                                        data-testid="webhook-channel-select-trigger"
                                    >
                                        <span
                                            class="flex min-w-0 flex-1 items-center gap-2"
                                        >
                                            <component
                                                :is="
                                                    selectedWebhookChannelMeta.icon
                                                "
                                                :class="
                                                    cn(
                                                        'h-3.5 w-3.5 shrink-0',
                                                        selectedWebhookChannelMeta.iconClass,
                                                    )
                                                "
                                            />
                                            <span class="truncate">{{
                                                selectedWebhookChannelMeta.label
                                            }}</span>
                                        </span>
                                    </SelectTrigger>
                                    <SelectContent>
                                        <SelectItem
                                            v-for="channel in webhookChannels"
                                            :key="channel.key"
                                            :value="channel.key"
                                            class="text-xs"
                                            :data-testid="`webhook-channel-option-${channel.key}`"
                                        >
                                            <span
                                                class="flex min-w-0 items-center gap-2"
                                            >
                                                <component
                                                    :is="channel.icon"
                                                    :class="
                                                        cn(
                                                            'h-3.5 w-3.5 shrink-0',
                                                            channel.iconClass,
                                                        )
                                                    "
                                                />
                                                <span class="truncate">{{
                                                    channel.label
                                                }}</span>
                                            </span>
                                        </SelectItem>
                                    </SelectContent>
                                </Select>
                            </div>
                            <div
                                v-if="savedWebhookChannelsLoadError"
                                class="flex min-h-0 flex-1 items-center justify-center gap-2 rounded-md border border-destructive/30 bg-destructive/5 px-2 py-4 text-center text-[11px] leading-4 text-destructive"
                                data-testid="webhook-saved-channel-load-error"
                            >
                                <AlertTriangle class="h-3.5 w-3.5 shrink-0" />
                                <span>渠道列表加载失败</span>
                                <TooltipButton
                                    label="重新加载渠道列表"
                                    type="button"
                                    variant="ghost"
                                    size="icon"
                                    class="h-6 w-6 text-destructive hover:text-destructive"
                                    data-testid="webhook-saved-channel-retry"
                                    @click="void loadSavedWebhookChannels()"
                                >
                                    <RotateCcw class="h-3.5 w-3.5" />
                                </TooltipButton>
                            </div>
                            <div
                                v-else-if="savedWebhookChannels.length === 0"
                                class="flex min-h-0 flex-1 items-center justify-center rounded-md border border-dashed border-border/60 px-2 py-4 text-center text-[11px] leading-4 text-muted-foreground"
                                data-testid="webhook-saved-channel-empty"
                            >
                                保存配置后显示在这里
                            </div>
                            <div
                                v-else
                                class="min-h-0 w-full flex-1 space-y-1 overflow-x-hidden overflow-y-auto"
                                data-testid="webhook-saved-channel-list"
                            >
                                <div
                                    v-for="channel in savedWebhookChannels"
                                    :key="channel.id"
                                    :data-testid="`webhook-saved-channel-card-${channel.id}`"
                                    :class="
                                        cn(
                                            'flex min-h-9 w-full min-w-0 items-center gap-1 overflow-hidden rounded-md border p-1 text-[11px] leading-4 transition-colors',
                                            selectedSavedWebhookChannelId ===
                                                channel.id
                                                ? 'border-primary/40 bg-primary/10 text-primary shadow-[inset_0_0_0_1px_hsl(var(--primary)/0.08)]'
                                                : 'border-border/60 bg-background/80 text-muted-foreground hover:bg-muted/60 hover:text-foreground',
                                        )
                                    "
                                >
                                    <button
                                        type="button"
                                        class="flex min-w-0 flex-1 items-center gap-2 rounded px-1 py-1 text-left outline-none transition-colors hover:bg-muted/40 focus-visible:ring-1 focus-visible:ring-ring"
                                        :data-testid="`webhook-saved-channel-item-${channel.id}`"
                                        :aria-pressed="
                                            selectedSavedWebhookChannelId ===
                                            channel.id
                                        "
                                        @click="
                                            applyWebhookChannelToForm(channel)
                                        "
                                    >
                                        <component
                                            :is="
                                                webhookChannelMetaByKey(
                                                    channel.provider,
                                                ).icon
                                            "
                                            :class="
                                                cn(
                                                    'h-3.5 w-3.5 shrink-0',
                                                    webhookChannelMetaByKey(
                                                        channel.provider,
                                                    ).iconClass,
                                                )
                                            "
                                        />
                                        <span class="min-w-0 flex-1">
                                            <span
                                                class="block truncate font-medium"
                                                >{{ channel.name }}</span
                                            >
                                            <span
                                                class="block truncate text-[10px] opacity-75"
                                            >
                                                {{
                                                    webhookChannelMetaByKey(
                                                        channel.provider,
                                                    ).label
                                                }}
                                            </span>
                                        </span>
                                    </button>
                                    <DropdownMenu>
                                        <TooltipDropdownMenuTriggerButton
                                            label="更多操作"
                                            class="h-6 w-6 shrink-0 text-muted-foreground hover:text-foreground"
                                            :data-testid="`webhook-saved-channel-actions-${channel.id}`"
                                        >
                                            <MoreHorizontal
                                                class="h-3.5 w-3.5"
                                            />
                                        </TooltipDropdownMenuTriggerButton>
                                        <DropdownMenuContent
                                            align="end"
                                            class="relative left-[5px] min-w-[72px]"
                                        >
                                            <DropdownMenuItem
                                                class="justify-center text-center text-xs"
                                                :disabled="
                                                    savedWebhookChannels[0]
                                                        ?.id === channel.id
                                                "
                                                :data-testid="`webhook-saved-channel-move-up-${channel.id}`"
                                                @select="
                                                    moveSavedWebhookChannel(
                                                        channel,
                                                        'up',
                                                    )
                                                "
                                            >
                                                上移
                                            </DropdownMenuItem>
                                            <DropdownMenuItem
                                                class="justify-center text-center text-xs"
                                                :disabled="
                                                    savedWebhookChannels[
                                                        savedWebhookChannels.length -
                                                            1
                                                    ]?.id === channel.id
                                                "
                                                :data-testid="`webhook-saved-channel-move-down-${channel.id}`"
                                                @select="
                                                    moveSavedWebhookChannel(
                                                        channel,
                                                        'down',
                                                    )
                                                "
                                            >
                                                下移
                                            </DropdownMenuItem>
                                            <DropdownMenuItem
                                                class="justify-center text-center text-xs text-destructive"
                                                :data-testid="`webhook-saved-channel-delete-${channel.id}`"
                                                @select="
                                                    openDeleteSavedWebhookChannelDialog(
                                                        channel,
                                                    )
                                                "
                                            >
                                                删除
                                            </DropdownMenuItem>
                                        </DropdownMenuContent>
                                    </DropdownMenu>
                                </div>
                            </div>
                        </div>
                    </div>
                    <div class="flex min-w-0 flex-1 flex-col gap-3 xl:flex-row">
                        <div
                            class="flex min-h-[24rem] min-w-0 flex-col xl:h-full xl:basis-[70%]"
                            data-testid="webhook-config-panel"
                        >
                            <div
                                class="mb-2 text-center text-[13px] font-semibold leading-[18px] text-muted-foreground"
                            >
                                渠道配置
                            </div>
                            <div
                                class="flex min-h-0 flex-1 flex-col rounded-md border border-border/60 bg-background/60 p-3"
                                data-testid="webhook-config-card"
                            >
                                <div
                                    class="grid min-h-0 flex-1 content-start gap-2.5 overflow-y-auto px-0.5 xl:grid-cols-2"
                                    data-testid="webhook-config-fields"
                                >
                                    <div
                                        v-for="(
                                            field, fieldIndex
                                        ) in selectedWebhookConfigFields"
                                        :key="`${selectedWebhookChannel}-${field.key}`"
                                        :data-testid="
                                            field.key === 'name'
                                                ? 'webhook-channel-name-field'
                                                : `webhook-config-field-wrapper-${field.key}`
                                        "
                                        :class="
                                            cn(
                                                'min-w-0',
                                                field.key === 'name'
                                                    ? ''
                                                    : 'space-y-1.5',
                                                field.key === 'barkUrl' ||
                                                    field.key === 'webhookUrl'
                                                    ? 'xl:col-span-2'
                                                    : '',
                                            )
                                        "
                                    >
                                        <div
                                            v-if="field.kind === 'switch'"
                                            class="space-y-1.5 xl:flex xl:h-full xl:flex-col xl:justify-end"
                                            data-testid="webhook-status-actions-stack"
                                        >
                                            <div
                                                class="flex min-w-0 items-end gap-2"
                                                data-testid="webhook-status-actions-field"
                                            >
                                                <div
                                                    class="min-w-0 flex-1 space-y-1.5"
                                                >
                                                    <div
                                                        aria-hidden="true"
                                                        class="invisible text-xs xl:leading-none text-muted-foreground"
                                                    >
                                                        {{ field.label }}
                                                    </div>
                                                    <div
                                                        class="flex h-8 items-center justify-between rounded-md border border-input bg-card/50 px-3"
                                                    >
                                                        <Label
                                                            :for="
                                                                webhookFieldDomId(
                                                                    fieldIndex,
                                                                )
                                                            "
                                                            class="text-xs text-muted-foreground"
                                                        >
                                                            {{ field.label }}
                                                        </Label>
                                                        <Switch
                                                            v-model="
                                                                webhookConfigForm[
                                                                    field.key
                                                                ] as boolean
                                                            "
                                                            :id="
                                                                webhookFieldDomId(
                                                                    fieldIndex,
                                                                )
                                                            "
                                                            :data-testid="`webhook-config-field-${field.key}`"
                                                        />
                                                    </div>
                                                </div>
                                                    <TooltipProvider>
                                                        <div class="shrink-0 space-y-1.5">
                                                            <div
                                                                aria-hidden="true"
                                                                class="invisible text-xs xl:leading-none text-muted-foreground"
                                                                data-testid="webhook-config-actions-label"
                                                            >
                                                                快捷操作
                                                            </div>
                                                            <div
                                                                class="flex h-8 items-center gap-1.5"
                                                                data-testid="webhook-config-actions"
                                                            >
                                                        <Tooltip>
                                                            <TooltipTrigger
                                                                as-child
                                                            >
                                                                <Button
                                                                    type="button"
                                                                    variant="outline"
                                                                    size="icon"
                                                                    class="h-8 w-8 border-input bg-card/50 text-muted-foreground shadow-none hover:bg-background/70 hover:text-foreground"
                                                                    :disabled="
                                                                        !selectedSavedWebhookChannelId ||
                                                                        isTestingWebhookChannel
                                                                    "
                                                                    aria-label="测试渠道"
                                                                    data-testid="webhook-config-inline-test-button"
                                                                    @click="
                                                                        testSelectedWebhookChannel
                                                                    "
                                                                >
                                                                    <Loader2
                                                                        v-if="
                                                                            isTestingWebhookChannel
                                                                        "
                                                                        class="h-3.5 w-3.5 animate-spin"
                                                                    />
                                                                    <Send
                                                                        v-else
                                                                        class="h-3.5 w-3.5"
                                                                    />
                                                                </Button>
                                                            </TooltipTrigger>
                                                            <TooltipContent
                                                                side="top"
                                                            >
                                                                测试渠道
                                                            </TooltipContent>
                                                        </Tooltip>
                                                        <Tooltip>
                                                            <TooltipTrigger
                                                                as-child
                                                            >
                                                                <Button
                                                                    type="button"
                                                                    size="icon"
                                                                    class="h-8 w-8"
                                                                    aria-label="保存渠道"
                                                                    data-testid="webhook-config-inline-save-button"
                                                                    @click="
                                                                        saveDraftWebhookChannel
                                                                    "
                                                                >
                                                                    <Save
                                                                        class="h-3.5 w-3.5"
                                                                    />
                                                                </Button>
                                                            </TooltipTrigger>
                                                            <TooltipContent
                                                                side="top"
                                                            >
                                                                保存渠道
                                                            </TooltipContent>
                                                        </Tooltip>
                                                            </div>
                                                        </div>
                                                    </TooltipProvider>
                                            </div>
                                        </div>
                                        <template v-else>
                                            <div
                                                class="flex min-w-0 items-end gap-2"
                                                :data-testid="
                                                    field.key === 'name'
                                                        ? 'webhook-channel-name-advanced-row'
                                                        : undefined
                                                "
                                            >
                                                <div class="min-w-0 flex-1 space-y-1.5">
                                                    <Label
                                                        :for="
                                                            webhookFieldDomId(
                                                                fieldIndex,
                                                            )
                                                        "
                                                        class="text-xs text-muted-foreground"
                                                    >
                                                        {{ field.label }}
                                                        <span
                                                            v-if="field.required"
                                                            class="text-destructive"
                                                        >*</span>
                                                    </Label>
                                                    <Input
                                                        :model-value="
                                                            String(
                                                                webhookConfigForm[
                                                                    field.key
                                                                ] ?? '',
                                                            )
                                                        "
                                                        :id="
                                                            webhookFieldDomId(
                                                                fieldIndex,
                                                            )
                                                        "
                                                        :name="
                                                            webhookFieldDomName(
                                                                fieldIndex,
                                                            )
                                                        "
                                                        class="h-8 min-w-0 bg-card/50 pl-3.5 text-xs"
                                                        :class="
                                                            cn(
                                                                webhookFieldErrors[
                                                                    field.key
                                                                ]
                                                                    ? 'border-destructive'
                                                                    : '',
                                                            )
                                                        "
                                                        :type="
                                                            webhookFieldType(
                                                                field,
                                                            )
                                                        "
                                                        :autocomplete="
                                                            webhookFieldAutocomplete(
                                                                field,
                                                            )
                                                        "
                                                        :data-lpignore="
                                                            isSensitiveWebhookField(
                                                                field,
                                                            )
                                                                ? 'true'
                                                                : undefined
                                                        "
                                                        :data-1p-ignore="
                                                            isSensitiveWebhookField(
                                                                field,
                                                            )
                                                                ? 'true'
                                                                : undefined
                                                        "
                                                        :placeholder="
                                                            field.placeholder
                                                        "
                                                        :data-testid="`webhook-config-field-${field.key}`"
                                                        @update:model-value="
                                                            webhookConfigForm[
                                                                field.key
                                                            ] = String($event);
                                                            clearWebhookFieldError(
                                                                field.key,
                                                            )
                                                        "
                                                    />
                                                </div>
                                                <div
                                                    v-if="
                                                        field.key === 'name' &&
                                                        hasWebhookAdvancedConfig
                                                    "
                                                    class="w-24 shrink-0 space-y-1.5"
                                                >
                                                    <div
                                                        aria-hidden="true"
                                                        class="invisible text-xs xl:leading-none text-muted-foreground"
                                                    >
                                                        更多配置
                                                    </div>
                                                    <Button
                                                        type="button"
                                                        variant="outline"
                                                        size="sm"
                                                        class="h-8 w-full justify-center border-input bg-card/50 px-3 text-xs text-muted-foreground shadow-none hover:bg-background/70 hover:text-foreground"
                                                        :data-testid="
                                                            webhookAdvancedButtonTestId
                                                        "
                                                        @click="
                                                            openWebhookAdvancedConfigDialog
                                                        "
                                                    >
                                                        更多配置
                                                    </Button>
                                                </div>
                                            </div>
                                            <p
                                                v-if="webhookFieldErrors[field.key]"
                                                class="text-[11px] leading-4 text-destructive"
                                                :data-testid="`webhook-config-error-${field.key}`"
                                            >
                                                {{ webhookFieldErrors[field.key] }}
                                            </p>
                                        </template>
                                    </div>
                                    <div
                                        class="min-w-0 space-y-2 xl:col-span-2"
                                    >
                                        <button
                                            type="button"
                                            class="flex h-8 w-full items-center justify-between rounded-md border border-border/60 bg-card/50 px-3 text-xs font-medium text-muted-foreground transition-colors hover:bg-background/70 hover:text-foreground"
                                            :aria-expanded="
                                                isWebhookTemplateSettingsExpanded
                                            "
                                            data-testid="webhook-template-settings-toggle"
                                            @click="
                                                isWebhookTemplateSettingsExpanded =
                                                    !isWebhookTemplateSettingsExpanded
                                            "
                                        >
                                            <span>推送模板</span>
                                            <ChevronDown
                                                :class="
                                                    cn(
                                                        'h-3.5 w-3.5 transition-transform',
                                                        isWebhookTemplateSettingsExpanded
                                                            ? 'rotate-180'
                                                            : '',
                                                    )
                                                "
                                            />
                                        </button>
                                        <div
                                            v-if="
                                                isWebhookTemplateSettingsExpanded
                                            "
                                            class="space-y-3 rounded-md border border-border/60 bg-card/50 p-3"
                                            data-testid="webhook-template-settings"
                                        >
                                            <div
                                                class="flex flex-col gap-3 md:flex-row md:items-center"
                                            >
                                                <div
                                                    class="flex min-w-0 flex-1 items-center gap-2"
                                                >
                                                    <Label
                                                        id="webhook-template-kind-desktop-label"
                                                        for="webhook-template-kind-desktop"
                                                        class="sr-only"
                                                    >
                                                        模板类型
                                                    </Label>
                                                    <Select
                                                        id="webhook-template-kind-desktop"
                                                        v-model="selectedWebhookTemplateKind"
                                                    >
                                                        <SelectTrigger
                                                            id="webhook-template-kind-desktop-trigger"
                                                            aria-labelledby="webhook-template-kind-desktop-label"
                                                            class="hidden h-8 w-full min-w-0 bg-background/70 px-3 text-xs md:flex"
                                                            data-testid="webhook-template-kind-select-desktop"
                                                        >
                                                            <span class="truncate">
                                                                {{
                                                                    webhookTemplateOptions.find(
                                                                        (option) =>
                                                                            option.key ===
                                                                            selectedWebhookTemplateKind,
                                                                    )?.label
                                                                }}
                                                            </span>
                                                        </SelectTrigger>
                                                        <SelectContent
                                                            class="hidden md:block"
                                                            data-testid="webhook-template-kind-select-desktop-options"
                                                        >
                                                            <SelectItem
                                                            v-for="option in webhookTemplateOptions"
                                                            :key="option.key"
                                                            :value="option.key"
                                                            class="text-xs"
                                                        >
                                                            {{ option.label }}
                                                            </SelectItem>
                                                        </SelectContent>
                                                    </Select>
                                                    <Label
                                                        id="webhook-template-kind-mobile-label"
                                                        for="webhook-template-kind-mobile"
                                                        class="sr-only"
                                                    >
                                                        模板类型
                                                    </Label>
                                                    <Select
                                                        id="webhook-template-kind-mobile"
                                                        v-model="selectedWebhookTemplateKind"
                                                    >
                                                        <SelectTrigger
                                                            id="webhook-template-kind-mobile-trigger"
                                                            aria-labelledby="webhook-template-kind-mobile-label"
                                                            class="h-8 min-w-0 bg-background/70 px-3 text-xs md:hidden"
                                                            data-testid="webhook-template-kind-select-mobile"
                                                        >
                                                            <span class="truncate">
                                                                {{
                                                                    webhookTemplateOptions.find(
                                                                        (option) =>
                                                                            option.key ===
                                                                            selectedWebhookTemplateKind,
                                                                    )?.label
                                                                }}
                                                            </span>
                                                        </SelectTrigger>
                                                        <SelectContent class="md:hidden">
                                                            <SelectItem
                                                                v-for="option in webhookTemplateOptions"
                                                                :key="option.key"
                                                                :value="option.key"
                                                                class="text-xs"
                                                            >
                                                                {{ option.label }}
                                                            </SelectItem>
                                                        </SelectContent>
                                                    </Select>
                                                    <TooltipButton
                                                        type="button"
                                                        variant="outline"
                                                        size="icon"
                                                        class="h-8 w-8 shrink-0"
                                                        label="缺省模版"
                                                        data-testid="webhook-template-default-button"
                                                        @click="
                                                            applyDefaultWebhookTemplate
                                                        "
                                                    >
                                                        <RotateCcw
                                                            class="h-3.5 w-3.5"
                                                        />
                                                    </TooltipButton>
                                                </div>
                                                <div class="min-w-0 flex-1">
                                                    <div
                                                        class="flex h-8 items-center justify-between rounded-md border border-input bg-background/70 px-3"
                                                    >
                                                        <span
                                                            class="text-xs text-muted-foreground"
                                                            >启用状态</span
                                                        >
                                                        <Switch
                                                            :model-value="
                                                                isTruthyConfigValue(
                                                                    webhookConfigForm.templateEnabled,
                                                                )
                                                            "
                                                            data-testid="webhook-template-enabled-switch"
                                                            @update:model-value="
                                                                webhookConfigForm.templateEnabled =
                                                                    $event
                                                            "
                                                        />
                                                    </div>
                                                </div>
                                            </div>
                                            <Label
                                                id="webhook-template-textarea-label"
                                                for="webhook-template-textarea"
                                                class="sr-only"
                                            >
                                                推送模板内容
                                            </Label>
                                            <textarea
                                                id="webhook-template-textarea"
                                                v-model="
                                                    selectedWebhookTemplateText
                                                "
                                                class="h-32 w-full resize-none rounded-md border border-input bg-background/70 px-3 py-2 text-xs leading-5 text-foreground shadow-sm outline-none transition-colors placeholder:text-muted-foreground focus-visible:ring-1 focus-visible:ring-ring"
                                                placeholder="第一行作为标题，其余内容作为正文。可用变量：{{title}} {{message}} {{level}} {{event_type}} {{time}} {{app_name}} {{fields.xxx}}"
                                                data-testid="webhook-template-textarea"
                                            />
                                            <div class="text-[11px] leading-4 text-muted-foreground">
                                                模板内容随渠道配置一并保存
                                            </div>
                                        </div>
                                    </div>
                                    <div
                                        class="min-w-0 space-y-2 xl:col-span-2"
                                    >
                                        <button
                                            type="button"
                                            class="flex h-8 w-full items-center justify-between rounded-md border border-border/60 bg-card/50 px-3 text-xs font-medium text-muted-foreground transition-colors hover:bg-background/70 hover:text-foreground"
                                            :aria-expanded="isWebhookRetrySettingsExpanded"
                                            data-testid="webhook-retry-settings-toggle"
                                            @click="isWebhookRetrySettingsExpanded = !isWebhookRetrySettingsExpanded"
                                        >
                                            <span>重试策略</span>
                                            <ChevronDown
                                                :class="cn('h-3.5 w-3.5 transition-transform', isWebhookRetrySettingsExpanded ? 'rotate-180' : '')"
                                            />
                                        </button>
                                        <div
                                            v-if="isWebhookRetrySettingsExpanded"
                                            class="grid gap-2 rounded-md border border-border/60 bg-card/50 p-2 md:grid-cols-2"
                                            data-testid="webhook-retry-settings"
                                        >
                                            <div class="space-y-1.5">
                                                <Label
                                                    id="webhook-retry-max-retries-label"
                                                    for="webhook-retry-max-retries"
                                                    class="text-xs text-muted-foreground"
                                                >最多尝试次数</Label>
                                                <Input
                                                    id="webhook-retry-max-retries"
                                                    v-model.number="webhookRetryPolicy.maxRetries"
                                                    type="number"
                                                    min="1"
                                                    max="20"
                                                    class="h-8 bg-background/70 text-xs"
                                                    data-testid="webhook-retry-max-retries"
                                                />
                                            </div>
                                            <div class="space-y-1.5">
                                                <Label
                                                    id="webhook-retry-strategy-label"
                                                    for="webhook-retry-strategy"
                                                    class="text-xs text-muted-foreground"
                                                >退避策略</Label>
                                                <Select
                                                    id="webhook-retry-strategy"
                                                    :model-value="webhookRetryPolicy.retryStrategy"
                                                    @update:model-value="webhookRetryPolicy.retryStrategy = String($event)"
                                                >
                                                    <SelectTrigger
                                                        id="webhook-retry-strategy-trigger"
                                                        aria-labelledby="webhook-retry-strategy-label"
                                                        class="h-8 bg-background/70 text-xs"
                                                    >
                                                        <span class="truncate">{{ webhookRetryPolicy.retryStrategy === 'fixed' ? '固定间隔' : webhookRetryPolicy.retryStrategy === 'exponential' ? '指数退避' : '平方退避（兼容）' }}</span>
                                                    </SelectTrigger>
                                                    <SelectContent>
                                                        <SelectItem value="quadratic" class="text-xs" data-testid="webhook-retry-strategy-quadratic">平方退避（兼容）</SelectItem>
                                                        <SelectItem value="fixed" class="text-xs" data-testid="webhook-retry-strategy-fixed">固定间隔</SelectItem>
                                                        <SelectItem value="exponential" class="text-xs" data-testid="webhook-retry-strategy-exponential">指数退避</SelectItem>
                                                    </SelectContent>
                                                </Select>
                                            </div>
                                            <div class="space-y-1.5">
                                                <Label
                                                    id="webhook-retry-interval-seconds-label"
                                                    for="webhook-retry-interval-seconds"
                                                    class="text-xs text-muted-foreground"
                                                >基础间隔（秒）</Label>
                                                <Input
                                                    id="webhook-retry-interval-seconds"
                                                    v-model.number="webhookRetryPolicy.retryIntervalSeconds"
                                                    type="number"
                                                    min="1"
                                                    max="86400"
                                                    class="h-8 bg-background/70 text-xs"
                                                    data-testid="webhook-retry-interval-seconds"
                                                />
                                            </div>
                                            <div class="space-y-1.5">
                                                <Label
                                                    id="webhook-retry-max-delay-seconds-label"
                                                    for="webhook-retry-max-delay-seconds"
                                                    class="text-xs text-muted-foreground"
                                                >最大延迟（秒）</Label>
                                                <Input
                                                    id="webhook-retry-max-delay-seconds"
                                                    v-model.number="webhookRetryPolicy.maxRetryDelaySeconds"
                                                    type="number"
                                                    min="0"
                                                    max="604800"
                                                    class="h-8 bg-background/70 text-xs"
                                                    data-testid="webhook-retry-max-delay-seconds"
                                                />
                                            </div>
                                        </div>
                                    </div>
                                    <div
                                        class="min-w-0 space-y-2 xl:col-span-2"
                                    >
                                        <button
                                            type="button"
                                            class="flex h-8 w-full items-center justify-between rounded-md border border-border/60 bg-card/50 px-3 text-xs font-medium text-muted-foreground transition-colors hover:bg-background/70 hover:text-foreground"
                                            :aria-expanded="
                                                isAlertItemsExpanded
                                            "
                                            aria-controls="webhook-alert-items-content"
                                            data-testid="webhook-alert-items-toggle"
                                            @click="
                                                isAlertItemsExpanded =
                                                    !isAlertItemsExpanded
                                            "
                                        >
                                            <span>告警条目</span>
                                            <ChevronDown
                                                :class="
                                                    cn(
                                                        'h-3.5 w-3.5 transition-transform',
                                                        isAlertItemsExpanded
                                                            ? 'rotate-180'
                                                            : '',
                                                    )
                                                "
                                            />
                                        </button>
                                        <Transition name="collapse-panel-fade">
                                        <div
                                            v-if="isAlertItemsExpanded"
                                            id="webhook-alert-items-content"
                                            class="collapse-panel-transition collapse-panel-fade grid grid-cols-1 gap-2 rounded-md border border-border/60 bg-card/50 p-2 sm:grid-cols-3"
                                            data-testid="webhook-alert-items"
                                        >
                                            <div
                                                v-for="group in webhookAlertGroups"
                                                :key="group.key"
                                                class="space-y-2"
                                                :data-testid="`webhook-alert-group-${group.key}`"
                                            >
                                                <div
                                                    class="text-xs font-medium text-foreground"
                                                >
                                                    {{ group.label }}
                                                </div>
                                                <label
                                                    v-for="item in group.items"
                                                    :key="item.key"
                                                    class="flex min-h-7 items-center gap-2 rounded border border-transparent px-1.5 text-xs text-muted-foreground transition-colors hover:border-border/60 hover:bg-background/70 hover:text-foreground"
                                                >
                                                    <input
                                                        v-model="selectedWebhookAlertKeys"
                                                        type="checkbox"
                                                        class="h-3.5 w-3.5 rounded border-border accent-primary"
                                                        :value="item.key"
                                                        :data-testid="`webhook-alert-item-${item.key}`"
                                                    />
                                                    <span
                                                        class="truncate"
                                                        >{{
                                                            item.label
                                                        }}</span
                                                    >
                                                </label>
                                            </div>
                                        </div>
                                        </Transition>
                                    </div>
                                </div>
                            </div>
                        </div>
                        <div
                            class="flex min-h-[18rem] min-w-0 flex-col xl:h-full xl:basis-[30%]"
                            data-testid="webhook-log-panel"
                        >
                            <div
                                class="mb-2 flex items-center justify-between gap-2 text-[13px] font-semibold leading-[18px] text-muted-foreground"
                            >
                                <span>钩子日志</span>
                                <TooltipButton
                                    label="清空日志"
                                    type="button"
                                    variant="ghost"
                                    size="icon"
                                    class="h-6 w-6"
                                    :disabled="
                                        !selectedSavedWebhookChannelId ||
                                        webhookDeliveries.length === 0 ||
                                        webhookDeliveriesLoadError
                                    "
                                    data-testid="webhook-log-clear-button"
                                    @click="clearSelectedWebhookDeliveries"
                                >
                                    <Trash2 class="h-3.5 w-3.5" />
                                </TooltipButton>
                            </div>
                            <div
                                class="flex min-h-0 flex-1 flex-col rounded-md border border-border/60 bg-background/60 p-2"
                                data-testid="webhook-log-card"
                            >
                                <div
                                    v-if="webhookTestError"
                                    class="mb-2 rounded-md border border-destructive/30 bg-destructive/10 px-2 py-1.5 text-[11px] leading-4 text-destructive"
                                    data-testid="webhook-test-error"
                                >
                                    {{ webhookTestError }}
                                </div>
                                <div
                                    v-if="webhookDeliveriesLoadError"
                                    class="flex min-h-0 flex-1 items-center justify-center gap-2 rounded-md border border-destructive/30 bg-destructive/5 px-2 py-4 text-center text-[11px] leading-4 text-destructive"
                                    data-testid="webhook-delivery-load-error"
                                >
                                    <AlertTriangle class="h-3.5 w-3.5 shrink-0" />
                                    <span>投递日志加载失败</span>
                                    <TooltipButton
                                        label="重新加载投递日志"
                                        type="button"
                                        variant="ghost"
                                        size="icon"
                                        class="h-6 w-6 text-destructive hover:text-destructive"
                                        data-testid="webhook-delivery-retry"
                                        @click="void loadWebhookDeliveries({ selectFirst: true })"
                                    >
                                        <RotateCcw class="h-3.5 w-3.5" />
                                    </TooltipButton>
                                </div>
                                <div
                                    v-else-if="webhookDeliveries.length === 0"
                                    class="flex min-h-0 flex-1 items-center justify-center rounded-md border border-dashed border-border/60 px-2 py-4 text-center text-[11px] leading-4 text-muted-foreground"
                                    data-testid="webhook-log-empty"
                                >
                                    暂无投递日志
                                </div>
                                <div
                                    v-else
                                    class="min-h-0 flex-1 space-y-1 overflow-y-auto pr-1"
                                    data-testid="webhook-delivery-list"
                                >
                                    <button
                                        v-for="delivery in webhookDeliveries"
                                        :key="delivery.delivery_id"
                                        type="button"
                                        :data-testid="`webhook-delivery-item-${delivery.delivery_id}`"
                                        :aria-pressed="
                                            selectedWebhookDeliveryId ===
                                            delivery.delivery_id
                                        "
                                        :class="
                                            cn(
                                                'w-full rounded-md border px-2 py-1.5 text-left text-[11px] transition-colors',
                                                selectedWebhookDeliveryId ===
                                                    delivery.delivery_id
                                                    ? 'border-primary/30 bg-primary/10 text-primary'
                                                    : 'border-border/50 bg-card/40 text-muted-foreground hover:bg-muted/60 hover:text-foreground',
                                            )
                                        "
                                        @click="selectWebhookDelivery(delivery)"
                                    >
                                        <div
                                            class="flex items-center justify-between gap-2"
                                        >
                                            <span
                                                class="truncate font-medium"
                                                >{{
                                                    formatWebhookEventType(
                                                        delivery.event_type,
                                                    )
                                                }}</span
                                            >
                                            <span
                                                class="shrink-0 rounded bg-muted px-1 py-0.5 text-[10px]"
                                            >
                                                {{ getWebhookDeliveryStatusLabel(delivery.status) }}
                                            </span>
                                        </div>
                                        <div
                                            class="mt-1 flex items-center justify-between gap-2 text-[10px] opacity-75"
                                        >
                                            <span class="truncate">{{
                                                formatWebhookDeliveryTime(
                                                    delivery.created_at,
                                                ) ||
                                                delivery.level
                                            }}</span>
                                            <span class="shrink-0"
                                                >{{
                                                    delivery.response_status ||
                                                    0
                                                }}
                                                /
                                                {{ delivery.attempts }}次</span
                                            >
                                        </div>
                                    </button>
                                </div>
                            </div>
                        </div>
                    </div>
	                </div>
	            </section>
	        </div>
        <WebhookBarkAdvancedDialog
            v-if="barkAdvancedDialogOpen"
            v-model:open="barkAdvancedDialogOpen"
            :config="webhookConfigForm"
        />
        <WebhookDingtalkAdvancedDialog
            v-if="dingtalkAdvancedDialogOpen"
            v-model:open="dingtalkAdvancedDialogOpen"
            :config="webhookConfigForm"
        />
        <WebhookDiscordAdvancedDialog
            v-if="discordAdvancedDialogOpen"
            v-model:open="discordAdvancedDialogOpen"
            :config="webhookConfigForm"
        />
        <WebhookFeishuAdvancedDialog
            v-if="feishuAdvancedDialogOpen"
            v-model:open="feishuAdvancedDialogOpen"
            :config="webhookConfigForm"
        />
        <WebhookGenericAdvancedDialog
            v-if="genericAdvancedDialogOpen"
            v-model:open="genericAdvancedDialogOpen"
            :config="webhookConfigForm"
        />
        <WebhookSlackAdvancedDialog
            v-if="slackAdvancedDialogOpen"
            v-model:open="slackAdvancedDialogOpen"
            :config="webhookConfigForm"
        />
        <WebhookTelegramAdvancedDialog
            v-if="telegramAdvancedDialogOpen"
            v-model:open="telegramAdvancedDialogOpen"
            :config="webhookConfigForm"
        />
        <WebhookDeliveryDetailDialog
            v-if="webhookDeliveryDetailOpen"
            v-model:open="webhookDeliveryDetailOpen"
            :delivery="selectedWebhookDelivery"
            :replaying="isReplayingWebhookDelivery"
            @replay="replayWebhookDelivery"
        />
        <Dialog :open="deleteDialogOpen" @update:open="updateDeleteDialogOpen">
            <DialogContent
                class="max-w-[520px] sm:p-6"
                data-testid="webhook-delete-dialog"
            >
                <DialogHeader class="sm:border-b sm:pb-4">
                    <DialogTitle class="flex items-center text-destructive">
                        <AlertTriangle class="mr-2 h-5 w-5" />
                        确认删除
                    </DialogTitle>
                    <DialogDescription>
                        确定要删除「{{
                            deletingWebhookChannel?.name || "未命名渠道"
                        }}」渠道吗？
                    </DialogDescription>
                </DialogHeader>
                <div
                    class="flex flex-col gap-3 text-sm text-muted-foreground sm:flex-row sm:items-center sm:gap-4"
                >
                    <div
                        class="relative rounded-lg border border-border/60 bg-muted/10 px-3 pb-3 pt-6 sm:space-y-1 sm:rounded-none sm:border-0 sm:bg-transparent sm:px-0 sm:py-0"
                        data-testid="webhook-delete-confirm-panel"
                    >
                        <p
                            class="hidden text-xs font-semibold text-muted-foreground sm:block"
                        >
                            操作说明
                        </p>
                        <p class="text-xs text-muted-foreground/70">
                            删除后，渠道告警投递和配置立即失效。
                        </p>
                        <span
                            class="pointer-events-none absolute right-3 top-2 inline-flex items-center rounded-md bg-primary/10 px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-primary sm:hidden"
                        >
                            操作说明
                        </span>
                    </div>
                    <div
                        class="flex items-center justify-end gap-2 sm:ml-auto sm:shrink-0"
                        data-testid="webhook-delete-confirm-actions"
                    >
                        <Button
                            variant="outline"
                            :disabled="deletingWebhookChannelId !== ''"
                            data-testid="webhook-delete-cancel-button"
                            @click="closeDeleteSavedWebhookChannelDialog"
                        >
                            取消
                        </Button>
                        <Button
                            variant="destructive"
                            :disabled="deletingWebhookChannelId !== ''"
                            data-testid="webhook-delete-confirm-button"
                            @click="confirmDeleteSavedWebhookChannel"
                        >
                            <Loader2
                                v-if="deletingWebhookChannelId !== ''"
                                class="mr-2 h-4 w-4 animate-spin"
                            />
                            确认删除
                        </Button>
                    </div>
                </div>
            </DialogContent>
        </Dialog>
    </div>
</template>
