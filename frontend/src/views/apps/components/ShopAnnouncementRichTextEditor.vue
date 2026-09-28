/******************************************************************************
 *  File: frontend/src/views/apps/components/ShopAnnouncementRichTextEditor.vue
 *  Description: Vue component ShopAnnouncementRichTextEditor for ShopAnnouncementRichTextEditor, with script setup and template
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-20
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

<script setup lang="ts">
import { nextTick, onMounted, ref, watch } from 'vue'
import { Button, TooltipButton } from '@/components/ui/button'
import { Dialog, DialogContent } from '@/components/ui/dialog'
import DialogHeaderRow from '@/components/DialogHeaderRow.vue'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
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
const linkDialogOpen = ref(false)
const linkUrl = ref('')
const linkText = ref('')
const selectedLinkText = ref('')
const linkError = ref('')
let linkSelection: Range | null = null

const syncEditor = async (value: string) => {
  if (isFocused.value || !editor.value) return
  const normalized = sanitizeShopAnnouncementHTML(value)
  editor.value.innerHTML = normalized
  if (normalized !== value) emit('update:modelValue', normalized)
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

const saveLinkSelection = () => {
  const selection = window.getSelection()
  if (!selection?.rangeCount || !editor.value) {
    linkSelection = null
    return
  }

  const range = selection.getRangeAt(0)
  linkSelection = editor.value.contains(range.commonAncestorContainer) ? range.cloneRange() : null
  selectedLinkText.value = linkSelection ? range.toString() : ''
  linkText.value = selectedLinkText.value
}

const openLinkDialog = () => {
  if (props.disabled) return
  saveLinkSelection()
  linkUrl.value = ''
  linkError.value = ''
  linkDialogOpen.value = true
  void nextTick(() => document.getElementById('shop-announcement-link-url')?.focus())
}

const closeLinkDialog = () => {
  linkDialogOpen.value = false
  linkUrl.value = ''
  linkText.value = ''
  selectedLinkText.value = ''
  linkError.value = ''
  linkSelection = null
}

const insertLink = () => {
  const href = linkUrl.value.trim()
  const text = linkText.value.trim() || selectedLinkText.value.trim() || href
  if (!linkSelection) {
    linkError.value = '请在公告正文中定位链接插入位置'
    return
  }
  if (!href) {
    linkError.value = '请输入链接地址'
    return
  }
  try {
    const url = new URL(href)
    if ((url.protocol !== 'http:' && url.protocol !== 'https:') || !url.hostname) {
      linkError.value = '请输入有效的 http(s) 链接'
      return
    }
  } catch {
    linkError.value = '请输入有效的 http(s) 链接'
    return
  }

  editor.value?.focus()
  const selection = window.getSelection()
  selection?.removeAllRanges()
  selection?.addRange(linkSelection)
  const anchor = document.createElement('a')
  anchor.href = href
  anchor.target = '_blank'
  anchor.rel = 'noopener noreferrer'
  anchor.textContent = text
  linkSelection.deleteContents()
  linkSelection.insertNode(anchor)
  const cursor = document.createRange()
  cursor.setStartAfter(anchor)
  cursor.collapse(true)
  selection?.removeAllRanges()
  selection?.addRange(cursor)
  emitValue()
  closeLinkDialog()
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

watch(() => props.modelValue, value => {
  if (!linkDialogOpen.value) void syncEditor(value)
}, { immediate: true })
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
      <TooltipButton label="插入链接" size="icon-sm" variant="ghost" :disabled="disabled" @mousedown.prevent @click="openLinkDialog"><Link class="h-4 w-4" /></TooltipButton>
      <TooltipButton label="清除格式" size="icon-sm" variant="ghost" :disabled="disabled" @mousedown.prevent @click="runCommand('removeFormat')"><Eraser class="h-4 w-4" /></TooltipButton>
      <div class="ml-auto flex items-center">
        <slot name="toolbar-end" />
      </div>
    </div>
    <div
      ref="editor"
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

  <Dialog :open="linkDialogOpen" @update:open="open => { if (!open) closeLinkDialog() }">
    <DialogContent :show-close="false" class="max-w-sm" data-testid="shop-announcement-link-dialog">
      <DialogHeaderRow test-id="shop-announcement-link" :icon="Link" title="插入链接" description="为选中的公告正文添加链接" />
      <form class="space-y-2" @submit.prevent="insertLink">
        <Label for="shop-announcement-link-url">链接地址</Label>
        <Input
          id="shop-announcement-link-url"
          v-model="linkUrl"
          data-testid="shop-announcement-link-url-input"
          type="url"
          inputmode="url"
          autocomplete="url"
          maxlength="500"
          placeholder="https://example.com"
          class="sm:h-8"
          :aria-invalid="Boolean(linkError)"
          @input="linkError = ''"
        />
        <p v-if="linkError" class="text-xs text-destructive">{{ linkError }}</p>
        <div class="flex items-center gap-2 pt-2">
          <Label for="shop-announcement-link-text" class="sr-only">链接文本</Label>
          <div class="relative min-w-0 flex-1">
            <Input
              id="shop-announcement-link-text"
              v-model="linkText"
              data-testid="shop-announcement-link-text-input"
              class="pr-10 sm:h-8"
              maxlength="200"
              placeholder="链接文本"
              :aria-invalid="Boolean(linkError)"
              @input="linkError = ''"
            />
            <span class="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 text-xs text-muted-foreground">可选</span>
          </div>
          <Button type="button" variant="outline" class="sm:h-8 sm:px-3 sm:py-0" @click="closeLinkDialog">取消</Button>
          <Button type="submit" class="sm:h-8 sm:px-3 sm:py-0">插入</Button>
        </div>
      </form>
    </DialogContent>
  </Dialog>
</template>
