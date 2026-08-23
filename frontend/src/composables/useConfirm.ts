/******************************************************************************
 *  File: frontend/src/composables/useConfirm.ts
 *  Description: Frontend module for useConfirm, exporting ConfirmOptions, useConfirm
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

export interface ConfirmOptions {
    title: string
    message: string
    confirmText?: string
    cancelText?: string
    type?: 'danger' | 'warning' | 'info'
}

const isOpen = ref(false)
const options = ref<ConfirmOptions>({ title: '', message: '' })
let resolvePromise: ((value: boolean) => void) | null = null

export function useConfirm() {
    const confirm = (opts: ConfirmOptions): Promise<boolean> => {
        options.value = {
            confirmText: '确定',
            cancelText: '取消',
            type: 'info',
            ...opts
        }
        isOpen.value = true
        return new Promise((resolve) => {
            resolvePromise = resolve
        })
    }

    const handleConfirm = () => {
        isOpen.value = false
        resolvePromise?.(true)
        resolvePromise = null
    }

    const handleCancel = () => {
        isOpen.value = false
        resolvePromise?.(false)
        resolvePromise = null
    }

    return { isOpen, options, confirm, handleConfirm, handleCancel }
}
