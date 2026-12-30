// Purpose: Verify ICU rendering, localized failures and stale locale-load rejection.
// Pattern: Public Astryx presentation and async ownership contracts.
// Usage: Bun renders isolated providers without browser globals.
// Related: webui/src/shared/i18n/catalogs.ts, webui/src/shared/lib/errors/index.ts.
import { afterEach, expect, test } from 'bun:test';
import { InternationalizationProvider, useTranslator } from '@astryxdesign/core/i18n';
import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import {
  activateLanguage,
  languages,
  loadCatalog,
  useLocale,
  useTranslationCatalog,
} from '@/shared/i18n';
import { ApiError, describeError, failure } from '@/shared/lib/errors';

afterEach(() => useTranslationCatalog.setState(useTranslationCatalog.getInitialState(), true));

function Queue({ count }: { count: number }) {
  return useLocale()('queueCaption', { count });
}

test('the public ICU translator handles singular, plural and locale-specific numbers', async () => {
  const french = await loadCatalog('fr-FR');
  const render = (count: number) =>
    renderToStaticMarkup(
      createElement(InternationalizationProvider, {
        ...french,
        children: createElement(Queue, { count }),
      })
    );
  expect(render(1)).toBe('Demande en attente (1)');
  expect(render(2)).toBe('Demandes en attente (2)');
  expect(render(1234)).toContain('1\u202f234');
  function PastedText() {
    return useTranslator()('@astryx.chat.pastedText.label', { lines: 2, chars: 1234 });
  }
  expect(
    renderToStaticMarkup(
      createElement(InternationalizationProvider, {
        ...french,
        children: createElement(PastedText),
      })
    )
  ).toBe('2 lignes, 1\u202f234 caractères');
  const japanese = await loadCatalog('ja-JP');
  expect(
    renderToStaticMarkup(
      createElement(InternationalizationProvider, {
        ...japanese,
        children: createElement(Queue, { count: 2 }),
      })
    )
  ).toBe('待機中のリクエスト (2)');
});

test('captured browser failures follow the current locale while server originals remain literal', async () => {
  const error = failure('network');
  function Feedback({ original = false }: { original?: boolean }) {
    const t = useLocale();
    return describeError(original ? new ApiError('network', 'SERVER_ORIGINAL', true) : error, t);
  }
  for (const [locale, message] of [
    ['fr-FR', 'Impossible de joindre le serveur. Vérifiez votre connexion.'],
    ['de-DE', 'Keine Verbindung zum Server. Prüfen Sie Ihre Verbindung.'],
  ] as const) {
    const catalog = await loadCatalog(locale);
    expect(
      renderToStaticMarkup(
        createElement(InternationalizationProvider, {
          ...catalog,
          children: createElement(Feedback),
        })
      )
    ).toBe(message);
    expect(
      renderToStaticMarkup(
        createElement(InternationalizationProvider, {
          ...catalog,
          children: createElement(Feedback, { original: true }),
        })
      )
    ).toBe('SERVER_ORIGINAL');
  }
});

test('an earlier catalog load cannot replace a more recent language choice', async () => {
  const earlier = activateLanguage('es');
  const latest = activateLanguage('ko');
  await Promise.all([earlier, latest]);
  expect(useTranslationCatalog.getState().locale).toBe('ko-KR');
});

test('every interface renders localized counts and preserves names in tool outcomes', async () => {
  const name = 'test.{id} · 50%';
  function Outcomes() {
    const t = useLocale();
    return [
      t('effect_fileRead', { count: 1 }),
      t('effect_fileRead', { count: 1234 }),
      t('effect_skillLoaded', { target: name }),
    ].join('|');
  }
  for (const { locale } of languages) {
    const catalog = await loadCatalog(locale);
    const [one, many, literal] = renderToStaticMarkup(
      createElement(InternationalizationProvider, { ...catalog, children: createElement(Outcomes) })
    ).split('|');
    expect(one).toContain('1');
    expect(many).toContain(new Intl.NumberFormat(locale).format(1234));
    expect(literal).toContain(name);
    if (locale === 'en') {
      expect(one).toBe('File read · 1');
      expect(many).toBe('File reads · 1,234');
    }
  }
});
