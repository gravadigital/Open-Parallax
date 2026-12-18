import { expect, test, type APIRequestContext, type Page } from './fixtures';
import { apiAccount, apiURL, type Account } from './accounts';

const screenshotsDir = process.env.SCREENSHOTS_DIR ?? '../../../reports/screenshots';
const PASSWORD = 'e2e-password-123';
const VIEW_KEY = 'openparallax_events_view';

// A console error is a failure.
function failOnConsoleErrors(page: Page): string[] {
  const errors: string[] = [];
  page.on('console', (msg) => {
    if (msg.type() === 'error') errors.push(msg.text());
  });
  page.on('pageerror', (err) => errors.push(err.message));
  return errors;
}

/** The screens of the visual reference of #782, at the width of the reference and on a phone. */
async function capture(page: Page, name: string, sizes: Array<'desktop' | 'phone'> = ['desktop', 'phone']): Promise<void> {
  for (const size of sizes) {
    await page.setViewportSize(size === 'desktop' ? { width: 1440, height: 900 } : { width: 390, height: 844 });
    await page.screenshot({ path: `${screenshotsDir}/782/${name}-${size}.png`, fullPage: true });
  }
  await page.setViewportSize({ width: 1440, height: 900 });
}

const day = (n: number): string => {
  const d = new Date();
  d.setDate(d.getDate() + n);
  return d.toISOString().slice(0, 10);
};

/** An event of the author through the api, open for registration. */
async function openEvent(
  request: APIRequestContext,
  author: Account,
  data: { name: string; category: string; organizer: string; max?: number }
): Promise<string> {
  const headers = { Authorization: `Bearer ${author.token}` };
  const created = await request.post(`${apiURL}/api/v1/events`, {
    headers,
    data: {
      name: data.name,
      description: 'Evento del test end to end de las categorías.',
      organizer: data.organizer,
      category: data.category,
      start_date: day(1),
      end_date: day(2),
      max_participants: data.max ?? 60,
    },
  });
  expect(created.status()).toBe(201);
  const id = (await created.json()).event.id as string;
  const opened = await request.patch(`${apiURL}/api/v1/events/${id}/stage`, {
    headers,
    data: { stage: 'participation', estimated_end_date: day(9) },
  });
  expect(opened.status()).toBe(200);
  return id;
}

async function register(request: APIRequestContext, eventId: string, who: Account, upload: boolean): Promise<void> {
  const headers = { Authorization: `Bearer ${who.token}` };
  expect((await request.post(`${apiURL}/api/v1/events/${eventId}/register`, { headers })).status()).toBe(201);
  if (!upload) return;
  const uploaded = await request.post(`${apiURL}/api/v1/events/${eventId}/participant/${who.id}/attachment`, {
    headers,
    multipart: { file: { name: `propuesta-${who.id}.txt`, mimeType: 'text/plain', buffer: Buffer.from(`Propuesta de ${who.id}`) } },
  });
  expect(uploaded.status()).toBe(201);
}

/** The names of the select's options that do not fit its box (the select shows the chosen one). */
async function categoriesCut(select: ReturnType<Page['getByRole']>): Promise<string[]> {
  return select.evaluate((el) => {
    const box = el as HTMLSelectElement;
    const style = getComputedStyle(box);
    const ctx = document.createElement('canvas').getContext('2d') as CanvasRenderingContext2D;
    ctx.font = `${style.fontWeight} ${style.fontSize} ${style.fontFamily}`;
    const room = box.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight);
    return Array.from(box.options)
      .map((option) => option.text)
      .filter((text) => ctx.measureText(text).width > room);
  });
}

/** Whether the placeholder of the events search fits its field. */
async function placeholderFits(page: Page): Promise<boolean> {
  return page.locator('.evl-search input').evaluate((el) => {
    const input = el as HTMLInputElement;
    const style = getComputedStyle(input);
    const ctx = document.createElement('canvas').getContext('2d') as CanvasRenderingContext2D;
    ctx.font = `${style.fontWeight} ${style.fontSize} ${style.fontFamily}`;
    return ctx.measureText(input.placeholder).width <= input.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight);
  });
}

