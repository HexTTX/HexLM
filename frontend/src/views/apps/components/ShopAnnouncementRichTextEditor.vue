<script setup lang="ts">
import { nextTick, onMounted, ref, watch } from 'vue'
import { TooltipButton } from '@/components/ui/button'
import { Separator } from '@/components/ui/separator'
import { Bold, Eraser, Italic, Link, List, ListOrdered, Strikethrough, Underline } from 'lucide-vue-next'
import { sanitizeShopAnnouncementHTML } from '@/utils/shopAnnouncementHtml'

interface Props {
  modelValue: string
  disabled?: boolean
}

const props = withDefaults(defineProps<Props>(), { disabled: false })
const emit = defineEmits<{ (event: 'update:modelValue', value: string): void }>()
const editor = ref<HTMLElement | null>(null)
const isFocused = ref(false)

const syncEditor = async (value: string) => {
  if (isFocused.value || !editor.value) return
  editor.value.innerHTML = sanitizeShopAnnouncementHTML(value)
  await nextTick()
}

const emitValue = () => {
  if (!editor.value) return
  emit('update:modelValue', sanitizeShopAnnouncementHTML(editor.value.innerHTML))
}

const runCommand = (command: string, value?: string) => {
  if (props.disabled) return
  editor.value?.focus()
  document.execCommand(command, false, value)
  emitValue()
}

const addLink = () => {
  if (props.disabled) return
  const href = window.prompt('请输入 http(s) 链接')?.trim()
  if (!href) return
  try {
    const url = new URL(href)
    if ((url.protocol !== 'http:' && url.protocol !== 'https:') || !url.hostname) return
  } catch {
    return
  }
  runCommand('createLink', href)
}

const handlePaste = (event: ClipboardEvent) => {
  if (props.disabled) return
  event.preventDefault()
  const html = event.clipboardData?.getData('text/html')
  const text = event.clipboardData?.getData('text/plain') ?? ''
  const value = html ? sanitizeShopAnnouncementHTML(html) : text
    .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
    .replace(/\r\n|\r|\n/g, '<br>')
  document.execCommand('insertHTML', false, value)
  emitValue()
}

watch(() => props.modelValue, value => { void syncEditor(value) }, { immediate: true })
onMounted(() => { void syncEditor(props.modelValue) })
</script>

<template>
  <div data-testid="shop-announcement-rich-editor" class="overflow-hidden rounded-lg border border-border/60 bg-background/60">
    <div class="flex flex-wrap items-center gap-1 border-b border-border/50 bg-muted/20 p-1" role="toolbar" aria-label="公告正文格式工具">
      <TooltipButton label="加粗" size="icon-sm" variant="ghost" :disabled="disabled" @mousedown.prevent @click="runCommand('bold')"><Bold class="h-4 w-4" /></TooltipButton>
      <TooltipButton label="斜体" size="icon-sm" variant="ghost" :disabled="disabled" @mousedown.prevent @click="runCommand('italic')"><Italic class="h-4 w-4" /></TooltipButton>
      <TooltipButton label="下划线" size="icon-sm" variant="ghost" :disabled="disabled" @mousedown.prevent @click="runCommand('underline')"><Underline class="h-4 w-4" /></TooltipButton>
      <TooltipButton label="删除线" size="icon-sm" variant="ghost" :disabled="disabled" @mousedown.prevent @click="runCommand('strikeThrough')"><Strikethrough class="h-4 w-4" /></TooltipButton>
      <Separator orientation="vertical" class="mx-1 h-5" />
      <TooltipButton label="项目符号" size="icon-sm" variant="ghost" :disabled="disabled" @mousedown.prevent @click="runCommand('insertUnorderedList')"><List class="h-4 w-4" /></TooltipButton>
      <TooltipButton label="编号列表" size="icon-sm" variant="ghost" :disabled="disabled" @mousedown.prevent @click="runCommand('insertOrderedList')"><ListOrdered class="h-4 w-4" /></TooltipButton>
      <TooltipButton label="插入链接" size="icon-sm" variant="ghost" :disabled="disabled" @mousedown.prevent @click="addLink"><Link class="h-4 w-4" /></TooltipButton>
      <TooltipButton label="清除格式" size="icon-sm" variant="ghost" :disabled="disabled" @mousedown.prevent @click="runCommand('removeFormat')"><Eraser class="h-4 w-4" /></TooltipButton>
    </div>
    <div
      ref="editor"
      role="textbox"
      aria-multiline="true"
      aria-label="公告正文"
      data-testid="shop-announcement-rich-editor-input"
      class="custom-scrollbar min-h-[150px] max-h-[280px] overflow-y-auto px-3 py-2.5 text-sm leading-6 outline-none empty:before:text-muted-foreground empty:before:content-[attr(data-placeholder)]"
      data-placeholder="输入公告正文，可使用粗体、列表和安全链接…"
      :contenteditable="!disabled"
      @focus="isFocused = true"
      @blur="isFocused = false; emitValue()"
      @input="emitValue"
      @paste="handlePaste"
    />
  </div>
</template>
