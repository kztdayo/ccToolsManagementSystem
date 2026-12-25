// Prints SVG pages, one per sheet of A4, and nothing else of the window.
// index.css hides the pages on the screen and everything else on paper.
export function printPages(pages) {
  document.getElementById('print-pages')?.remove()
  const box = document.createElement('div')
  box.id = 'print-pages'
  box.innerHTML = pages.join('')
  document.body.append(box)
  // Only when the print window is closed: print() may return before that.
  window.addEventListener('afterprint', () => box.remove(), { once: true })
  window.print()
}
