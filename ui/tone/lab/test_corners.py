"""Exercise the same DOM audit on controlled positive and negative examples."""
import unittest
from pathlib import Path

from playwright.sync_api import sync_playwright

AUDIT = Path(__file__).with_name('corner_rules.js').read_text(encoding='utf-8')
MARKUP = """
<style>
  :root {
    --dialog: 32px;
    --pad: 16px;
    --panel: max(4px, calc(var(--dialog) - var(--pad)));
    --chip: max(4px, calc(var(--panel) - 8px));
  }
  * { box-sizing: border-box; }
  section { border-radius: var(--dialog); padding: var(--pad); width: 368px; display: flex; gap: 16px; }
  article, button { border-radius: var(--panel); width: 160px; height: 96px; padding: 8px; border: none; }
  span { display: block; border-radius: var(--chip); width: 144px; height: 80px; }
  i { display: block; width: 80px; height: 28px; border-radius: 9999px; }
  b { display: block; width: 24px; height: 24px; border-radius: 50%; }
  @supports (corner-shape: superellipse(1.25)) {
    :where(*) { corner-shape: superellipse(1.25); }
    i, b { corner-shape: round; }
  }
</style>
<section><article><span></span></article><button></button></section><i></i><b></b>
"""
SCOPE = {'targets': {
    'dialog': {'selector': 'section', 'token': '--dialog'},
    'panel': {'selector': 'article', 'parent': 'dialog', 'token': '--panel', 'edges': ['left', 'top']},
    'button': {'selector': 'button', 'parent': 'dialog', 'token': '--panel', 'edges': ['top', 'bottom', 'right']},
    'chip': {'selector': 'span', 'parent': 'panel', 'token': '--chip'},
    'pill': {'selector': 'i', 'kind': 'pill'},
    'circle': {'selector': 'b', 'kind': 'circle'},
}, 'gaps': [('panel', 'button', 'x')]}


class CornerRules(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.pw = sync_playwright().start()
        cls.browser = cls.pw.chromium.launch(headless=True)
        cls.page = cls.browser.new_page()

    @classmethod
    def tearDownClass(cls):
        cls.browser.close()
        cls.pw.stop()

    def audit(self, css='', scope=SCOPE):
        self.page.set_content(MARKUP + '<style>' + css + '</style>')
        return self.page.evaluate(AUDIT, scope)

    def test_recursive_and_peers(self):
        result = self.audit()
        self.assertEqual(result['errors'], [])
        self.assertEqual(result['radii'], {'dialog': 32, 'panel': 16, 'button': 16, 'chip': 8})

    def test_floor(self):
        result = self.audit(':root { --dialog: 24px }')
        self.assertEqual(result['errors'], [])
        self.assertEqual(result['radii']['chip'], 4)

    def test_empty_scope(self):
        self.assertEqual(self.audit(scope={'targets': {}})['errors'][0]['rule'], 'targets')

    def test_invalid_geometry(self):
        for css, rule in [
            (':root { --chip: 16px }', 'inner-radius'),
            ('button { border-radius: 12px }', 'same-level'),
            ('span { border-radius: 8px }', 'radius-token'),
            ('button { border-top-left-radius: 4px }', 'border-radius'),
            ('span { border-radius: 0 }', 'radius-range'),
            ('span { border-radius: 6px }', 'radius-grid'),
            ('article { padding-top: 4px }', 'inset'),
            ('button { padding: 6px }', 'padding-left'),
            ('section { gap: 10px }', 'column-gap'),
            ('button { margin-left: 2px }', 'gap-x'),
            ('i { border-radius: 50% }', 'pill'),
            ('b { width: 28px }', 'circle'),
            ('i { padding: 2px }', 'padding-left'),
            ('span { display: none }', 'visibility'),
        ]:
            with self.subTest(css=css):
                self.assertIn(rule, [e['rule'] for e in self.audit(css)['errors']])

    def test_continuous_and_fallback(self):
        if not self.audit()['supports']:
            self.skipTest('requires corner-shape support')
        for css, rule in [
            ('article { corner-shape: superellipse(1.75) }', 'corner-shape'),
            ('span { corner-shape: superellipse(1.25) }', 'supports'),
            ('i { corner-shape: superellipse(1.25) }', 'corner-shape'),
            ('span { border-radius: 0 } @supports (corner-shape: superellipse(1.25)) '
             '{ span { border-radius: var(--chip) } }', 'fallback'),
        ]:
            with self.subTest(css=css):
                self.assertIn(rule, [e['rule'] for e in self.audit(css)['errors']])

    def test_missing_target(self):
        result = self.audit(scope={'targets': {'missing': {'selector': 'aside'}}})
        self.assertEqual(result['errors'][0]['rule'], 'matches')


if __name__ == '__main__':
    unittest.main()
