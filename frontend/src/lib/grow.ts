/** Keeps a text area as high as its text, also when the window is resized. */
export function grow(area: HTMLTextAreaElement, _text: string) {
  const fit = () => {
    area.style.height = 'auto'
    area.style.height = `${area.scrollHeight + 2}px`
  }
  let width = 0
  const resized = new ResizeObserver(() => {
    if (area.clientWidth !== width) fit()
    width = area.clientWidth
  })
  resized.observe(area)
  area.addEventListener('input', fit)
  fit()
  return { update: fit, destroy: () => resized.disconnect() }
}
