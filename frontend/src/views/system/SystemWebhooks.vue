<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from "vue";
import type { Component } from "vue";
import {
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
    Send,
    ShieldCheck,
    Trash2,
    Webhook,
} from "lucide-vue-next";
import { Button } from "@/components/ui/button";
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
    DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
} from "@/components/ui/dialog";
import api from "@/lib/axios";
import { cn } from "@/lib/utils";
import { useToast } from "@/composables/useToast";

type SettingsSectionKey = "webhooks" | "security";
type WebhookChannelKey =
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

interface SettingsSection {
    key: SettingsSectionKey;
    label: string;
    icon: Component;
}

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

const activeSection = ref<SettingsSectionKey>("webhooks");
const selectedWebhookChannel = ref<WebhookChannelKey>("telegram");
const selectedSavedWebhookChannelId = ref("");
const savedWebhookChannels = ref<SavedWebhookChannel[]>([]);
const webhookDeliveries = ref<WebhookDeliveryDTO[]>([]);
const selectedWebhookDeliveryId = ref("");
const isAlertItemsExpanded = ref(false);
const isWebhookTemplateSettingsExpanded = ref(false);
const selectedWebhookTemplateKind = ref<WebhookTemplateKind>("general");
const isTestingWebhookChannel = ref(false);
const barkAdvancedDialogOpen = ref(false);
const barkGroupSettingsOpen = ref(false);
const barkExpertSettingsOpen = ref(false);
const deleteDialogOpen = ref(false);
const deletingWebhookChannel = ref<SavedWebhookChannel | null>(null);
const deletingWebhookChannelId = ref("");
const webhookDeliveryDetailOpen = ref(false);
const webhookDeliveryDetailTab = ref<"request" | "response">("request");
const webhookTestError = ref("");
const webhookConfigForm = ref<Record<string, string | boolean>>({
    name: "",
    enabled: true,
});

const settingsSections: SettingsSection[] = [
    { key: "webhooks", label: "网络钩子", icon: Webhook },
    { key: "security", label: "安全配置", icon: ShieldCheck },
];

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

