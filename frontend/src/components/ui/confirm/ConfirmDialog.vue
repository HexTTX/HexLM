<script setup lang="ts">
import { useConfirm } from '@/composables/useConfirm'
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogDescription, DialogFooter } from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { AlertTriangle, Info, AlertCircle } from 'lucide-vue-next'
import { cn } from '@/lib/utils'

const { isOpen, options, handleConfirm, handleCancel } = useConfirm()

const icons = { danger: AlertCircle, warning: AlertTriangle, info: Info }
const colors = {
    danger: 'text-red-500 bg-red-500/10',
    warning: 'text-yellow-500 bg-yellow-500/10',
    info: 'text-primary bg-primary/10'
}
</script>

<template>
    <Dialog :open="isOpen" @update:open="v => !v && handleCancel()">
        <DialogContent class="max-w-sm">
            <DialogHeader>
                <DialogTitle class="flex items-center text-base">
                    <div :class="cn('p-2 rounded-lg mr-3', colors[options.type || 'info'])">
                        <component :is="icons[options.type || 'info']" class="w-5 h-5" />
                    </div>
                    {{ options.title }}
                </DialogTitle>
                <DialogDescription class="pt-2 text-sm text-muted-foreground">
                    {{ options.message }}
                </DialogDescription>
            </DialogHeader>
            <DialogFooter class="gap-2 sm:gap-0">
                <Button variant="outline" size="sm" @click="handleCancel" class="h-9">
                    {{ options.cancelText }}
                </Button>
                <Button
                    :variant="options.type === 'danger' ? 'destructive' : 'default'"
                    size="sm"
                    @click="handleConfirm"
                    class="h-9">
                    {{ options.confirmText }}
                </Button>
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
