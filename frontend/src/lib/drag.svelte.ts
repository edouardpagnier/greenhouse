import type { TopicView } from './api'
import { planner } from './planner.svelte'

/** How far the pointer moves before a press becomes a drag. */
const THRESHOLD = 6

/** The topic being dragged, and the place under the pointer. */
class Drag {
  topic = $state.raw<TopicView>()
  x = $state(0)
  y = $state(0)
  over = $state('')
}
export const drag = new Drag()

const dropAt = (x: number, y: number) =>
  document.elementFromPoint(x, y)?.closest<HTMLElement>('[data-drop]')?.dataset.drop ?? ''

/**
 * Makes an element move its topic to the [data-drop] it is released on. Pointer
 * events rather than HTML drag and drop, which web views handle unevenly.
 */
export function draggable(node: HTMLElement, topic: TopicView) {
  let stop: (() => void) | undefined

  function down(e: PointerEvent) {
    if (e.button !== 0 || stop) return
    const { clientX: x0, clientY: y0, pointerId } = e
    const dragged = topic

    const move = (e: PointerEvent) => {
      if (e.pointerId !== pointerId) return
      if (!drag.topic && Math.hypot(e.clientX - x0, e.clientY - y0) < THRESHOLD) return
      drag.topic = dragged
      drag.x = e.clientX
      drag.y = e.clientY
      drag.over = dropAt(e.clientX, e.clientY)
    }
    const up = (e: PointerEvent) => {
      if (e.pointerId !== pointerId) return
      const to = drag.topic ? dropAt(e.clientX, e.clientY) : ''
      if (drag.topic) swallowClick(true)
      stop?.()
      if (to) void planner.drop(dragged, to, e.clientX, e.clientY)
    }
    const key = (e: KeyboardEvent) => {
      if (e.key !== 'Escape' || !drag.topic) return
      e.preventDefault()
      swallowClick(false)
      stop?.()
    }
    const cancel = () => stop?.()
    stop = () => {
      stop = undefined
      drag.topic = undefined
      drag.over = ''
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerup', up)
      window.removeEventListener('pointercancel', cancel)
      window.removeEventListener('blur', cancel)
      window.removeEventListener('keydown', key, true)
    }
    window.addEventListener('pointermove', move)
    window.addEventListener('pointerup', up)
    window.addEventListener('pointercancel', cancel)
    window.addEventListener('blur', cancel)
    window.addEventListener('keydown', key, true)
  }

  node.addEventListener('pointerdown', down)
  return {
    update: (t: TopicView) => void (topic = t),
    destroy() {
      node.removeEventListener('pointerdown', down)
      stop?.()
    },
  }
}

/**
 * Releasing a drag over its own button must not open the topic. The click comes
 * right after the release, which is still to come when Escape ended the drag.
 */
function swallowClick(released: boolean) {
  const swallow = (e: MouseEvent) => {
    e.preventDefault()
    e.stopPropagation()
  }
  const forget = () => setTimeout(() => window.removeEventListener('click', swallow, true))
  window.addEventListener('click', swallow, { capture: true, once: true })
  if (released) forget()
  else window.addEventListener('pointerup', forget, { once: true })
}
