/** @jest-environment node */
import fs from 'fs';
import path from 'path';
import YAML from 'yaml';
import { es } from './catalogs/es';
import { en } from './catalogs/en';
import { findGenderMarks, findRegionalForms, findVoseo } from './neutral-spanish';

type Tree = { [key: string]: unknown };

const flattenLeaves = (node: unknown, prefix = ''): Array<[string, string]> => {
  if (typeof node === 'string') return [[prefix, node]];
  if (node && typeof node === 'object') {
    const obj = node as Tree;
    if (obj.__plural === true) {
      return [
        [`${prefix}.one`, obj.one as string],
        [`${prefix}.other`, obj.other as string],
      ];
    }
    return Object.entries(obj).flatMap(([k, v]) => flattenLeaves(v, prefix ? `${prefix}.${k}` : k));
  }
  return [];
};

const NOT_ERROR_CODES = ['GOOGLE_CLIENT_ID'];

// Messages of the errors section that are the web's own, not an api error code.
const WEB_OWN_ERROR_KEYS = ['generic', 'network'];

const collectApiCodes = (): Set<string> => {
  const file = path.resolve(__dirname, '../../../../_jflow/apis/api.openapi.yaml');
  const doc = YAML.parse(fs.readFileSync(file, 'utf8'));
  const codes = new Set<string>();
  const scan = (description: unknown) => {
    if (typeof description !== 'string') return;
    (description.match(/`[A-Z][A-Z0-9_]+`/g) ?? []).forEach((m) => codes.add(m.slice(1, -1)));
  };
  for (const operations of Object.values(doc.paths as Record<string, Tree>)) {
    for (const op of Object.values(operations as Record<string, Tree>)) {
      const responses = (op && (op.responses as Tree)) || {};
      for (const [status, response] of Object.entries(responses as Record<string, Tree>)) {
        if (Number(status) < 400) continue;
        let resolved = response;
        if (typeof response.$ref === 'string') {
          resolved = doc.components.responses[response.$ref.split('/').pop() as string];
        }
        scan(resolved.description);
      }
    }
  }
  (doc.components.schemas.MiddlewareError.properties.error.enum as string[]).forEach((c) => codes.add(c));
  NOT_ERROR_CODES.forEach((c) => codes.delete(c));
  return codes;
};

