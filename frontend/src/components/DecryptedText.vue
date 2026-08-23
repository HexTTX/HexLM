/******************************************************************************
 *  File: frontend/src/components/DecryptedText.vue
 *  Description: Vue component DecryptedText for DecryptedText, with script setup and template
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

<template>
    <span class="decrypted-text">{{ displayText }}</span>
</template>

<script setup lang="ts">
import { ref, watch, onMounted, onUnmounted } from 'vue';

interface Props {
    text: string;
    encrypted?: boolean;
    duration?: number; // 解密动画持续时间（毫秒）
    charset?: string; // 随机字符集
}

const props = withDefaults(defineProps<Props>(), {
    encrypted: true,
    duration: 2000,
    charset: 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789!@#$%^&*'
});

const displayText = ref('');
let animationFrame: number | null = null;
let startTime: number | null = null;

// 生成随机字符
const getRandomChar = () => {
    return props.charset[Math.floor(Math.random() * props.charset.length)];
};

// 生成随机文本
const generateRandomText = (length: number) => {
    return Array.from({ length }, () => getRandomChar()).join('');
};

// 解密动画
const decrypt = () => {
    if (!props.text) {
        displayText.value = '';
        return;
    }

    const textLength = props.text.length;
    displayText.value = generateRandomText(textLength);
    startTime = Date.now();

    const animate = () => {
        if (!startTime) return;

        const elapsed = Date.now() - startTime;
        const progress = Math.min(elapsed / props.duration, 1);

        // 计算当前应该解密到第几个字符
        const revealedCount = Math.floor(progress * textLength);

        // 构建显示文本：前面是真实字符，后面是随机字符
        let result = '';
        for (let i = 0; i < textLength; i++) {
            if (i < revealedCount) {
                result += props.text[i];
            } else {
                // 为还未解密的字符随机生成字符（每帧都变化）
                result += getRandomChar();
            }
        }

        displayText.value = result;

        // 如果动画未完成，继续下一帧
        if (progress < 1) {
            animationFrame = requestAnimationFrame(animate);
        } else {
            displayText.value = props.text;
        }
    };

    animationFrame = requestAnimationFrame(animate);
};

// 加密动画（反向）
const encrypt = () => {
    if (!props.text) {
        displayText.value = '';
        return;
    }

    const textLength = props.text.length;
    startTime = Date.now();

    const animate = () => {
        if (!startTime) return;

        const elapsed = Date.now() - startTime;
        const progress = Math.min(elapsed / props.duration, 1);

        // 计算当前还剩多少字符是真实的
        const revealedCount = Math.floor((1 - progress) * textLength);

        // 构建显示文本：前面是真实字符，后面是随机字符
        let result = '';
        for (let i = 0; i < textLength; i++) {
            if (i < revealedCount) {
                result += props.text[i];
            } else {
                result += getRandomChar();
            }
        }

        displayText.value = result;

        // 如果动画未完成，继续下一帧
        if (progress < 1) {
            animationFrame = requestAnimationFrame(animate);
        } else {
            displayText.value = generateRandomText(textLength);
        }
    };

    animationFrame = requestAnimationFrame(animate);
};

// 停止动画
const stopAnimation = () => {
    if (animationFrame !== null) {
        cancelAnimationFrame(animationFrame);
        animationFrame = null;
    }
    startTime = null;
};

// 监听 encrypted 状态变化
watch(() => props.encrypted, (newVal) => {
    stopAnimation();
    if (newVal) {
        encrypt();
    } else {
        decrypt();
    }
}, { immediate: true });

// 监听文本变化
watch(() => props.text, () => {
    stopAnimation();
    if (props.encrypted) {
        displayText.value = generateRandomText(props.text.length);
    } else {
        decrypt();
    }
});

onMounted(() => {
    if (!props.encrypted) {
        decrypt();
    } else {
        displayText.value = generateRandomText(props.text.length);
    }
});

onUnmounted(() => {
    stopAnimation();
});
</script>

<style scoped>
.decrypted-text {
    display: inline-block;
    font-variant-ligatures: none;
    font-feature-settings: "liga" 0;
}
</style>