const webhookAlertItemsField: WebhookConfigField = {
    key: "alertItems",
    label: "告警条目",
    kind: "alertItems",
};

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
        {
            key: "topicId",
            label: "Topic ID",
            kind: "text",
            placeholder: "可选，论坛话题 ID",
            configKey: "topic_id",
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
        {
            key: "username",
            label: "用户名",
            kind: "text",
            placeholder: "可选，覆盖机器人名称",
        },
        {
            key: "avatarUrl",
            label: "头像 URL",
            kind: "url",
            placeholder: "可选，覆盖机器人头像",
            configKey: "avatar_url",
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
        {
            key: "secret",
            label: "加签密钥 Secret",
            kind: "password",
            placeholder: "SEC...",
        },
        {
            key: "keyword",
            label: "关键词",
            kind: "text",
            placeholder: "可选，安全设置关键词",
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
        {
            key: "channel",
            label: "频道",
            kind: "text",
            placeholder: "可选，例如 #alerts",
        },
        {
            key: "username",
            label: "用户名",
            kind: "text",
            placeholder: "可选，覆盖机器人名称",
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
        {
            key: "secret",
            label: "签名密钥 Secret",
            kind: "password",
            placeholder: "可选，启用签名校验时填写",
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

const barkAdvancedConfigFields: WebhookConfigField[] = [
    {
        key: "group",
        label: "默认分组",
        kind: "text",
        placeholder: "例如 HexLM",
        configKey: "group",
    },
    {
        key: "subtitle",
        label: "副标题",
        kind: "text",
        placeholder: "可选，显示在标题下方",
    },
    {
        key: "sound",
        label: "提示音",
        kind: "text",
        placeholder: "例如 alarm、bell、minuet",
    },
    {
        key: "level",
        label: "通知等级",
        kind: "text",
        placeholder: "active / timeSensitive / passive / critical",
    },
    {
        key: "icon",
        label: "图标 URL",
        kind: "url",
        placeholder: "https://example.com/icon.png",
    },
    {
        key: "url",
        label: "跳转 URL",
        kind: "url",
        placeholder: "点击通知打开的地址",
    },
    {
        key: "copy",
        label: "复制内容",
        kind: "text",
        placeholder: "点击复制的内容",
    },
    { key: "badge", label: "角标", kind: "text", placeholder: "可选数字" },
    {
        key: "autoCopy",
        label: "自动复制",
        kind: "checkbox",
        configKey: "auto_copy",
    },
    {
        key: "isArchive",
        label: "保存到历史",
        kind: "checkbox",
        configKey: "is_archive",
    },
    {
        key: "groupMapSecurity",
        label: "核心安全分组",
        kind: "text",
        placeholder: "例如 HexLM Security",
        configKey: "group_map_security",
    },
    {
        key: "groupMapPayment",
        label: "资金链路分组",
        kind: "text",
        placeholder: "例如 HexLM Payment",
        configKey: "group_map_payment",
    },
    {
        key: "groupMapSystem",
        label: "系统运行分组",
        kind: "text",
        placeholder: "例如 HexLM Ops",
        configKey: "group_map_system",
    },
];

const barkAdvancedFieldByKey = (key: string) =>
    barkAdvancedConfigFields.find((field) => field.key === key)!;

const barkAlertGroupConfigFields = [
    barkAdvancedFieldByKey("groupMapSecurity"),
    barkAdvancedFieldByKey("groupMapPayment"),
    barkAdvancedFieldByKey("groupMapSystem"),
];

const barkExpertConfigFields = [
    barkAdvancedFieldByKey("subtitle"),
    barkAdvancedFieldByKey("copy"),
    barkAdvancedFieldByKey("badge"),
    barkAdvancedFieldByKey("autoCopy"),
    barkAdvancedFieldByKey("isArchive"),
];

const barkLevelOptions = [
    { value: "active", label: "普通", hint: "正常显示通知" },
    { value: "timeSensitive", label: "重要", hint: "更适合告警" },
    { value: "passive", label: "静默", hint: "减少打扰" },
    { value: "critical", label: "紧急", hint: "高优先级提醒" },
];

const barkSoundOptions = [
    { value: "", label: "系统默认" },
    { value: "alarm", label: "alarm" },
    { value: "anticipate", label: "anticipate" },
    { value: "bell", label: "bell" },
    { value: "birdsong", label: "birdsong" },
    { value: "bloom", label: "bloom" },
    { value: "calypso", label: "calypso" },
    { value: "chime", label: "chime" },
    { value: "choo", label: "choo" },
    { value: "descent", label: "descent" },
    { value: "electronic", label: "electronic" },
    { value: "fanfare", label: "fanfare" },
    { value: "glass", label: "glass" },
    { value: "gotosleep", label: "gotosleep" },
    { value: "healthnotification", label: "healthnotification" },
    { value: "horn", label: "horn" },
    { value: "jazz", label: "jazz" },
    { value: "ladders", label: "ladders" },
    { value: "magnetic", label: "magnetic" },
    { value: "minuet", label: "minuet" },
    { value: "moneyshot", label: "moneyshot" },
    { value: "multiwayinvitation", label: "multiwayinvitation" },
    { value: "newflash", label: "newflash" },
    { value: "news", label: "news" },
    { value: "noir", label: "noir" },
    { value: "paymentsuccessfull", label: "paymentsuccessfull" },
    { value: "ring", label: "ring" },
    { value: "sentinel", label: "sentinel" },
    { value: "shake", label: "shake" },
    { value: "silence", label: "silence" },
    { value: "spell", label: "spell" },
    { value: "suspense", label: "suspense" },
    { value: "swift", label: "swift" },
    { value: "swoosh", label: "swoosh" },
    { value: "telegraph", label: "telegraph" },
    { value: "tiptoes", label: "tiptoes" },
    { value: "typewriters", label: "typewriters" },
    { value: "update", label: "update" },
];
const defaultBarkNotificationLevel = "timeSensitive";

const selectedWebhookConfigFields = computed<WebhookConfigField[]>(() => [
    ...commonWebhookConfigFields,
    ...channelConfigFields[selectedWebhookChannel.value],
    webhookAlertItemsField,
]);
const selectedWebhookTemplateOption = computed(
    () =>
        webhookTemplateOptions.find(
            (option) => option.key === selectedWebhookTemplateKind.value,
        ) ?? webhookTemplateOptions[0],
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
    field.autocomplete ?? (field.kind === "password" ? "new-password" : "off");
const isSensitiveWebhookField = (field: WebhookConfigField) =>
    field.kind === "password";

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
const webhookConfigFieldsForProvider = (provider: WebhookChannelKey) => [
    ...channelConfigFields[provider],
    ...(provider === "bark" ? barkAdvancedConfigFields : []),
];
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
const applyBarkDefaultConfig = () => {
    if (!String(webhookConfigForm.value.level ?? "").trim()) {
        webhookConfigForm.value.level = defaultBarkNotificationLevel;
    }
};

const applyRecommendedBarkConfig = () => {
    webhookConfigForm.value.group = "HexLM";
    webhookConfigForm.value.level = defaultBarkNotificationLevel;
    webhookConfigForm.value.sound = "";
    webhookConfigForm.value.url = "";
    webhookConfigForm.value.subtitle = "";
    webhookConfigForm.value.icon = "";
    webhookConfigForm.value.copy = "";
    webhookConfigForm.value.badge = "";
    webhookConfigForm.value.autoCopy = "";
    webhookConfigForm.value.isArchive = "";
    webhookConfigForm.value.groupMapSecurity = "";
    webhookConfigForm.value.groupMapPayment = "";
    webhookConfigForm.value.groupMapSystem = "";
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
    webhookConfigFieldsForProvider(provider).forEach((field) => {
        webhookConfigForm.value[field.key] = "";
    });
    resetWebhookTemplateConfig();
    if (provider === "bark") {
        applyBarkDefaultConfig();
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
    };
};

const applyWebhookChannelToForm = (channel: SavedWebhookChannel) => {
    selectedSavedWebhookChannelId.value = channel.id;
    selectedWebhookChannel.value = channel.provider;
    selectedWebhookDeliveryId.value = "";
    webhookDeliveryDetailOpen.value = false;
    webhookTestError.value = "";
    webhookFieldErrors.value = {};
    webhookConfigForm.value = {
        name: channel.name,
        enabled: channel.enabled,
    };
    webhookConfigFieldsForProvider(channel.provider).forEach((field) => {
        webhookConfigForm.value[field.key] =
            channel.config[configFieldKey(field)] ?? "";
    });
    applyWebhookTemplateConfig(channel.config);
    if (channel.provider === "bark") {
        applyBarkDefaultConfig();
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
    webhookTestError.value = "";
    webhookFieldErrors.value = {};
    resetWebhookForm(provider);
};

const loadSavedWebhookChannels = async () => {
    try {
        const response = await api.get<SystemWebhookChannelListResponse>(
            "system/webhooks",
            {
                params: { page: 1, page_size: 100 },
            },
        );
        const channels = response.data.items
            .map(mapWebhookChannelDTO)
            .filter(
                (channel): channel is SavedWebhookChannel => channel !== null,
            );

        savedWebhookChannels.value = channels;
        const selected = channels[0];
        if (selected) {
            applyWebhookChannelToForm(selected);
        }
    } catch {
        savedWebhookChannels.value = [];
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
});

const saveDraftWebhookChannel = async () => {
    if (!validateWebhookConfigFields()) {
        toast.warning('请填写必填字段');
        return;
    }
    try {
        const payload = buildWebhookPayload();
        const response = selectedSavedWebhookChannelId.value
            ? await api.put<SystemWebhookChannelDTO>(
                  `system/webhooks/${selectedSavedWebhookChannelId.value}`,
                  payload,
              )
            : await api.post<SystemWebhookChannelDTO>(
                  "system/webhooks",
                  payload,
              );
        const savedChannel = mapWebhookChannelDTO(response.data);
        if (!savedChannel) return;

        savedWebhookChannels.value = [
            savedChannel,
            ...savedWebhookChannels.value.filter(
                (channel) => channel.id !== savedChannel.id,
            ),
        ];
        applyWebhookChannelToForm(savedChannel);
        toast.success(selectedSavedWebhookChannelId.value ? '渠道配置已更新' : '渠道配置已保存');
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
        webhookTestError.value = resolveWebhookTestError(error);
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
    const responseStatus = maybeResponse.response?.data?.status_code;
    const responseMessage =
        maybeResponse.response?.data?.error ||
        maybeResponse.response?.data?.message ||
        maybeResponse.message ||
        "";
    if (responseStatus === 404 || responseMessage.includes("status 404")) {
        return "外部渠道返回 404，请检查 Webhook 地址、Bot Token 或设备 Key。";
    }
    return (
        maybeResponse.response?.data?.error ||
        maybeResponse.response?.data?.message ||
        maybeResponse.message ||
        "测试失败，请检查渠道配置后重试"
    );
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
        selectedWebhookDeliveryId.value = "";
        webhookDeliveryDetailOpen.value = false;
        return;
    }

    try {
        const response = await api.get<SystemWebhookDeliveryListResponse>(
            "system/webhook-deliveries",
            {
                params: { page: 1, page_size: 20, channel_id: channelID },
            },
        );
        webhookDeliveries.value = response.data.items;
        if (
            options.selectFirst ||
            !selectedWebhookDeliveryId.value ||
            !response.data.items.some(
                (item) => item.delivery_id === selectedWebhookDeliveryId.value,
            )
        ) {
            selectedWebhookDeliveryId.value =
                response.data.items[0]?.delivery_id || "";
        }
    } catch {
        webhookDeliveries.value = [];
        selectedWebhookDeliveryId.value = "";
        webhookDeliveryDetailOpen.value = false;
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

const tabsWidth = ref(0);
let tabsResizeObserver: ResizeObserver | null = null;

const settingsCardWidthStyle = computed<Record<string, string>>(() => ({
    "--system-settings-nav-width":
        tabsWidth.value > 0
            ? `${Math.ceil(tabsWidth.value * 0.75)}px`
            : "8.25rem",
    "--system-settings-inner-width":
        tabsWidth.value > 0
            ? `${Math.ceil(tabsWidth.value * 0.5)}px`
            : "5.5rem",
}));

const syncTabsWidth = () => {
    const tabsList = document.querySelector<HTMLElement>(
        "[data-page-tabs-list]",
    );
    if (!tabsList) return;

    tabsWidth.value = tabsList.getBoundingClientRect().width;
    if (typeof ResizeObserver === "undefined") return;

    tabsResizeObserver?.disconnect();
    tabsResizeObserver = new ResizeObserver(([entry]) => {
        if (!entry) return;

        tabsWidth.value = entry.contentRect.width;
    });
    tabsResizeObserver.observe(tabsList);
};

onMounted(() => {
    nextTick(syncTabsWidth);
    void loadSavedWebhookChannels();
    void loadWebhookDeliveries();
});

onBeforeUnmount(() => {
    tabsResizeObserver?.disconnect();
    tabsResizeObserver = null;
});
</script>

<template>
    <div
        class="flex flex-1 overflow-y-auto p-4"
        data-testid="system-webhooks-page"
    >
        <div
            class="flex flex-1 flex-col items-stretch gap-4 xl:flex-row"
            :style="settingsCardWidthStyle"
        >
            <aside
                class="flex w-full shrink-0 xl:w-[var(--system-settings-nav-width,11rem)]"
                data-testid="system-settings-card"
            >
                <div
                    class="flex flex-1 flex-col rounded-lg border border-border/70 bg-card text-card-foreground shadow-sm"
                >
                    <div class="space-y-1 p-2">
                        <button
                            v-for="section in settingsSections"
                            :key="section.key"
                            type="button"
                            :data-testid="`system-settings-item-${section.key}`"
                            :aria-pressed="activeSection === section.key"
                            :class="
                                cn(
                                    'flex h-9 w-full items-center justify-center gap-2 rounded-md px-2.5 text-center text-sm font-medium transition-colors',
                                    activeSection === section.key
                                        ? 'bg-primary/10 text-primary'
                                        : 'text-muted-foreground hover:bg-muted/60 hover:text-foreground',
                                )
                            "
                            @click="activeSection = section.key"
                        >
                            <component
                                :is="section.icon"
                                class="h-4 w-4 shrink-0"
                            />
                            <span class="truncate">{{ section.label }}</span>
                        </button>
                    </div>
                </div>
            </aside>
            <section
                class="flex min-w-0 flex-1 rounded-lg border border-border/70 bg-card p-2 text-card-foreground shadow-sm"
                data-testid="system-settings-content-card"
            >
                <div class="flex h-full w-full flex-col gap-3 2xl:flex-row">
                    <div
                        class="flex w-full shrink-0 flex-col 2xl:h-full 2xl:w-[var(--system-settings-inner-width,5.5rem)]"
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
                                <Select
                                    :model-value="selectedWebhookChannel"
                                    @update:model-value="
                                        startNewWebhookChannel(
                                            $event as WebhookChannelKey,
                                        )
                                    "
                                >
                                    <SelectTrigger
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
                                v-if="savedWebhookChannels.length === 0"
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
                                        <DropdownMenuTrigger as-child>
                                            <Button
                                                type="button"
                                                variant="ghost"
                                                size="icon"
                                                class="h-6 w-6 shrink-0 text-muted-foreground hover:text-foreground"
                                                :data-testid="`webhook-saved-channel-actions-${channel.id}`"
                                                @click.stop.prevent
                                            >
                                                <MoreHorizontal
                                                    class="h-3.5 w-3.5"
                                                />
                                            </Button>
                                        </DropdownMenuTrigger>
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
                                        :class="
                                            cn(
                                                'min-w-0 space-y-1.5',
                                                field.kind === 'alertItems' || field.key === 'barkUrl'
                                                    ? 'xl:col-span-2'
                                                    : '',
                                            )
                                        "
                                    >
                                        <div
                                            v-if="field.kind === 'switch'"
                                            class="space-y-1.5"
                                        >
                                            <div
                                                class="flex items-center justify-between gap-3"
                                            >
                                                <div
                                                    v-if="
                                                        selectedWebhookChannel ===
                                                        'bark'
                                                    "
                                                    class="min-w-0 flex-1 space-y-1.5"
                                                >
                                                    <Label
                                                        aria-hidden="true"
                                                        class="invisible text-xs text-muted-foreground"
                                                    >
                                                        更多配置
                                                    </Label>
                                                    <Button
                                                        type="button"
                                                        variant="outline"
                                                        size="sm"
                                                        class="h-8 w-full justify-center border-input bg-card/50 px-3 text-xs text-muted-foreground shadow-none hover:bg-background/70 hover:text-foreground"
                                                        data-testid="webhook-bark-advanced-button"
                                                        @click="
                                                            barkAdvancedDialogOpen = true
                                                        "
                                                    >
                                                        更多配置
                                                    </Button>
                                                </div>
                                                <div
                                                    class="min-w-0 flex-1 space-y-1.5"
                                                >
                                                    <Label
                                                        aria-hidden="true"
                                                        class="invisible text-xs text-muted-foreground"
                                                    >
                                                        {{ field.label }}
                                                    </Label>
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
                                            </div>
                                        </div>
                                        <div
                                            v-else-if="
                                                field.kind === 'alertItems'
                                            "
                                            class="space-y-2"
                                        >
                                            <button
                                                type="button"
                                                class="flex h-8 w-full items-center justify-between rounded-md border border-border/60 bg-card/50 px-3 text-xs font-medium text-muted-foreground transition-colors hover:bg-background/70 hover:text-foreground"
                                                :aria-expanded="
                                                    isAlertItemsExpanded
                                                "
                                                :aria-controls="
                                                    webhookFieldDomId(
                                                        fieldIndex,
                                                    )
                                                "
                                                data-testid="webhook-alert-items-toggle"
                                                @click="
                                                    isAlertItemsExpanded =
                                                        !isAlertItemsExpanded
                                                "
                                            >
                                                <span>{{ field.label }}</span>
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
                                            <div
                                                v-if="isAlertItemsExpanded"
                                                :id="
                                                    webhookFieldDomId(
                                                        fieldIndex,
                                                    )
                                                "
                                                class="grid gap-2 rounded-md border border-border/60 bg-card/50 p-2 lg:grid-cols-3"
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
                                                            v-model="
                                                                selectedWebhookAlertKeys
                                                            "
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
                                        </div>
                                        <template v-else>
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
                                                    webhookFieldErrors[field.key]
                                                        ? 'border-destructive'
                                                        : ''
                                                "
                                                :type="
                                                    field.kind === 'password'
                                                        ? 'password'
                                                        : field.kind === 'url'
                                                          ? 'url'
                                                          : 'text'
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
                                                :placeholder="field.placeholder"
                                                :data-testid="`webhook-config-field-${field.key}`"
                                                @update:model-value="
                                                    webhookConfigForm[
                                                        field.key
                                                    ] = String($event);
                                                    clearWebhookFieldError(field.key)
                                                "
                                            />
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
                                                <div
                                                    class="flex min-w-0 flex-1 items-center gap-2"
                                                >
                                                    <select
                                                        id="webhook-template-kind"
                                                        v-model="
                                                            selectedWebhookTemplateKind
                                                        "
                                                        class="h-8 w-full min-w-0 rounded-md border border-input bg-background/70 px-3 text-xs text-foreground shadow-sm outline-none transition-colors focus-visible:ring-1 focus-visible:ring-ring"
                                                        data-testid="webhook-template-kind-select"
                                                    >
                                                        <option
                                                            v-for="option in webhookTemplateOptions"
                                                            :key="option.key"
                                                            :value="option.key"
                                                        >
                                                            {{ option.label }}
                                                        </option>
                                                    </select>
                                                    <Button
                                                        type="button"
                                                        variant="outline"
                                                        size="icon"
                                                        class="h-8 w-8 shrink-0"
                                                        title="缺省模版"
                                                        aria-label="缺省模版"
                                                        data-testid="webhook-template-default-button"
                                                        @click="
                                                            applyDefaultWebhookTemplate
                                                        "
                                                    >
                                                        <RotateCcw
                                                            class="h-3.5 w-3.5"
                                                        />
                                                    </Button>
                                                </div>
                                            </div>
                                            <textarea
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
                                </div>
                                <div
                                    class="mt-3 flex shrink-0 justify-end gap-2"
                                >
                                    <Button
                                        type="button"
                                        variant="outline"
                                        size="sm"
                                        class="h-8 px-3 text-xs"
                                        :disabled="
                                            !selectedSavedWebhookChannelId ||
                                            isTestingWebhookChannel
                                        "
                                        data-testid="webhook-config-test-button"
                                        @click="testSelectedWebhookChannel"
                                    >
                                        {{
                                            isTestingWebhookChannel
                                                ? "测试中"
                                                : "测试"
                                        }}
                                    </Button>
                                    <Button
                                        type="button"
                                        size="sm"
                                        class="h-8 px-3 text-xs"
                                        data-testid="webhook-config-save-button"
                                        @click="saveDraftWebhookChannel"
                                    >
                                        保存
                                    </Button>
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
                                <Button
                                    type="button"
                                    variant="ghost"
                                    size="icon"
                                    tooltip="清空日志"
                                    class="h-6 w-6"
                                    :disabled="
                                        !selectedSavedWebhookChannelId ||
                                        webhookDeliveries.length === 0
                                    "
                                    data-testid="webhook-log-clear-button"
                                    @click="clearSelectedWebhookDeliveries"
                                >
                                    <Trash2 class="h-3.5 w-3.5" />
                                </Button>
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
                                    v-if="webhookDeliveries.length === 0"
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
                                                >{{ delivery.event_type }}</span
                                            >
                                            <span
                                                class="shrink-0 rounded bg-muted px-1 py-0.5 text-[10px]"
                                            >
                                                {{ delivery.status }}
                                            </span>
                                        </div>
                                        <div
                                            class="mt-1 flex items-center justify-between gap-2 text-[10px] opacity-75"
                                        >
                                            <span class="truncate">{{
                                                delivery.created_at ||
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
        <Dialog
            :open="barkAdvancedDialogOpen"
            @update:open="barkAdvancedDialogOpen = $event"
        >
            <DialogContent
                class="max-w-2xl"
                data-testid="webhook-bark-advanced-dialog"
            >
                <DialogHeader>
                    <DialogTitle>Bark 通知设置</DialogTitle>
                    <DialogDescription>
                        先设置常用通知效果；高级参数保持默认也可以正常使用。
                    </DialogDescription>
                </DialogHeader>
                <div class="max-h-[66vh] space-y-3 overflow-y-auto pr-1">
                    <div
                        class="rounded-md border border-primary/20 bg-primary/5 px-3 py-2"
                    >
                        <div class="text-xs font-medium text-foreground">
                            推荐配置已启用
                        </div>
                        <div
                            class="mt-1 text-[11px] leading-4 text-muted-foreground"
                        >
                            常用项够用时，只需要设置分组、等级、提示音和点击跳转。
                        </div>
                    </div>

                    <section
                        class="space-y-3 rounded-md border border-border/60 bg-background/60 p-3"
                    >
                        <div>
                            <div class="text-sm font-semibold text-foreground">
                                常用设置
                            </div>
                            <div
                                class="mt-1 text-[11px] leading-4 text-muted-foreground"
                            >
                                手机上最容易感知的通知效果，建议优先设置这里。
                            </div>
                        </div>
                        <div class="grid gap-3 md:grid-cols-2">
                            <div class="min-w-0 space-y-1.5">
                                <Label
                                    for="webhook-bark-advanced-icon"
                                    class="text-xs text-muted-foreground"
                                >
                                    通知图标
                                </Label>
                                <Input
                                    :model-value="
                                        String(webhookConfigForm.icon ?? '')
                                    "
                                    id="webhook-bark-advanced-icon"
                                    name="hexlm-bark-advanced-icon"
                                    class="h-8 min-w-0 bg-card/50 pl-3.5 text-xs"
                                    type="url"
                                    autocomplete="off"
                                    placeholder="https://example.com/icon.png"
                                    data-testid="webhook-bark-advanced-field-icon"
                                    @update:model-value="
                                        webhookConfigForm.icon = String($event)
                                    "
                                />
                            </div>

                            <div class="grid min-w-0 gap-3 md:grid-cols-2">
                                <div class="min-w-0 space-y-1.5">
                                    <Label
                                        for="webhook-bark-advanced-level"
                                        class="text-xs text-muted-foreground"
                                    >
                                        通知等级
                                    </Label>
                                    <select
                                        id="webhook-bark-advanced-level"
                                        class="h-8 w-full min-w-0 rounded-md border border-input bg-card/50 px-3 text-xs text-foreground shadow-sm outline-none transition-colors focus-visible:ring-1 focus-visible:ring-ring"
                                        :value="
                                            String(
                                                webhookConfigForm.level ??
                                                    'timeSensitive',
                                            )
                                        "
                                        data-testid="webhook-bark-advanced-field-level"
                                        @change="
                                            webhookConfigForm.level = (
                                                $event.target as HTMLSelectElement
                                            ).value
                                        "
                                    >
                                        <option
                                            v-for="option in barkLevelOptions"
                                            :key="option.value"
                                            :value="option.value"
                                        >
                                            {{ option.label }}
                                        </option>
                                    </select>
                                </div>
                                <div class="min-w-0 space-y-1.5">
                                    <Label
                                        for="webhook-bark-advanced-sound"
                                        class="text-xs text-muted-foreground"
                                    >
                                        提示音
                                    </Label>
                                    <select
                                        id="webhook-bark-advanced-sound"
                                        class="h-8 w-full min-w-0 rounded-md border border-input bg-card/50 px-3 text-xs text-foreground shadow-sm outline-none transition-colors focus-visible:ring-1 focus-visible:ring-ring"
                                        :value="
                                            String(
                                                webhookConfigForm.sound ?? '',
                                            )
                                        "
                                        data-testid="webhook-bark-advanced-field-sound"
                                        @change="
                                            webhookConfigForm.sound = (
                                                $event.target as HTMLSelectElement
                                            ).value
                                        "
                                    >
                                        <option
                                            v-for="option in barkSoundOptions"
                                            :key="option.label"
                                            :value="option.value"
                                        >
                                            {{ option.label }}
                                        </option>
                                    </select>
                                </div>
                            </div>

                            <div class="min-w-0 space-y-1.5">
                                <Label
                                    for="webhook-bark-advanced-url"
                                    class="text-xs text-muted-foreground"
                                >
                                    链接跳转
                                </Label>
                                <Input
                                    :model-value="
                                        String(webhookConfigForm.url ?? '')
                                    "
                                    id="webhook-bark-advanced-url"
                                    name="hexlm-bark-advanced-url"
                                    class="h-8 min-w-0 bg-card/50 pl-3.5 text-xs"
                                    type="url"
                                    autocomplete="off"
                                    placeholder="https://..."
                                    data-testid="webhook-bark-advanced-field-url"
                                    @update:model-value="
                                        webhookConfigForm.url = String($event)
                                    "
                                />
                            </div>

                            <div class="min-w-0 space-y-1.5">
                                <Label
                                    for="webhook-bark-advanced-group"
                                    class="text-xs text-muted-foreground"
                                >
                                    通知分组
                                </Label>
                                <Input
                                    :model-value="
                                        String(webhookConfigForm.group ?? '')
                                    "
                                    id="webhook-bark-advanced-group"
                                    name="hexlm-bark-advanced-group"
                                    class="h-8 min-w-0 bg-card/50 pl-3.5 text-xs"
                                    autocomplete="off"
                                    placeholder="例如 HexLM、订单告警"
                                    data-testid="webhook-bark-advanced-field-group"
                                    @update:model-value="
                                        webhookConfigForm.group = String($event)
                                    "
                                />
                            </div>
                        </div>
                    </section>

                    <section
                        class="rounded-md border border-border/60 bg-background/60"
                    >
                        <button
                            type="button"
                            class="flex h-10 w-full items-center justify-between px-3 text-left text-xs font-medium text-foreground"
                            :aria-expanded="barkGroupSettingsOpen"
                            data-testid="webhook-bark-group-settings-toggle"
                            @click="
                                barkGroupSettingsOpen = !barkGroupSettingsOpen
                            "
                        >
                            <span>类型分组</span>
                            <ChevronDown
                                :class="
                                    cn(
                                        'h-3.5 w-3.5 text-muted-foreground transition-transform',
                                        barkGroupSettingsOpen
                                            ? 'rotate-180'
                                            : '',
                                    )
                                "
                            />
                        </button>
                        <div
                            v-if="barkGroupSettingsOpen"
                            class="grid gap-3 border-t border-border/60 p-3 md:grid-cols-3"
                            data-testid="webhook-bark-group-settings"
                        >
                            <div
                                class="md:col-span-3 text-[11px] leading-4 text-muted-foreground"
                            >
                                不填写时，安全、支付、系统告警都会使用上面的通知分组。
                            </div>
                            <div
                                v-for="(
                                    field, fieldIndex
                                ) in barkAlertGroupConfigFields"
                                :key="field.key"
                                class="min-w-0 space-y-1.5"
                            >
                                <Label
                                    :for="`webhook-bark-group-${fieldIndex}`"
                                    class="text-xs text-muted-foreground"
                                >
                                    {{ field.label }}
                                </Label>
                                <Input
                                    :model-value="
                                        String(
                                            webhookConfigForm[field.key] ?? '',
                                        )
                                    "
                                    :id="`webhook-bark-group-${fieldIndex}`"
                                    :name="`hexlm-bark-group-${fieldIndex}`"
                                    class="h-8 min-w-0 bg-card/50 pl-3.5 text-xs"
                                    autocomplete="off"
                                    :placeholder="field.placeholder"
                                    :data-testid="`webhook-bark-advanced-field-${field.key}`"
                                    @update:model-value="
                                        webhookConfigForm[field.key] =
                                            String($event)
                                    "
                                />
                            </div>
                        </div>
                    </section>

                    <section
                        class="rounded-md border border-border/60 bg-background/60"
                    >
                        <button
                            type="button"
                            class="flex h-10 w-full items-center justify-between px-3 text-left text-xs font-medium text-foreground"
                            :aria-expanded="barkExpertSettingsOpen"
                            data-testid="webhook-bark-expert-settings-toggle"
                            @click="
                                barkExpertSettingsOpen = !barkExpertSettingsOpen
                            "
                        >
                            <span>高级选项</span>
                            <ChevronDown
                                :class="
                                    cn(
                                        'h-3.5 w-3.5 text-muted-foreground transition-transform',
                                        barkExpertSettingsOpen
                                            ? 'rotate-180'
                                            : '',
                                    )
                                "
                            />
                        </button>
                        <div
                            v-if="barkExpertSettingsOpen"
                            class="grid gap-3 border-t border-border/60 p-3 md:grid-cols-2"
                            data-testid="webhook-bark-expert-settings"
                        >
                            <div
                                v-for="(
                                    field, fieldIndex
                                ) in barkExpertConfigFields"
                                :key="field.key"
                                class="min-w-0 space-y-1.5"
                            >
                                <template v-if="field.kind === 'checkbox'">
                                    <Label
                                        class="text-xs text-muted-foreground"
                                    >
                                        {{ field.label }}
                                    </Label>
                                    <label
                                        class="flex h-8 items-center gap-2 rounded-md border border-input bg-card/50 px-3 text-xs text-muted-foreground"
                                    >
                                        <input
                                            type="checkbox"
                                            class="h-3.5 w-3.5 rounded border-border accent-primary"
                                            :checked="
                                                isTruthyConfigValue(
                                                    webhookConfigForm[
                                                        field.key
                                                    ],
                                                )
                                            "
                                            :data-testid="`webhook-bark-advanced-field-${field.key}`"
                                            @change="
                                                webhookConfigForm[field.key] = (
                                                    $event.target as HTMLInputElement
                                                ).checked
                                            "
                                        />
                                        <span>{{
                                            field.placeholder || "启用"
                                        }}</span>
                                    </label>
                                </template>
                                <template v-else>
                                    <Label
                                        :for="`webhook-bark-expert-${fieldIndex}`"
                                        class="text-xs text-muted-foreground"
                                    >
                                        {{ field.label }}
                                    </Label>
                                    <Input
                                        :model-value="
                                            String(
                                                webhookConfigForm[field.key] ??
                                                    '',
                                            )
                                        "
                                        :id="`webhook-bark-expert-${fieldIndex}`"
                                        :name="`hexlm-bark-expert-${fieldIndex}`"
                                        class="h-8 min-w-0 bg-card/50 pl-3.5 text-xs"
                                        :type="
                                            field.kind === 'url'
                                                ? 'url'
                                                : 'text'
                                        "
                                        autocomplete="off"
                                        :placeholder="field.placeholder"
                                        :data-testid="`webhook-bark-advanced-field-${field.key}`"
                                        @update:model-value="
                                            webhookConfigForm[field.key] =
                                                String($event)
                                        "
                                    />
                                </template>
                            </div>
                        </div>
                    </section>
                </div>
                <DialogFooter>
                    <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        class="h-8 px-3 text-xs"
                        data-testid="webhook-bark-recommended-button"
                        @click="applyRecommendedBarkConfig"
                    >
                        缺省
                    </Button>
                    <Button
                        type="button"
                        size="sm"
                        class="h-8 px-3 text-xs"
                        data-testid="webhook-bark-advanced-confirm-button"
                        @click="barkAdvancedDialogOpen = false"
                    >
                        确认
                    </Button>
                </DialogFooter>
            </DialogContent>
        </Dialog>
        <Dialog
            :open="webhookDeliveryDetailOpen"
            @update:open="webhookDeliveryDetailOpen = $event"
        >
            <DialogContent
                class="max-w-2xl"
                data-testid="webhook-delivery-detail-dialog"
            >
                <DialogHeader>
                    <DialogTitle>{{
                        selectedWebhookDelivery?.event_type || "钩子日志详情"
                    }}</DialogTitle>
                    <DialogDescription>
                        查看本次钩子投递的请求摘要、发送时间、响应状态和响应内容。
                    </DialogDescription>
                </DialogHeader>
                <div v-if="selectedWebhookDelivery" class="space-y-3">
                    <div class="grid grid-cols-2 gap-2 md:grid-cols-4">
                        <div
                            class="flex h-8 items-center justify-between gap-2 rounded-md border border-border/60 bg-muted/30 px-2.5"
                        >
                            <span class="text-[10px] text-muted-foreground"
                                >状态</span
                            >
                            <span class="text-xs font-medium">{{
                                selectedWebhookDelivery.status
                            }}</span>
                        </div>
                        <div
                            class="flex h-8 items-center justify-between gap-2 rounded-md border border-border/60 bg-muted/30 px-2.5"
                        >
                            <span class="text-[10px] text-muted-foreground"
                                >响应</span
                            >
                            <span class="text-xs font-medium">{{
                                selectedWebhookDelivery.response_status || 0
                            }}</span>
                        </div>
                        <div
                            class="flex h-8 items-center justify-between gap-2 rounded-md border border-border/60 bg-muted/30 px-2.5"
                        >
                            <span class="text-[10px] text-muted-foreground"
                                >尝试</span
                            >
                            <span class="text-xs font-medium"
                                >{{ selectedWebhookDelivery.attempts }}次</span
                            >
                        </div>
                        <div
                            class="flex h-8 items-center justify-between gap-2 rounded-md border border-border/60 bg-muted/30 px-2.5"
                        >
                            <span class="text-[10px] text-muted-foreground"
                                >等级</span
                            >
                            <span class="text-xs font-medium">{{
                                selectedWebhookDelivery.level
                            }}</span>
                        </div>
                    </div>
                    <div
                        class="rounded-md border border-border/60 bg-muted/30 px-2.5 py-2 text-xs"
                    >
                        <span class="text-muted-foreground">发送时间</span>
                        <span class="ml-2">{{
                            selectedWebhookDelivery.created_at || "未知"
                        }}</span>
                    </div>
                    <div
                        class="grid h-8 grid-cols-2 rounded-md border border-primary/20 bg-primary/5 p-0.5"
                    >
                        <button
                            type="button"
                            :class="
                                cn(
                                    'rounded text-[11px] font-medium leading-6 transition-colors',
                                    webhookDeliveryDetailTab === 'request'
                                        ? 'bg-primary text-primary-foreground shadow-sm'
                                        : 'text-muted-foreground hover:bg-primary/10 hover:text-primary',
                                )
                            "
                            data-testid="webhook-delivery-detail-request-tab"
                            @click="webhookDeliveryDetailTab = 'request'"
                        >
                            请求
                        </button>
                        <button
                            type="button"
                            :class="
                                cn(
                                    'rounded text-[11px] font-medium leading-6 transition-colors',
                                    webhookDeliveryDetailTab === 'response'
                                        ? 'bg-primary text-primary-foreground shadow-sm'
                                        : 'text-muted-foreground hover:bg-primary/10 hover:text-primary',
                                )
                            "
                            data-testid="webhook-delivery-detail-response-tab"
                            @click="webhookDeliveryDetailTab = 'response'"
                        >
                            响应
                        </button>
                    </div>
                    <div
                        v-if="webhookDeliveryDetailTab === 'request'"
                        class="space-y-2"
                    >
                        <Label class="text-xs text-muted-foreground"
                            >请求摘要</Label
                        >
                        <pre
                            class="max-h-56 overflow-auto whitespace-pre-wrap break-all rounded-lg bg-zinc-950 p-3 text-xs text-zinc-100"
                        ><code>{{ selectedWebhookDelivery.request_summary || '无请求摘要' }}</code></pre>
                        <div
                            class="rounded-md border border-border/60 bg-muted/30 px-2.5 py-2 text-xs"
                        >
                            <span class="text-muted-foreground">渠道 ID</span>
                            <span class="ml-2 font-mono">{{
                                selectedWebhookDelivery.channel_id
                            }}</span>
                        </div>
                    </div>
                    <div v-else class="space-y-2">
                        <Label class="text-xs text-muted-foreground"
                            >响应内容</Label
                        >
                        <pre
                            class="max-h-72 overflow-auto whitespace-pre-wrap break-all rounded-lg bg-zinc-950 p-3 text-xs text-zinc-100"
                        ><code>{{ selectedWebhookDelivery.response_body_excerpt || selectedWebhookDelivery.error_message || '无响应内容' }}</code></pre>
                    </div>
                </div>
            </DialogContent>
        </Dialog>
        <Dialog :open="deleteDialogOpen" @update:open="updateDeleteDialogOpen">
            <DialogContent class="max-w-md" data-testid="webhook-delete-dialog">
                <DialogHeader>
                    <DialogTitle>确认删除网络钩子渠道</DialogTitle>
                    <DialogDescription>
                        删除后该渠道将不再接收告警投递，相关配置会立即失效。
                    </DialogDescription>
                </DialogHeader>
                <div
                    class="rounded-md border border-destructive/25 bg-destructive/10 px-3 py-2 text-sm"
                >
                    <div class="text-xs font-medium text-muted-foreground">
                        即将删除
                    </div>
                    <div class="mt-1 truncate font-semibold text-foreground">
                        {{ deletingWebhookChannel?.name || "未命名渠道" }}
                    </div>
                </div>
                <DialogFooter>
                    <Button
                        variant="outline"
                        class="h-9"
                        :disabled="deletingWebhookChannelId !== ''"
                        data-testid="webhook-delete-cancel-button"
                        @click="closeDeleteSavedWebhookChannelDialog"
                    >
                        取消
                    </Button>
                    <Button
                        variant="destructive"
                        class="h-9"
                        :disabled="deletingWebhookChannelId !== ''"
                        data-testid="webhook-delete-confirm-button"
                        @click="confirmDeleteSavedWebhookChannel"
                    >
                        <Loader2
                            v-if="deletingWebhookChannelId !== ''"
                            class="mr-2 h-4 w-4 animate-spin"
                        />
                        删除
                    </Button>
                </DialogFooter>
            </DialogContent>
        </Dialog>
    </div>
</template>
