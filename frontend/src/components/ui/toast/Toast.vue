/******************************************************************************
 *  File: frontend/src/components/ui/toast/Toast.vue
 *  Description: Vue component Toast for Toast, with script setup and template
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
import { useToast } from '@/composables/useToast'
import { Info, CheckCircle, AlertTriangle, XCircle, Ban, PauseCircle, Trash2, Clock, MinusCircle } from 'lucide-vue-next'
import { cn } from '@/lib/utils'

const { toasts, remove } = useToast()

const icons = {
    info: Info,
    success: CheckCircle,
    enabled: CheckCircle,
    warning: AlertTriangle,
    error: XCircle,
    disabled: Ban,
    paused: PauseCircle,
    expired: Clock,
    deleted: Trash2,
    processing: Clock,
    rejected: MinusCircle,
    red: Info,
    blue: Info,
    gray: Info
}
const styles: Record<string, string> = {
    info: 'bg-popover/95 border-blue-500/30 text-popover-foreground',
    success: 'bg-popover/95 border-green-500/30 text-popover-foreground',
    enabled: 'bg-popover/95 border-green-500/30 text-popover-foreground',
    warning: 'bg-popover/95 border-amber-500/30 text-popover-foreground',
    error: 'bg-popover/95 border-red-500/30 text-popover-foreground',
    disabled: 'bg-popover/95 border-red-500/30 text-popover-foreground',
    paused: 'bg-popover/95 border-amber-500/30 text-popover-foreground',
    expired: 'bg-popover/95 border-amber-500/30 text-popover-foreground',
    deleted: 'bg-popover/95 border-red-500/30 text-popover-foreground',
    processing: 'bg-popover/95 border-blue-500/30 text-popover-foreground',
    rejected: 'bg-popover/95 border-red-500/30 text-popover-foreground',
    red: 'bg-popover/95 border-red-500/30 text-popover-foreground',
    blue: 'bg-popover/95 border-blue-500/30 text-popover-foreground',
    gray: 'bg-popover/95 border-slate-400/30 text-popover-foreground'
}
const iconStyles: Record<string, string> = {
    info: 'text-blue-500',
    success: 'text-green-500',
    enabled: 'text-green-500',
    warning: 'text-amber-500',
    error: 'text-red-500',
    disabled: 'text-red-500',
    paused: 'text-amber-500',
    expired: 'text-amber-500',
    deleted: 'text-red-500',
    processing: 'text-blue-500',
    rejected: 'text-red-500',
    red: 'text-red-500',
    blue: 'text-blue-500',
    gray: 'text-slate-400'
}
const iconContainers: Record<string, string> = {
    info: 'bg-blue-500/10',
    success: 'bg-green-500/10',
    enabled: 'bg-green-500/10',
    warning: 'bg-amber-500/10',
    error: 'bg-red-500/10',
    disabled: 'bg-red-500/10',
    paused: 'bg-amber-500/10',
    expired: 'bg-amber-500/10',
    deleted: 'bg-red-500/10',
    processing: 'bg-blue-500/10',
    rejected: 'bg-red-500/10',
    red: 'bg-red-500/10',
    blue: 'bg-blue-500/10',
    gray: 'bg-slate-500/10'
}
</script>

<template>
    <Teleport to="body">
        <div class="fixed top-4 left-1/2 -translate-x-1/2 z-toast flex flex-col items-center gap-2 pointer-events-none">
            <TransitionGroup name="toast">
                <div v-for="toast in toasts" :key="toast.id"
                    :class="cn('pointer-events-auto flex max-w-[min(90vw,28rem)] items-center gap-2.5 px-3 py-2 rounded-lg border shadow-lg backdrop-blur-md text-sm font-medium', styles[toast.type])"
                    @click="remove(toast.id)">
                    <span :class="cn('flex h-6 w-6 shrink-0 items-center justify-center rounded-md', iconContainers[toast.type])">
                        <component :is="icons[toast.type]" :class="cn('w-4 h-4', iconStyles[toast.type])" />
                    </span>
                    <span class="min-w-0 break-words leading-5">{{ toast.message }}</span>
                </div>
            </TransitionGroup>
        </div>
    </Teleport>
</template>

<style scoped>
.toast-enter-active { animation: toast-in 0.25s ease-out; }
.toast-leave-active { animation: toast-out 0.2s ease-in forwards; }
@keyframes toast-in { from { opacity: 0; transform: translateY(-12px) scale(0.95); } to { opacity: 1; transform: translateY(0) scale(1); } }
@keyframes toast-out { from { opacity: 1; transform: translateY(0) scale(1); } to { opacity: 0; transform: translateY(-8px) scale(0.95); } }
</style>