describe('catálogo', () => {
  it('TS-23: cubre todos los códigos de api.yaml', () => {
    const codes = collectApiCodes();
    expect(codes.size).toBe(120);
    ['EVENT_NOT_FOUND', 'UNAUTHORIZED', 'FORBIDDEN', 'INSUFFICIENT_ATTACHMENTS'].forEach((c) =>
      expect(codes.has(c)).toBe(true)
    );
    for (const catalog of [es, en]) {
      const errors = catalog.errors as Record<string, string>;
      for (const code of Array.from(codes)) {
        expect(typeof errors[code]).toBe('string');
        expect(errors[code].length).toBeGreaterThan(0);
        expect(errors[code]).not.toBe(code);
      }
      expect(errors.generic).toBeTruthy();
      expect(errors.network).toBeTruthy();
    }
  });

  it('[743-AC-01] the errors section has no message for a code the api contract does not have', () => {
    const codes = collectApiCodes();
    for (const catalog of [es, en]) {
      const extra = Object.keys(catalog.errors).filter(
        (key) => !codes.has(key) && !WEB_OWN_ERROR_KEYS.includes(key)
      );
      expect(extra).toEqual([]);
    }
  });

  it('TS-24: códigos de dominio traducidos', () => {
    // Los códigos de avance de etapa que muestran los diálogos de la gestión (S-016).
    const issues = [
      'INVALID_TRANSITION',
      'MISSING_ESTIMATED_DATE',
      'INVALID_ESTIMATED_DATE',
      'INSUFFICIENT_ATTACHMENTS',
    ];
    issues.forEach((code) => {
      expect(Object.keys(es.errors)).toContain(code);
      expect(Object.keys(en.errors)).toContain(code);
    });
  });

  it('TS-25: el catálogo es no tiene voseo', () => {
    const offenders = flattenLeaves(es).flatMap(([key, text]) =>
      findVoseo(text).map((form) => `${key}: "${form}"`)
    );
    expect(offenders).toEqual([]);
  });

  it('[DEC-08] the es catalog says «inscrito», not the regional «inscripto»', () => {
    const offenders = flattenLeaves(es).flatMap(([key, text]) =>
      findRegionalForms(text).map((form) => `${key}: "${form}"`)
    );
    expect(offenders).toEqual([]);
  });

  it('TS-27: el catálogo es no tiene marcas de género', () => {
    const offenders = flattenLeaves(es).flatMap(([key, text]) =>
      findGenderMarks(text).map((mark) => `${key}: "${mark}"`)
    );
    expect(offenders).toEqual([]);
  });

  it('TS-7: namespace auth neutro y con los ejemplos de CA-13', () => {
    expect(es.auth.login.noAccount).toBe('¿No tienes cuenta?');
    expect(es.auth.login.createOne).toBe('Crea una gratis');
    expect(es.auth.login.brandTitle).toBe('Vuelve a donde dejaste tus eventos.');
    expect(es.auth.completeProfile.title).toBe('Elige tu nombre');
    expect(en.auth.login.createOne).toBe('Create one for free');
    const leaves = flattenLeaves(es.auth);
    expect(leaves.length).toBe(94);
    leaves.forEach(([key, text]) => {
      expect(findVoseo(text)).toEqual([]);
      expect(findGenderMarks(text)).toEqual([]);
      expect(key).toBeTruthy();
    });
  });

  it('TS-62: namespaces de eventos neutros y sin voseo', () => {
    for (const ns of [es.home, es.events, es.myEvents]) {
      const leaves = flattenLeaves(ns);
      expect(leaves.length).toBeGreaterThan(0);
      leaves.forEach(([, text]) => {
        expect(findVoseo(text)).toEqual([]);
        expect(findGenderMarks(text)).toEqual([]);
      });
    }
    expect(es.common.retry).toBe('Reintentar');
    expect(es.myEvents.organizingEmpty).toBe('Todavía no has organizado ningún evento.');
    expect(en.myEvents.organizingEmpty).toBe("You haven't organized any events yet.");
  });

  it('[581-AC-01] voting texts ask for the community order and explain the reward, not personal taste nor vote weight', () => {
    const misleading = [
      /te parece mejor/i,
      /pesan? (más|menos)/i,
      /más influye/i,
      /honest/i,
      /think is best/i,
      /carry more weight/i,
      /weighs? (more|less)/i,
      /more it influences/i,
    ];
    const offenders = [...flattenLeaves(es), ...flattenLeaves(en)].filter(([, text]) =>
      misleading.some((pattern) => pattern.test(text))
    );
    expect(offenders).toEqual([]);

    expect(es.eventDetail.nextStep.vote.text).toMatch(/como crees que lo haría la comunidad/);
    expect(en.eventDetail.nextStep.vote.text).toMatch(/as you think the community would/);
    for (const text of [es.eventDetail.nextStep.vote.text, es.eventDetail.howVoteCounts.text]) {
      expect(text).toMatch(/tu propuesta/);
      expect(text).toMatch(/sube|gana/);
      expect(text).toMatch(/baja|pierde/);
    }
    expect(es.eventDetail.howVoteCounts.text).toMatch(/queda donde está/);
  });

  it('[RES-04] the results note states every outcome of the adjustment, sanction included', () => {
    expect(es.results.adjustmentNote).toMatch(/gana unos puestos/);
    expect(es.results.adjustmentNote).toMatch(/se alejó mucho los pierde/);
    expect(es.results.adjustmentNote).toMatch(/el resto queda donde está/);
    expect(es.results.adjustmentNote).toMatch(/quien no completó su evaluación, que queda fuera del ranking o baja según la sanción/);
    expect(en.results.adjustmentNote).toMatch(/the rest stay where they are/);
    expect(en.results.adjustmentNote).toMatch(/didn't complete their review, which is left out of the ranking or moves down/);
  });

  it('es y en tienen las mismas hojas', () => {
    expect(flattenLeaves(en).map(([k]) => k)).toEqual(flattenLeaves(es).map(([k]) => k));
  });
});
