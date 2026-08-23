/******************************************************************************
 *  File: frontend/src/composables/useLongPressSort.ts
 *  Description: Frontend module for useLongPressSort, exporting UseLongPressSortOptions, useLongPressSort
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

import { onUnmounted } from 'vue';

export interface UseLongPressSortOptions {
    /** 触发延迟，单位 ms，默认 600 */
    delay?: number;
    /** 允许的移动距离阈值（像素），超过即取消，默认 10 */
    distanceThreshold?: number;
    /** 长按成功触发时的回调 */
    onTrigger: () => void;
}

type PointerLike = MouseEvent | TouchEvent;

/**
 * 长按进入排序模式的通用手势处理。
 *
 * Why: 原先各视图复制的 `setTimeout(500)` 实现在触控下滑动/浏览器打断时
 * 不会取消计时器，导致卡片误触进入排序模式。
 */
export function useLongPressSort(options: UseLongPressSortOptions) {
    const delay = options.delay ?? 600;
    const threshold = options.distanceThreshold ?? 10;
    let timer: ReturnType<typeof setTimeout> | null = null;
    let startX = 0;
    let startY = 0;

    const cancel = () => {
        if (timer !== null) {
            clearTimeout(timer);
            timer = null;
        }
    };

    const pointOf = (e: PointerLike) => {
        if ('touches' in e) {
            const t = e.touches[0] ?? e.changedTouches[0];
            return { x: t?.clientX ?? 0, y: t?.clientY ?? 0 };
        }
        return { x: e.clientX, y: e.clientY };
    };

    const start = (e: PointerLike) => {
        cancel();
        const { x, y } = pointOf(e);
        startX = x;
        startY = y;
        timer = setTimeout(() => {
            timer = null;
            options.onTrigger();
        }, delay);
    };

    const move = (e: PointerLike) => {
        if (timer === null) return;
        const { x, y } = pointOf(e);
        const dx = x - startX;
        const dy = y - startY;
        if (dx * dx + dy * dy > threshold * threshold) cancel();
    };

    onUnmounted(cancel);

    return {
        handlers: {
            mousedown: start,
            mouseup: cancel,
            mouseleave: cancel,
            mousemove: move,
            touchstart: start,
            touchend: cancel,
            touchcancel: cancel,
            touchmove: move,
            pointercancel: cancel,
        } as Record<string, (e: PointerLike) => void>,
        cancel,
    };
}
