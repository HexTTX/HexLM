/******************************************************************************
 *  File: frontend/src/views/profile/alert/WebhookBarkAdvancedDialog.vue
 *  Description: Vue component WebhookBarkAdvancedDialog for WebhookBarkAdvancedDialog, with script setup and template
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-03
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

<script setup lang="ts">
import { ref, toRef } from "vue";
import { cn } from "@/lib/utils";
import {
    Dialog,
    DialogContent,
    DialogFooter,
} from "@/components/ui/dialog";
import DialogHeaderRow from "@/components/DialogHeaderRow.vue";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Button } from "@/components/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger } from "@/components/ui/select";
import { ChevronDown, SlidersHorizontal } from "lucide-vue-next";

const props = defineProps<{
    open: boolean;
    config: Record<string, string | boolean>;
}>();

const emit = defineEmits<{
    (e: "update:open", value: boolean): void;
}>();

const config = toRef(props, "config");

const barkGroupSettingsOpen = ref(false);
const barkExpertSettingsOpen = ref(false);

const barkAdvancedConfigFields: {
    key: string;
    label: string;
    kind: "text" | "password" | "url" | "switch" | "alertItems" | "checkbox";
    placeholder?: string;
    configKey?: string;
}[] = [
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

const isTruthyConfigValue = (value: string | boolean | undefined) =>
    value === true || value === "true" || value === "1";

const applyRecommendedBarkConfig = () => {
    config.value.group = "HexLM";
    config.value.level = defaultBarkNotificationLevel;
    config.value.sound = "";
    config.value.url = "";
    config.value.subtitle = "";
    config.value.icon = "";
    config.value.copy = "";
    config.value.badge = "";
    config.value.autoCopy = "";
    config.value.isArchive = "";
    config.value.groupMapSecurity = "";
    config.value.groupMapPayment = "";
    config.value.groupMapSystem = "";
};
</script>

<template>
    <Dialog
        :open="open"
        @update:open="emit('update:open', $event)"
    >
        <DialogContent
            :show-close="false"
            class="max-w-2xl"
            data-testid="webhook-bark-advanced-dialog"
        >
            <DialogHeaderRow
                test-id="webhook-bark-advanced"
                :icon="SlidersHorizontal"
                title="Bark 通知设置"
                description="先设置常用通知效果；高级参数保持默认也可以正常使用"
                class="pr-1"
            />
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
                                class="block text-xs text-muted-foreground"
                            >
                                通知图标
                            </Label>
                            <Input
                                :model-value="String(config.icon ?? '')"
                                id="webhook-bark-advanced-icon"
                                name="hexlm-bark-advanced-icon"
                                class="h-9 min-w-0 bg-card/50 pl-3.5 text-xs sm:h-8"
                                type="url"
                                autocomplete="off"
                                placeholder="https://example.com/icon.png"
                                data-testid="webhook-bark-advanced-field-icon"
                                @update:model-value="
                                    config.icon = String($event)
                                "
                            />
                        </div>

                        <div class="grid min-w-0 gap-3 md:grid-cols-2">
                            <div class="min-w-0 space-y-1.5">
                                <Label
                                    id="webhook-bark-advanced-level-label"
                                    for="webhook-bark-advanced-level"
                                    class="hidden text-xs text-muted-foreground md:block"
                                >
                                    通知等级
                                </Label>
                                <select
                                    id="webhook-bark-advanced-level"
                                    class="hidden h-8 w-full min-w-0 rounded-md border border-input bg-card/50 px-3 text-xs text-foreground shadow-sm outline-none transition-colors focus-visible:ring-1 focus-visible:ring-ring md:block"
                                    :value="String(config.level ?? 'timeSensitive')"
                                    data-testid="webhook-bark-advanced-field-level"
                                    @change="
                                        config.level = ($event.target as HTMLSelectElement).value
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
                                <Select
                                    id="webhook-bark-advanced-level-mobile"
                                    :model-value="String(config.level ?? 'timeSensitive')"
                                    @update:model-value="config.level = String($event)"
                                >
                                    <Label
                                        id="webhook-bark-advanced-level-mobile-label"
                                        for="webhook-bark-advanced-level-mobile"
                                        class="text-xs text-muted-foreground md:hidden"
                                    >
                                        通知等级
                                    </Label>
                                    <SelectTrigger
                                        aria-labelledby="webhook-bark-advanced-level-mobile-label"
                                        class="h-9 min-w-0 bg-card/50 px-3 text-xs sm:h-8 sm:py-0 md:hidden"
                                        data-testid="webhook-bark-advanced-field-level-mobile"
                                    >
                                        <span class="truncate">
                                            {{
                                                barkLevelOptions.find(
                                                    (option) =>
                                                        option.value ===
                                                        String(config.level ?? 'timeSensitive'),
                                                )?.label
                                            }}
                                        </span>
                                    </SelectTrigger>
                                    <SelectContent class="md:hidden">
                                        <SelectItem
                                            v-for="option in barkLevelOptions"
                                            :key="option.value"
                                            :value="option.value"
                                            class="text-xs"
                                        >
                                            {{ option.label }}
                                        </SelectItem>
                                    </SelectContent>
                                </Select>
                            </div>
                            <div class="min-w-0 space-y-1.5">
                                <Label
                                    id="webhook-bark-advanced-sound-label"
                                    for="webhook-bark-advanced-sound"
                                    class="hidden text-xs text-muted-foreground md:block"
                                >
                                    提示音
                                </Label>
                                <select
                                    id="webhook-bark-advanced-sound"
                                    class="hidden h-8 w-full min-w-0 rounded-md border border-input bg-card/50 px-3 text-xs text-foreground shadow-sm outline-none transition-colors focus-visible:ring-1 focus-visible:ring-ring md:block"
                                    :value="String(config.sound ?? '')"
                                    data-testid="webhook-bark-advanced-field-sound"
                                    @change="
                                        config.sound = ($event.target as HTMLSelectElement).value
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
                                <Select
                                    id="webhook-bark-advanced-sound-mobile"
                                    :model-value="String(config.sound ?? '')"
                                    @update:model-value="config.sound = String($event)"
                                >
                                    <Label
                                        id="webhook-bark-advanced-sound-mobile-label"
                                        for="webhook-bark-advanced-sound-mobile"
                                        class="text-xs text-muted-foreground md:hidden"
                                    >
                                        提示音
                                    </Label>
                                    <SelectTrigger
                                        aria-labelledby="webhook-bark-advanced-sound-mobile-label"
                                        class="h-9 min-w-0 bg-card/50 px-3 text-xs sm:h-8 sm:py-0 md:hidden"
                                        data-testid="webhook-bark-advanced-field-sound-mobile"
                                    >
                                        <span class="truncate">
                                            {{
                                                barkSoundOptions.find(
                                                    (option) =>
                                                        option.value ===
                                                        String(config.sound ?? ''),
                                                )?.label
                                            }}
                                        </span>
                                    </SelectTrigger>
                                    <SelectContent class="md:hidden">
                                        <SelectItem
                                            v-for="option in barkSoundOptions"
                                            :key="option.label"
                                            :value="option.value"
                                            class="text-xs"
                                        >
                                            {{ option.label }}
                                        </SelectItem>
                                    </SelectContent>
                                </Select>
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
                                :model-value="String(config.url ?? '')"
                                id="webhook-bark-advanced-url"
                                name="hexlm-bark-advanced-url"
                                class="h-9 min-w-0 bg-card/50 pl-3.5 text-xs sm:h-8"
                                type="url"
                                autocomplete="off"
                                placeholder="https://..."
                                data-testid="webhook-bark-advanced-field-url"
                                @update:model-value="
                                    config.url = String($event)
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
                                :model-value="String(config.group ?? '')"
                                id="webhook-bark-advanced-group"
                                name="hexlm-bark-advanced-group"
                                class="h-9 min-w-0 bg-card/50 pl-3.5 text-xs sm:h-8"
                                autocomplete="off"
                                placeholder="例如 HexLM、订单告警"
                                data-testid="webhook-bark-advanced-field-group"
                                @update:model-value="
                                    config.group = String($event)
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
                    <Transition name="collapse-panel-fade">
                    <div
                        v-if="barkGroupSettingsOpen"
                        class="collapse-panel-transition collapse-panel-fade grid gap-3 border-t border-border/60 p-3 md:grid-cols-3"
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
                                :model-value="String(config[field.key] ?? '')"
                                :id="`webhook-bark-group-${fieldIndex}`"
                                :name="`hexlm-bark-group-${fieldIndex}`"
                                class="h-9 min-w-0 bg-card/50 pl-3.5 text-xs sm:h-8"
                                autocomplete="off"
                                :placeholder="field.placeholder"
                                :data-testid="`webhook-bark-advanced-field-${field.key}`"
                                @update:model-value="
                                    config[field.key] = String($event)
                                "
                            />
                        </div>
                    </div>
                    </Transition>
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
                    <Transition name="collapse-panel-fade">
                    <div
                        v-if="barkExpertSettingsOpen"
                        class="collapse-panel-transition collapse-panel-fade grid gap-3 border-t border-border/60 p-3 md:grid-cols-2"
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
                                <p
                                    class="text-xs text-muted-foreground"
                                >
                                    {{ field.label }}
                                </p>
                                <label
                                    :for="`webhook-bark-expert-${fieldIndex}`"
                                    class="flex h-9 items-center gap-2 rounded-md border border-input bg-card/50 px-3 text-xs text-muted-foreground sm:h-8"
                                >
                                    <input
                                        :id="`webhook-bark-expert-${fieldIndex}`"
                                        type="checkbox"
                                        class="h-3.5 w-3.5 rounded border-border accent-primary"
                                        :checked="
                                            isTruthyConfigValue(
                                                config[field.key],
                                            )
                                        "
                                        :data-testid="`webhook-bark-advanced-field-${field.key}`"
                                        @change="
                                            config[field.key] = ($event.target as HTMLInputElement).checked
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
                                    :model-value="String(config[field.key] ?? '')"
                                    :id="`webhook-bark-expert-${fieldIndex}`"
                                    :name="`hexlm-bark-expert-${fieldIndex}`"
                                    class="h-9 min-w-0 bg-card/50 pl-3.5 text-xs sm:h-8"
                                    :type="field.kind === 'url' ? 'url' : 'text'"
                                    autocomplete="off"
                                    :placeholder="field.placeholder"
                                    :data-testid="`webhook-bark-advanced-field-${field.key}`"
                                    @update:model-value="
                                        config[field.key] = String($event)
                                    "
                                />
                            </template>
                        </div>
                    </div>
                    </Transition>
                </section>
            </div>
            <DialogFooter>
                <Button
                    type="button"
                    variant="outline"
                    class="sm:h-8 sm:px-3 sm:py-0"
                    data-testid="webhook-bark-recommended-button"
                    @click="applyRecommendedBarkConfig"
                >
                    缺省
                </Button>
                <Button
                    type="button"
                    class="sm:h-8 sm:px-3 sm:py-0"
                    data-testid="webhook-bark-advanced-confirm-button"
                    @click="emit('update:open', false)"
                >
                    确认
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
