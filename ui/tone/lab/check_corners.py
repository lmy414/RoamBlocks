"""Measure declared Mio UI surfaces in an isolated browser, without editing the preview."""
import argparse
import json
import sys
from pathlib import Path

from playwright.sync_api import Error, sync_playwright


# Logical design layers are explicit. Layout wrappers do not create radius levels.
HOME = {
    '画布': {'selector': '#root > div', 'kind': 'spacing'},
    '标题卡': {'selector': '#root > div > header', 'token': '--tone-radius-lg'},
    '左栏': {'selector': '#left', 'token': '--tone-radius-lg'},
    '中栏': {'selector': '#root main', 'token': '--tone-radius-lg'},
    '右栏': {'selector': '#right', 'token': '--tone-radius-lg'},
    '左开关': {'selector': 'header button[aria-controls="left"]', 'parent': '标题卡',
              'edges': ['left', 'top', 'bottom'], 'token': '--tone-radius-md'},
    '右开关': {'selector': 'header button[aria-controls="right"]', 'parent': '标题卡',
              'edges': ['right', 'top', 'bottom'], 'token': '--tone-radius-md'},
}
SCOPES = {'home': {
    'targets': HOME,
    'gaps': [('标题卡', '中栏', 'y'), ('左栏', '中栏', 'x'), ('中栏', '右栏', 'x')],
}}
AUDIT = Path(__file__).with_name('corner_rules.js').read_text(encoding='utf-8')


def measure(browser, scope, port, width, theme):
    page = browser.new_page(viewport={'width': width, 'height': 752}, color_scheme=theme,
                            reduced_motion='reduce', service_workers='block')
    origin = f'http://127.0.0.1:{port}/'
    page.route('**/*', lambda route: route.continue_() if route.request.url.startswith(origin) else route.abort())
    try:
        page.goto(origin, wait_until='domcontentloaded', timeout=10000)
        if page.title() != 'Mio · 首页预览':
            raise ValueError('目标不是 Mio 预览')
        page.wait_for_selector('#root > div', timeout=5000)
        page.evaluate('document.fonts.ready')
        return {'scope': scope, 'width': width, 'theme': theme,
                **page.evaluate(AUDIT, SCOPES[scope])}
    finally:
        page.close()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--scope', required=True, choices=SCOPES)
    parser.add_argument('--port', type=int, default=41868)
    parser.add_argument('--json', action='store_true')
    args = parser.parse_args()
    if not 1 <= args.port <= 65535:
        parser.error('端口范围为 1 至 65535')
    try:
        with sync_playwright() as pw:
            browser = pw.chromium.launch(headless=True)
            results = [measure(browser, args.scope, args.port, width, theme)
                       for width in (390, 943, 1440) for theme in ('light', 'dark')]
            browser.close()
    except (Error, ValueError) as error:
        print(f'未完成测量。{error}', file=sys.stderr)
        return 2
    if args.json:
        print(json.dumps(results, ensure_ascii=False))
    else:
        for result in results:
            print(result['scope'], result['width'], result['theme'],
                  'continuous' if result['supports'] else 'fallback',
                  'FAIL' if result['errors'] else 'PASS')
            for row in result['errors']:
                print(' ', row['element'], row['rule'], row['actual'], '->', row['expected'])
    return int(any(result['errors'] for result in results))


if __name__ == '__main__':
    sys.exit(main())
