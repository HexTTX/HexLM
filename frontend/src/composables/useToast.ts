/******************************************************************************
 *  File: frontend/src/composables/useToast.ts
 *  Description: Frontend module for useToast, exporting ToastType, Toast, useToast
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

import { ref } from 'vue'

export type ToastType =
    | 'info'
    | 'success'
    | 'enabled'
    | 'warning'
    | 'error'
    | 'disabled'
    | 'paused'
    | 'expired'
    | 'deleted'
    | 'processing'
    | 'rejected'
    | 'red'
    | 'blue'
    | 'gray'

export interface Toast {
    id: number
    message: string
    type: ToastType
    duration: number
}

const toasts = ref<Toast[]>([])
let id = 0

export function useToast() {
    const show = (message: string, type: ToastType = 'info', duration = 2500) => {
        const toast: Toast = { id: ++id, message, type, duration }
        toasts.value.push(toast)
        setTimeout(() => remove(toast.id), duration)
    }

    const remove = (toastId: number) => {
        const idx = toasts.value.findIndex(t => t.id === toastId)
        if (idx > -1) toasts.value.splice(idx, 1)
    }

    const info = (message: string, duration?: number) => show(message, 'info', duration)
    const success = (message: string, duration?: number) => show(message, 'success', duration)
    const enabled = (message: string, duration?: number) => show(message, 'enabled', duration)
    const warning = (message: string, duration?: number) => show(message, 'warning', duration)
    const error = (message: string, duration?: number) => show(message, 'error', duration)
    const disabled = (message: string, duration?: number) => show(message, 'disabled', duration)
    const paused = (message: string, duration?: number) => show(message, 'paused', duration)
    const expired = (message: string, duration?: number) => show(message, 'expired', duration)
    const deleted = (message: string, duration?: number) => show(message, 'deleted', duration)
    const processing = (message: string, duration?: number) => show(message, 'processing', duration)
    const rejected = (message: string, duration?: number) => show(message, 'rejected', duration)
    const blue = (message: string, duration?: number) => show(message, 'blue', duration)
    const gray = (message: string, duration?: number) => show(message, 'gray', duration)

    return {
        toasts,
        show,
        remove,
        info,
        success,
        enabled,
        warning,
        error,
        disabled,
        paused,
        expired,
        deleted,
        processing,
        rejected,
        blue,
        gray
    }
}
