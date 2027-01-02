"""End-to-end Playwright checks for the Phase 1 dark Linear Inset Mio workbench preview."""
import argparse
import sys
from playwright.sync_api import sync_playwright


def box(page, sel):
    return page.evaluate("""s => {
        const el = document.querySelector(s);
        if (!el) return null;
        const r = el.getBoundingClientRect();
        return {
            x: Math.round(r.x * 10) / 10,
            y: Math.round(r.y * 10) / 10,
            r: Math.round(r.right * 10) / 10,
            cx: Math.round((r.left + r.right) / 2 * 10) / 10,
            cy: Math.round((r.top + r.bottom) / 2 * 10) / 10,
            w: Math.round(r.width * 10) / 10,
            h: Math.round(r.height * 10) / 10,
            inert: el.hasAttribute('inert'),
        };
    }""", sel)


def check(page, url):
    errors = []
    page.on('pageerror', lambda e: errors.append(f'pageerror: {e}'))
    page.on('console', lambda m: errors.append(f'console.{m.type}: {m.text}') if m.type == 'error' else None)

    page.goto(url, wait_until='networkidle')
    page.evaluate("() => { localStorage.clear(); localStorage.setItem('mio.lab.linear.leftMode', 'expanded'); }")
    page.reload(wait_until='networkidle')
    page.wait_for_timeout(350)

    # 1. Pure dark mode (no theme toggles anywhere)
    assert page.evaluate("() => document.documentElement.classList.contains('dark')")
    assert page.locator('button[aria-label*="浅色"], button[aria-label*="深色"]').count() == 0

    # 2. Left sidebar geometry & badge clearance
    left_box = box(page, '#left')
    assert abs(left_box['w'] - 224) <= 1, left_box
    clearance = page.evaluate("""() => {
        const lr = document.querySelector('#left').getBoundingClientRect();
        return [...document.querySelectorAll('#left [class*="statusPill"]')]
            .map(p => lr.right - p.getBoundingClientRect().right);
    }""")
    assert clearance and all(g >= 6 for g in clearance), clearance

    # Icon axis coordinates in expanded mode
    lead_exp = box(page, '#left [aria-label="收起左栏"]')
    mio_exp = box(page, 'button[data-session="mio"] img')
    bot_exp = box(page, 'button[data-session="bot:blocks"] > span:first-child')

    # Drag left divider far right -> clamped to 256px, dblclick resets to 224px
    ldiv = box(page, '[role="separator"][aria-controls="left"]')
    page.mouse.move(ldiv['cx'], ldiv['cy'])
    page.mouse.down()
    page.mouse.move(ldiv['cx'] + 200, ldiv['cy'], steps=8)
    page.wait_for_timeout(200)
    page.mouse.up()
    page.wait_for_timeout(300)
    assert abs(box(page, '#left')['w'] - 256) <= 1
    page.locator('[role="separator"][aria-controls="left"]').dblclick()
    page.wait_for_timeout(450)
    assert abs(box(page, '#left')['w'] - 224) <= 1

    # Magnetic snap to 60px rail preserves exact icon axis
    ldiv = box(page, '[role="separator"][aria-controls="left"]')
    page.mouse.move(ldiv['cx'], ldiv['cy'])
    page.mouse.down()
    page.mouse.move(ldiv['cx'] - 120, ldiv['cy'], steps=6)
    page.wait_for_timeout(450)
    page.mouse.up()
    page.wait_for_timeout(350)
    assert abs(box(page, '#left')['w'] - 60) <= 1
    for a, b in (
        (lead_exp, box(page, '#left [aria-label="展开左栏"]')),
        (mio_exp, box(page, 'button[data-session="mio"] img')),
        (bot_exp, box(page, 'button[data-session="bot:blocks"] > span:first-child')),
    ):
        assert abs(a['cx'] - b['cx']) <= 1 and abs(a['cy'] - b['cy']) <= 1

    # Restore expanded via dblclick
    page.locator('[role="separator"][aria-controls="left"]').dblclick()
    page.wait_for_timeout(450)
    assert abs(box(page, '#left')['w'] - 224) <= 1

    # 3. Scoped worktree switcher (hidden on Mio & Rrin, visible & scoped on Mix)
    assert page.locator('[class*="worktreeBtn"]').count() == 0
    page.locator('button[data-session="bot:rrin"]').click()
    page.wait_for_timeout(120)
    assert page.locator('[class*="worktreeBtn"]').count() == 0
    page.locator('button[data-session="bot:mix"]').click()
    page.wait_for_timeout(120)
    assert page.locator('[class*="worktreeBtn"]').count() == 1

    # 4. Composer send & per-session draft isolation
    ta = page.locator('main textarea')
    ta.fill('mix draft')
    page.locator('button[data-session="mio"]').click()
    page.wait_for_timeout(120)
    assert ta.input_value() == ''
    page.locator('button[data-session="bot:mix"]').click()
    page.wait_for_timeout(120)
    assert ta.input_value() == 'mix draft'
    ta.fill('')

    # 5. Right Card Hub -> enter FilesCard -> filter, reference, layered Esc
    page.locator('button[aria-controls="right"]').first.click()
    page.wait_for_timeout(550)
    assert page.locator('#right [data-view]').get_attribute('data-view') == 'hub'
    assert 'mix-audio · 6 个文件 · 2 处改动' in page.locator('#right [data-pane="hub"]').inner_text()
    page.locator('#right button[data-card-id="files"]').click()
    page.wait_for_timeout(350)
    assert page.locator('#right [data-view]').get_attribute('data-view') == 'card'
    assert page.locator('#right [role="tree"]').bounding_box()['height'] >= 500

    # Wide split + 320px min center clamp
    rdiv = box(page, '[role="separator"][aria-controls="right"]')
    page.mouse.move(rdiv['cx'], rdiv['cy'])
    page.mouse.down()
    page.mouse.move(10, rdiv['cy'], steps=12)
    page.wait_for_timeout(350)
    page.mouse.up()
    page.wait_for_timeout(450)
    assert abs(box(page, '#right')['w'] - 1096) <= 2
    assert abs(box(page, 'main')['w'] - 320) <= 2
    assert box(page, '#left')['inert'] is True

    # Filter Esc clears filter without closing card
    flt = page.locator('#right input[aria-label="筛选文件"]')
    flt.fill('fade')
    page.wait_for_timeout(120)
    assert page.locator('#right [data-path="src/dsp/fade.ts"]').is_visible()
    flt.press('Escape')
    page.wait_for_timeout(120)
    assert flt.input_value() == ''
    assert page.locator('#right [data-view]').get_attribute('data-view') == 'card'

    # Layered Esc: card -> hub -> close right
    page.keyboard.press('Escape')
    page.wait_for_timeout(320)
    assert page.locator('#right [data-view]').get_attribute('data-view') == 'hub'
    page.keyboard.press('Escape')
    page.wait_for_timeout(450)
    assert box(page, '#right')['inert'] is True

    assert not errors, errors


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('--port', type=int, default=41868)
    args = parser.parse_args()
    with sync_playwright() as pw:
        browser = pw.chromium.launch(headless=True)
        page = browser.new_page(viewport={'width': 1440, 'height': 820}, color_scheme='light')
        check(page, f'http://127.0.0.1:{args.port}/')
        page.close()
        browser.close()
    print('Mio Phase 1 preview checks passed')
    sys.exit(0)
