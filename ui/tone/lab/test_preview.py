"""Run against the local preview in a fresh, headless Chromium context."""
import argparse
from playwright.sync_api import expect, sync_playwright


def check(page, url):
    errors = []
    page.on('pageerror', lambda error: errors.append(str(error)))
    page.goto(url)
    bar = page.locator('header')
    left, center, right = (page.locator(selector) for selector in ('#left', 'main', '#right'))
    expect(bar).to_have_text('Mio')
    expect(bar.get_by_role('button')).to_have_count(2)
    expect(page.locator('input, textarea, [contenteditable]')).to_have_count(0)
    for pane in (left, center, right):
        expect(pane).to_be_empty()
        expect(pane).to_be_visible()
    header, a, m, b = [el.bounding_box() for el in (bar, left, center, right)]
    assert header['x'] == a['x'] > 0 and header['y'] > 0
    assert header['x'] + header['width'] == b['x'] + b['width']
    assert header['y'] + header['height'] < a['y'] == m['y'] == b['y']
    assert a['x'] + a['width'] < m['x'] < m['x'] + m['width'] < b['x']
    assert page.evaluate('document.documentElement.scrollWidth === innerWidth')
    for name, pane in (('左栏', left), ('右栏', right)):
        button = bar.get_by_role('button', name='收起' + name)
        button.click()
        expect(pane).to_be_hidden()
        assert bar.bounding_box() == header
    expect(center).to_have_css('width', f"{int(header['width'])}px")
    expect(page.get_by_role('separator')).to_have_count(0)
    for name in ('右栏', '左栏'):
        bar.get_by_role('button', name='展开' + name).click()
    expect(center).to_have_css('width', f"{int(m['width'])}px")

    for name, pane, box, step in (('左栏', left, a, 16), ('右栏', right, b, -16)):
        divider = page.get_by_role('separator', name='调整' + name + '宽度')
        divider.press('ArrowRight')
        expect(pane).to_have_css('width', f"{int(box['width']) + step}px")
        divider.press('Home')
        expect(pane).to_have_css('width', divider.get_attribute('aria-valuemin') + 'px')
        divider.press('End')
        expect(pane).to_have_css('width', divider.get_attribute('aria-valuemax') + 'px')
        divider.dblclick()
        expect(pane).to_have_css('width', f"{int(box['width'])}px")
        handle = divider.bounding_box()
        x, y = handle['x'] + handle['width'] / 2, handle['y'] + 30
        page.mouse.move(x, y)
        page.mouse.down()
        page.mouse.move(x + step, y, steps=4)
        page.mouse.up()
        expected = f"{int(box['width']) + 16}px"
        expect(pane).to_have_css('width', expected)
        bar.get_by_role('button', name='收起' + name).click()
        expect(pane).to_be_hidden()
        bar.get_by_role('button', name='展开' + name).click()
        expect(pane).to_have_css('width', expected)
    assert not errors, errors


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('--port', type=int, default=41868)
    args = parser.parse_args()
    with sync_playwright() as pw:
        browser = pw.chromium.launch(headless=True)
        for width, theme, motion in ((943, 'dark', 'no-preference'), (390, 'light', 'reduce')):
            page = browser.new_page(viewport={'width': width, 'height': 752},
                                    reduced_motion=motion, color_scheme=theme)
            check(page, f'http://127.0.0.1:{args.port}/')
            page.close()
            print('passed', width, theme, motion)
        browser.close()
    print('Mio preview checks passed')
