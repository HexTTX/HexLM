import { expect, type Locator } from '@playwright/test'

// Layout checks for form dialogs that use DialogHeaderRow (src/components/DialogHeaderRow.vue).

type Box = { top: number; bottom: number; left: number; right: number; height: number; width: number }

async function box(locator: Locator): Promise<Box> {
  return locator.evaluate(element => {
    const r = element.getBoundingClientRect()
    return { top: r.top, bottom: r.bottom, left: r.left, right: r.right, height: r.height, width: r.width }
  })
}

const center = (b: Box) => b.top + b.height / 2

// The dialog zooms and slides in; measure only after its open animation has finished. A hover
// transition that the pointer cancels rejects its promise, but a cancelled transition has stopped
// too, so it counts as settled.
export async function waitForDialogSettled(dialog: Locator) {
  await expect(dialog).toBeVisible()
  await dialog.evaluate(element => Promise.all(element.getAnimations({ subtree: true }).map(animation => animation.finished.catch(() => undefined))))
}

// Title, description and close button share one center line; the description ends 10px before the
// close icon; the close button's right edge lines up with the body content's right edge.
export async function expectHeaderRow(dialog: Locator, testId: string, options: { bodyEdge?: Locator; phone?: boolean } = {}) {
  const title = dialog.getByTestId(`${testId}-title`)
  const description = dialog.getByTestId(`${testId}-description`)
  const close = dialog.getByTestId(`${testId}-close`)

  await waitForDialogSettled(dialog)
  await expect(title).toBeVisible()
  await expect(close).toBeVisible()
  const titleBox = await box(title)
  const closeBox = await box(close)
  const metrics: Record<string, number> = {}

  metrics.titleToCloseCenter = Math.abs(center(titleBox) - center(closeBox))
  expect(metrics.titleToCloseCenter).toBeLessThanOrEqual(1)
  if (options.bodyEdge) {
    metrics.closeToBodyRight = Math.abs(closeBox.right - (await box(options.bodyEdge)).right)
    expect(metrics.closeToBodyRight).toBeLessThanOrEqual(1)
  }

  if (!options.phone) {
    await expect(description).toBeVisible()
    const descriptionBox = await box(description)
    metrics.titleToDescriptionCenter = Math.abs(center(titleBox) - center(descriptionBox))
    expect(metrics.titleToDescriptionCenter).toBeLessThanOrEqual(1)
    // One line of text-xs, clear of the title.
    expect(descriptionBox.height).toBeLessThanOrEqual(17)
    expect(descriptionBox.left - titleBox.right).toBeGreaterThanOrEqual(15.5)
    metrics.descriptionToIcon = (await box(close.locator('svg'))).left - descriptionBox.right
    expect(Math.abs(metrics.descriptionToIcon - 10)).toBeLessThanOrEqual(0.5)
  }
  return metrics
}

// Controls in one row share their top edge and height.
export async function expectControlRow(controls: Locator[], height: number) {
  const boxes = await Promise.all(controls.map(box))
  for (const b of boxes) {
    expect(Math.abs(b.height - height)).toBeLessThanOrEqual(0.5)
    expect(Math.abs(b.top - boxes[0].top)).toBeLessThanOrEqual(0.5)
  }
  return boxes.map(b => ({ top: b.top, height: b.height }))
}

// Every horizontal line of the body (its top and bottom border and any divider between its children)
// has 8px of space above and below it: from the header to the first line, between each line and the
// content next to it, and from the last line to the footer buttons.
export async function expectDividerGaps(header: Locator, body: Locator, footer: Locator) {
  const [headerBox, footerBox] = await Promise.all([box(header), box(footer)])
  const gaps = await body.evaluate((element, [headerBottom, footerTop]) => {
    const px = (value: string) => parseFloat(value) || 0
    const children = Array.from(element.children).filter(child => {
      const r = child.getBoundingClientRect()
      return r.height > 0 && getComputedStyle(child).display !== 'none'
    })
    const contents = children.map(child => {
      const r = child.getBoundingClientRect()
      const style = getComputedStyle(child)
      return {
        top: r.top + px(style.borderTopWidth) + px(style.paddingTop),
        bottom: r.bottom - px(style.borderBottomWidth) - px(style.paddingBottom),
      }
    })
    const bodyBox = element.getBoundingClientRect()
    const bodyStyle = getComputedStyle(element)
    const lines: Array<[number, number]> = []
    if (px(bodyStyle.borderTopWidth) > 0) lines.push([bodyBox.top, bodyBox.top + px(bodyStyle.borderTopWidth)])
    children.forEach(child => {
      const width = px(getComputedStyle(child).borderTopWidth)
      const top = child.getBoundingClientRect().top
      if (width > 0 && top > bodyBox.top + 1) lines.push([top, top + width])
    })
    if (px(bodyStyle.borderBottomWidth) > 0) lines.push([bodyBox.bottom - px(bodyStyle.borderBottomWidth), bodyBox.bottom])
    const above = [headerBottom, ...contents.map(c => c.bottom)]
    const below = [footerTop, ...contents.map(c => c.top)]
    return lines.flatMap(([lineTop, lineBottom]) => [
      lineTop - Math.max(...above.filter(y => y <= lineTop + 0.5)),
      Math.min(...below.filter(y => y >= lineBottom - 0.5)) - lineBottom,
    ])
  }, [headerBox.bottom, footerBox.top] as const)
  expect(gaps.length).toBeGreaterThan(0)
  for (const gap of gaps) expect(Math.abs(gap - 8)).toBeLessThanOrEqual(0.5)
  return gaps
}

// No visible text inside the dialog wraps onto a second line.
export async function expectNoWrappedText(dialog: Locator) {
  const wrapped = await dialog.evaluate(root => {
    const found: string[] = []
    const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT)
    for (let node = walker.nextNode(); node; node = walker.nextNode()) {
      const text = node.textContent?.trim()
      if (!text) continue
      const parent = node.parentElement
      if (!parent || parent.closest('.sr-only, textarea, [aria-hidden="true"]')) continue
      const range = document.createRange()
      range.selectNodeContents(node)
      const rects = Array.from(range.getClientRects()).filter(r => r.width > 0 && r.height > 0)
      if (rects.length === 0) continue
      // Glyphs from different fonts on one line differ by a pixel or two; a new line moves a full line height.
      const centers = rects.map(r => r.top + r.height / 2).sort((a, b) => a - b)
      if (centers[centers.length - 1] - centers[0] > 6) found.push(text)
    }
    return found
  })
  expect(wrapped).toEqual([])
}