async function signIn(page: Page, email: string): Promise<void> {
  await page.goto('/login');
  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Contraseña').fill(PASSWORD);
  await page.getByRole('button', { name: 'Iniciar sesión' }).click();
  await expect(page).not.toHaveURL(/\/login$/);
}

// Events of several categories and stages, a participant with pending tasks in two of them who also
// organizes one: the events list in list and grid, the category filter and «Mis eventos» (#782).
test('[EVE-02][EVE-05][EVE-E9][EXP-01][EXP-05][EXP-11][EXP-12][782-AC-02][783-AC-01][783-AC-02] the events list in list and grid with the category of each event, its filter, and «Mis eventos» with the pending items and the same rows', async ({ page, request }) => {
  test.setTimeout(180_000);
  const errors = failOnConsoleErrors(page);
  const tag = `Categorías ${Date.now()}`;
  const author = await apiAccount(request, 'Autora Categorias', false);
  const dana = await apiAccount(request, 'Dana Categorias');
  const others = [await apiAccount(request, 'Evaluador Uno'), await apiAccount(request, 'Evaluador Dos'), await apiAccount(request, 'Evaluador Tres')];

  const telescope = await openEvent(request, author, { name: `Tiempo de telescopio ${tag}`, category: 'science', organizer: `Observatorio ${tag}` });
  const grants = await openEvent(request, author, { name: `Fondos de código abierto ${tag}`, category: 'technology', organizer: `Colectivo ${tag}` });
  await openEvent(request, author, { name: `Hackatón cielo abierto ${tag}`, category: 'environment', organizer: `Red ciudadana ${tag}` });
  await openEvent(request, author, { name: `Becas de instrumentación ${tag}`, category: 'engineering', organizer: `Instituto ${tag}` });

  // Dana is registered without a proposal in one event and evaluates in the other, now in voting.
  await register(request, telescope, dana, false);
  for (const who of [dana, ...others]) await register(request, grants, who, true);
  const voting = await request.patch(`${apiURL}/api/v1/events/${grants}/stage`, {
    headers: { Authorization: `Bearer ${author.token}` },
    data: { stage: 'voting', estimated_end_date: day(14), voting_config: { attachments_per_evaluator: 3 } },
  });
  expect(voting.status()).toBe(200);

  // --- Eventos, without a session: the list is the default view (EXP-11) ---
  await page.goto('/events');
  await page.evaluate((key) => localStorage.removeItem(key), VIEW_KEY);
  await page.goto(`/events?q=${encodeURIComponent(tag)}`);
  const table = page.getByRole('table');
  await expect(table.getByText(`Tiempo de telescopio ${tag}`)).toBeVisible();
  await expect(page.getByRole('button', { name: 'Lista' })).toHaveAttribute('aria-pressed', 'true');
  const telescopeRow = table.getByRole('row').filter({ hasText: `Tiempo de telescopio ${tag}` });
  await expect(telescopeRow.getByText('Ciencia e investigación')).toBeVisible();
  await expect(telescopeRow.getByText(`Observatorio ${tag}`, { exact: false })).toBeVisible();
  await expect(telescopeRow.getByText('Cierra la inscripción')).toBeVisible();
  const grantsRow = table.getByRole('row').filter({ hasText: `Fondos de código abierto ${tag}` });
  await expect(grantsRow.getByText('En votación')).toBeVisible();
  await expect(grantsRow.getByText('Cierra la votación')).toBeVisible();
  await expect(page.getByRole('navigation', { name: 'Cómo participar' })).toBeVisible();
  await capture(page, 'eventos-lista', ['desktop']);
  // On a phone the list, still the default, is the same card as the grid, in one column (EXP-11).
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(page.getByRole('table')).toHaveCount(0);
  const phoneCard = page.getByRole('article', { name: `Tiempo de telescopio ${tag}` });
  await expect(phoneCard.getByText('Ciencia e investigación')).toBeVisible();
  await expect(phoneCard.getByText('Participantes')).toBeVisible();
  await expect(phoneCard.getByRole('progressbar')).toBeVisible();
  await expect(page.getByRole('button', { name: 'Lista' })).toBeHidden();
  await capture(page, 'eventos-telefono', ['phone']);
  // Up to 767 px the toggle is hidden exactly where both views are the same card.
  await page.setViewportSize({ width: 764, height: 900 });
  await expect(page.getByRole('button', { name: 'Lista' })).toBeHidden();
  await expect(page.getByRole('table')).toHaveCount(0);
  await page.setViewportSize({ width: 768, height: 900 });
  await expect(page.getByRole('button', { name: 'Lista' })).toBeVisible();
  await expect(page.getByRole('table')).toHaveCount(1);
  // On a tablet the list fits its card: every action is in view and the page does not scroll sideways.
  for (const width of [768, 820, 1024, 1100, 1200, 1280, 1440]) {
    await page.setViewportSize({ width, height: 1180 });
    const action = page.getByRole('button', { name: `Participar Tiempo de telescopio ${tag}` });
    await action.scrollIntoViewIfNeeded();
    await expect(action).toBeInViewport({ ratio: 1 });
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
    // Nor does the card scroll inside: the whole row is in view.
    expect(
      await page.evaluate(() => {
        const card = document.querySelector('.ev-events-table') as HTMLElement;
        return card.scrollWidth <= card.clientWidth;
      }),
      `the list fits its card at ${width} px`
    ).toBe(true);
  }
  await page.setViewportSize({ width: 820, height: 1180 });
  await page.screenshot({ path: `${screenshotsDir}/782/eventos-lista-tablet.png`, fullPage: true });
  // The toolbar is two fixed rows as wide as the list, whatever the counts of the whole list: the
  // stages with the view toggle at the right edge, and below the search with the category (EXP-11).
  await page.goto('/events');
  await expect(page.getByRole('tab', { name: /Todos/ })).toContainText(/\d/);
  const box = async (locator: ReturnType<Page['getByRole']>) => {
    const b = await locator.boundingBox();
    if (!b) throw new Error('not rendered');
    return { top: b.y, middle: b.y + b.height / 2, left: b.x, right: b.x + b.width };
  };
  for (const width of [768, 784, 820, 900, 960, 1000, 1024, 1040, 1099, 1100, 1180, 1280, 1366, 1440]) {
    await page.setViewportSize({ width, height: 900 });
    const list = await box(page.getByRole('table'));
    const tabs = await box(page.getByRole('tablist', { name: 'Filtrar por etapa' }));
    const toggle = await box(page.getByRole('group', { name: 'Cómo ver los eventos' }));
    const search = await box(page.getByRole('searchbox', { name: 'Buscar eventos' }));
    const category = await box(page.getByRole('combobox', { name: 'Categoría' }));
    // The stage tabs never wrap: all of them on one line, whatever the counts.
    const tabTops = await page.getByRole('tab').evaluateAll((els) => els.map((el) => Math.round(el.getBoundingClientRect().top)));
    expect(new Set(tabTops).size, `stage tabs on one line at ${width} px`).toBe(1);
    // …and none of them is cut or scrolled out of its pill.
    expect(
      await page.getByRole('tablist', { name: 'Filtrar por etapa' }).evaluate((el) => el.scrollWidth <= el.clientWidth),
      `every stage tab in view at ${width} px`
    ).toBe(true);
    // The placeholder of the search fits its field.
    expect(await placeholderFits(page), `the search placeholder fits at ${width} px`).toBe(true);
    expect(await categoriesCut(page.getByRole('combobox', { name: 'Categoría' })), `every category fits its select at ${width} px`).toEqual([]);
    expect(Math.abs(search.middle - category.middle), `search and category on one row at ${width} px`).toBeLessThanOrEqual(4);
    expect(search.top, `the search row is below the stages at ${width} px`).toBeGreaterThan(tabs.top + 20);
    expect(Math.abs(toggle.right - list.right), `the view toggle ends with the list at ${width} px`).toBeLessThanOrEqual(6);
    if (width >= 1100) {
      expect(Math.abs(tabs.middle - toggle.middle), `stages and view on one row at ${width} px`).toBeLessThanOrEqual(4);
      expect(Math.abs(category.right - list.right), `the category ends with the list at ${width} px`).toBeLessThanOrEqual(6);
    } else {
      // Between 768 and 1099 px the stages take the first row and the view, with icons, joins the search row.
      expect(Math.abs(search.middle - toggle.middle), `search, category and view on one row at ${width} px`).toBeLessThanOrEqual(4);
      await expect(page.getByRole('button', { name: 'Lista' })).toBeVisible();
    }
  }
  // The same in English, whose longest category is longer.
  await page.getByRole('group', { name: /^Idioma/ }).getByRole('button', { name: 'EN' }).click();
  for (const width of [768, 900, 1024, 1100, 1440]) {
    await page.setViewportSize({ width, height: 900 });
    expect(await categoriesCut(page.getByRole('combobox', { name: 'Category' })), `every category fits its select in English at ${width} px`).toEqual([]);
    expect(
      await page.getByRole('tablist', { name: 'Filter by stage' }).evaluate((el) => el.scrollWidth <= el.clientWidth),
      `every stage tab in view in English at ${width} px`
    ).toBe(true);
  }
  // On a phone, from the narrowest width: every category fits and the select stays in its column.
  const inColumn = async () =>
    page.getByRole('combobox', { name: 'Category' }).evaluate((el) => {
      const select = el.getBoundingClientRect();
      const search = (document.querySelector('.evl-search') as HTMLElement).getBoundingClientRect();
      return select.left >= search.left - 1 && select.right <= search.right + 1;
    });
  for (const width of [320, 360, 390]) {
    await page.setViewportSize({ width, height: 844 });
    expect(await categoriesCut(page.getByRole('combobox', { name: 'Category' })), `every category fits in English at ${width} px`).toEqual([]);
    expect(await inColumn(), `the select stays in its column in English at ${width} px`).toBe(true);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
  }
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.getByRole('group', { name: /^Language/ }).getByRole('button', { name: 'ES' }).click();
  for (const width of [320, 360, 390]) {
    await page.setViewportSize({ width, height: 844 });
    expect(await categoriesCut(page.getByRole('combobox', { name: 'Categoría' })), `every category fits at ${width} px`).toEqual([]);
    // [783-AC-02] the search placeholder fits its field on a phone too.
    expect(await placeholderFits(page), `the search placeholder fits at ${width} px`).toBe(true);
  }
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.screenshot({ path: `${screenshotsDir}/782/eventos-filtros-desktop.png` });
  await page.goto(`/events?q=${encodeURIComponent(tag)}`);
  await expect(page.getByRole('table').getByText(`Tiempo de telescopio ${tag}`)).toBeVisible();
  await page.setViewportSize({ width: 1440, height: 900 });

  // --- The grid, remembered after reloading (EXP-11) ---
  await page.getByRole('button', { name: 'Cuadrícula' }).click();
  await expect(page.getByRole('table')).toHaveCount(0);
  const card = page.getByRole('article', { name: `Hackatón cielo abierto ${tag}` });
  await expect(card.getByText('Ambiente y agro')).toBeVisible();
  await expect(card.getByRole('link', { name: `Participar Hackatón cielo abierto ${tag}` })).toBeVisible();
  await page.reload();
  await expect(page.getByRole('button', { name: 'Cuadrícula' })).toHaveAttribute('aria-pressed', 'true');
  await expect(page.getByRole('article', { name: `Hackatón cielo abierto ${tag}` })).toBeVisible();
  await capture(page, 'eventos-cuadricula', ['desktop']);

  // --- The category filter (EXP-01, EXP-11) ---
  await page.getByRole('combobox', { name: 'Categoría' }).selectOption('technology');
  await expect(page).toHaveURL(/category=technology/);
  await expect(page.getByRole('article')).toHaveCount(1);
  await expect(page.getByRole('article', { name: `Fondos de código abierto ${tag}` })).toBeVisible();
  await expect(page.getByRole('tab', { name: /En votación/ })).toContainText('1');
  await page.getByRole('button', { name: 'Lista' }).click();

  // --- Dana creates an event choosing its category in the first step (EVE-02) ---
  await signIn(page, dana.email);
  await page.goto('/events');
  await expect(page.getByText('Tienes pendiente')).toHaveCount(0);
  await page.goto('/events/create');
  const ownName = `Muestra de afiches ${tag}`;
  await page.getByLabel('Nombre del evento').fill(ownName);
  await page.getByLabel('Descripción').fill('Evento creado por el test end to end de las categorías.');
  const picker = page.getByRole('group', { name: 'Categoría' });
  await expect(picker.getByRole('button', { name: 'Otra' })).toHaveAttribute('aria-pressed', 'true');
  await picker.getByRole('button', { name: 'Arte, cultura y diseño' }).click();
  // [783-AC-01] the preview is the card of the events list, with the chosen category.
  const preview = page.locator('.ev-event-preview');
  await expect(preview.getByText('Arte, cultura y diseño')).toBeVisible();
  await expect(preview.getByText(ownName)).toBeVisible();
  await expect(preview.getByText('Participantes')).toBeVisible();
  await capture(page, 'crear-evento-categoria');
  await page.getByRole('button', { name: 'Siguiente: Fechas y cupo →' }).click();
  await page.getByRole('button', { name: 'Siguiente: Revisar →' }).click();
  await expect(page.locator('.cev-summary__item').filter({ hasText: 'Categoría' }).getByText('Arte, cultura y diseño')).toBeVisible();
  await capture(page, 'crear-evento-revision');
  await page.getByRole('button', { name: 'Crear evento', exact: true }).click();
  await expect(page).toHaveURL(/\/events\/[0-9a-f-]+\/manage$/);

  // --- The author changes the category in «Editar datos» (EVE-05) ---
  await page.getByRole('button', { name: 'Editar datos' }).click();
  const dialog = page.getByRole('dialog', { name: 'Editar datos del evento' });
  const dialogPicker = dialog.getByRole('group', { name: 'Categoría' });
  await expect(dialogPicker.getByRole('button', { name: 'Arte, cultura y diseño' })).toHaveAttribute('aria-pressed', 'true');
  await dialogPicker.getByRole('button', { name: 'Educación' }).click();
  await capture(page, 'editar-evento-categoria');
  await dialog.getByRole('button', { name: 'Guardar cambios' }).click();
  await expect(dialog).toBeHidden();

  // --- Mis eventos: pending items, then where she takes part and what she organizes (EXP-05, EXP-12) ---
  await page.goto('/my-events');
  await expect(page.getByRole('heading', { level: 2 })).toHaveText(['Tienes pendiente', 'Donde participo', 'Lo que organizo']);
  const pending = page.getByRole('list', { name: 'Tienes pendiente' });
  await expect(pending.getByText('Falta subir tu archivo')).toBeVisible();
  await expect(pending.getByText('Te toca votar')).toBeVisible();
  const part = page.getByRole('table', { name: 'Donde participo' });
  await expect(part.getByText(`Tiempo de telescopio ${tag}`)).toBeVisible();
  await expect(part.getByText('Falta tu archivo')).toBeVisible();
  const org = page.getByRole('table', { name: 'Lo que organizo' });
  const ownRow = org.getByRole('row').filter({ hasText: ownName });
  await expect(ownRow.getByText('Educación')).toBeVisible();
  await expect(ownRow.getByRole('button', { name: `Gestionar ${ownName}` })).toBeVisible();
  await capture(page, 'mis-eventos');
  expect(errors).toEqual([]);

  // --- In voting, «Editar datos» only changes the cover color: no category (EVE-E9, EVE-15) ---
  await page.evaluate(() => {
    localStorage.clear();
    sessionStorage.clear();
  });
  await page.context().clearCookies();
  await signIn(page, author.email);
  await page.goto(`/events/${grants}/manage`);
  await page.getByRole('button', { name: 'Cambiar color' }).click();
  await expect(page.getByRole('dialog')).toBeVisible();
  await expect(page.getByRole('dialog').getByRole('group', { name: 'Categoría' })).toHaveCount(0);
  expect(errors).toEqual([]);
});
