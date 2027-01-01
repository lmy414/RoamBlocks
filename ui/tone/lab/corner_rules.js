// Evaluated only in a disposable Playwright page. Measure first, probe bindings last.
({ targets, gaps = [] }) => {
  const supports = CSS.supports('corner-shape', 'superellipse(1.25)')
  // Chromium may serialize the keyword round as its equivalent superellipse(1).
  const shape = (style, c) => {
    const value = style.getPropertyValue('corner-' + c + '-shape')
    return value === 'superellipse(1)' ? 'round' : value
  }
  const errors = []
  const fail = (element, rule, actual, expected) => errors.push({ element, rule, actual, expected })
  const boxes = new Map()
  const levels = new Map()
  const corners = ['top-left', 'top-right', 'bottom-right', 'bottom-left']
  const edges = ['left', 'right', 'top', 'bottom']
  const px = value => /^\d+(?:\.\d+)?px$/.test(value) ? parseFloat(value) : NaN
  function grid(name, field, n) {
    if (!Number.isFinite(n) || n < 0 || n % 4 !== 0) fail(name, field, String(n), '4px × n')
  }
  if (!Object.keys(targets).length) fail('scope', 'targets', 0, '>= 1')
  for (const [name, spec] of Object.entries(targets)) {
    const nodes = document.querySelectorAll(spec.selector)
    if (nodes.length !== 1) {
      fail(name, 'matches', nodes.length, 1)
      continue
    }
    const el = nodes[0]
    const style = getComputedStyle(el)
    const rect = el.getBoundingClientRect()
    if (!rect.width || !rect.height || !el.checkVisibility({ opacityProperty: true, visibilityProperty: true })) {
      fail(name, 'visibility', 'hidden', 'visible')
      continue
    }
    const box = { el, rect, spec }
    boxes.set(name, box)
    for (const field of ['padding-left', 'padding-right', 'padding-top', 'padding-bottom', 'row-gap', 'column-gap']) {
      const value = style.getPropertyValue(field)
      if (field.endsWith('-gap') && value === 'normal') continue
      grid(name, field, px(value))
    }
    if (spec.kind === 'spacing') continue
    const round = spec.kind === 'pill' || spec.kind === 'circle'
    const curve = round ? 'round' : 'superellipse(1.25)'
    if (supports) {
      const shapes = corners.map(c => shape(style, c))
      if (shapes.some(value => value !== curve)) fail(name, 'corner-shape', [...new Set(shapes)].join(' '), curve)
    }
    const radii = corners.map(c => style.getPropertyValue('border-' + c + '-radius'))
    box.radii = radii
    const short = Math.min(rect.width, rect.height)
    if (round) {
      const square = rect.width === rect.height
      if ((spec.kind === 'circle' && !square) || radii.some(r => r !== radii[0] ||
        (!(square && r === '50%') && !(px(r) >= short / 2)))) {
        fail(name, spec.kind, radii.join(' '), 'round ends')
      }
      continue
    }
    const radius = px(radii[0])
    if (!Number.isFinite(radius) || radii.some(r => r !== radii[0])) {
      fail(name, 'border-radius', radii.join(' '), '4 equal px values')
      continue
    }
    box.radius = radius
    grid(name, 'radius-grid', radius)
    if (radius < 4 || radius > short / 2) fail(name, 'radius-range', radius, '4..' + short / 2)
    let level = 0
    if (spec.parent) {
      const parent = boxes.get(spec.parent)
      const sides = spec.edges ?? edges
      if (parent?.level == null || !parent.el.contains(el) || !sides.some(e => ['top', 'bottom'].includes(e)) ||
          !sides.some(e => ['left', 'right'].includes(e)) || sides.some(e => !edges.includes(e))) {
        fail(name, 'parent', spec.parent, 'measured ancestor and adjacent edges')
        continue
      }
      level = parent.level + 1
      const inset = sides.map(edge => (rect[edge] - parent.rect[edge]) * (['top', 'left'].includes(edge) ? 1 : -1))
      const p = inset[0]
      if (inset.some(n => n !== p)) fail(name, 'inset', inset.join('/'), 'equal')
      else {
        grid(name, 'inset-grid', p)
        const expected = Math.max(4, parent.radius - p)
        if (radius !== expected) fail(name, 'inner-radius', radius, expected)
      }
    }
    box.level = level
    const peer = levels.get(level)
    if (peer == null) levels.set(level, radius)
    else if (radius !== peer) fail(name, 'same-level', radius, peer)
  }
  for (const [first, second, axis] of gaps) {
    const a = boxes.get(first)?.rect
    const b = boxes.get(second)?.rect
    if (!a || !b || !['x', 'y'].includes(axis)) fail(first, 'gap-target', second, 'measured pair')
    else grid(first + '/' + second, 'gap-' + axis, axis === 'x' ? b.left - a.right : b.top - a.bottom)
  }
  // A computed 16px alone doesn't tell a literal from a token. Vary the declared
  // local token, check all four corners, then restore the complete inline style.
  for (const [name, { el, spec }] of boxes) {
    if (!spec.token) continue
    const original = el.getAttribute('style')
    try {
      el.style.setProperty('transition', 'none', 'important')
      for (const probe of ['11px', '13px']) {
        el.style.setProperty(spec.token, probe, 'important')
        if (corners.some(c => getComputedStyle(el).getPropertyValue('border-' + c + '-radius') !== probe)) {
          fail(name, 'radius-token', 'unbound', spec.token)
          break
        }
      }
    } finally {
      if (original == null) el.removeAttribute('style')
      else el.setAttribute('style', original)
    }
  }
  // Check the fallback in the disposable page last. Removing the enhancement
  // must not remove ordinary border radii, even when this engine supports it.
  if (supports) {
    function removeEnhancement(sheet) {
      for (let i = sheet.cssRules.length - 1; i >= 0; i--) {
        const rule = sheet.cssRules[i]
        if (rule instanceof CSSSupportsRule && rule.conditionText.includes('corner-shape')) {
          sheet.deleteRule(i)
        } else if (rule.cssRules) removeEnhancement(rule)
      }
    }
    for (const sheet of document.styleSheets) removeEnhancement(sheet)
    for (const [name, { el, radii }] of boxes) {
      if (!radii) continue
      const style = getComputedStyle(el)
      const fallback = corners.map(c => style.getPropertyValue('border-' + c + '-radius'))
      if (corners.some(c => shape(style, c) !== 'round')) fail(name, 'supports', 'unguarded', '@supports')
      if (fallback.some((value, i) => value !== radii[i])) fail(name, 'fallback', fallback.join(' '), radii.join(' '))
    }
  }
  return { supports, errors, radii: Object.fromEntries([...boxes].filter(([, b]) => b.radius != null)
    .map(([name, b]) => [name, b.radius])) }
}
