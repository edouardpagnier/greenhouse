// @vitest-environment jsdom
import { flushSync, mount, unmount } from 'svelte'
import { afterEach, expect, it, vi } from 'vitest'
import type { GreenhouseInfo } from '../api'
import GreenhousePicker from './GreenhousePicker.svelte'

const house = (id: string, name: string, color: string) => ({ id, name, color }) as GreenhouseInfo
const houses = [house('g1', 'Work', 'leaf'), house('g2', 'Home', 'sun'), house('g3', 'Club', 'frost')]
let app: ReturnType<typeof mount> | undefined
afterEach(async () => {
  if (app) await unmount(app)
  app = undefined
})

const items = () => [...document.querySelectorAll('[role="menuitem"]')].map((b) => b.textContent)

it('shows the greenhouse and moves the topic to another one', async () => {
  const onmove = vi.fn()
  app = mount(GreenhousePicker, { target: document.body, props: { greenhouses: houses, current: 'g1', onmove } })
  flushSync()
  const toggle = document.querySelector<HTMLButtonElement>('button.current')!
  expect(toggle.textContent).toContain('Work')
  expect(toggle.querySelector('.dot.leaf')).not.toBeNull()
  expect(items()).toEqual([])
  toggle.click()
  flushSync()
  expect(items()).toEqual(['Home', 'Club'])
  await new Promise((r) => setTimeout(r))
  expect(document.activeElement?.textContent).toBe('Home')
  document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }))
  expect(document.activeElement?.textContent).toBe('Club')
  document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
  flushSync()
  expect(items()).toEqual([])
  expect(document.activeElement).toBe(toggle)

  toggle.click()
  flushSync()
  document.body.click() // outside
  flushSync()
  expect(items()).toEqual([])

  toggle.click()
  flushSync()
  ;[...document.querySelectorAll<HTMLButtonElement>('[role="menuitem"]')][1].click()
  flushSync()
  expect(onmove).toHaveBeenCalledWith('g3')
  expect(items()).toEqual([])
})

it('only shows the greenhouse when there is no other', () => {
  app = mount(GreenhousePicker, { target: document.body, props: { greenhouses: houses.slice(0, 1), current: 'g1', onmove: vi.fn() } })
  flushSync()
  expect(document.querySelector('button')).toBeNull()
  expect(document.querySelector('.current')?.textContent).toBe('Work')
})
