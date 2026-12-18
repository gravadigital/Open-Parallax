/**
 * Formas de voseo rioplatense que no deben aparecer en el catálogo `es` ni en los documentos para
 * personas (español neutro).
 */
export const VOSEO_FORMS: readonly string[] = [
  'vos', 'sos', 'podés', 'querés', 'tenés', 'sabés', 'hacés', 'organizás', 'participás',
  'elegí', 'subí', 'ordená', 'inscribite', 'iniciá', 'creá', 'compartí', 'probá', 'intentá',
  'volvé', 'mirá', 'hacé', 'tocá', 'revisá', 'ingresá', 'escribí', 'completá', 'usá', 'cerrá',
  'abrí', 'enviá', 'pedí', 'seguí', 'andá', 'fijate', 'acordate', 'ignorá', 'comunicate',
  'pasá', 'commiteá', 'mergeá', 'tagueá', 'corré', 'ejecutá',
  // Imperatives with a pronoun lose the accent in voseo: «pegalo», not «pégalo».
  'pegalo', 'copialo', 'mandalo', 'compartilo', 'subilo', 'descargalo', 'registrate', 'anotate',
  'sumate',
];

/**
 * Rioplatense words that are not voseo but have a neutral form the catalog uses instead
 * («inscrito», not «inscripto»).
 */
export const REGIONAL_FORMS: readonly string[] = ['inscripto', 'inscriptos', 'inscripta', 'inscriptas'];

const LETTER = 'A-Za-zÁÉÍÓÚÜÑáéíóúüñ';

const wordRegex = (word: string): RegExp =>
  new RegExp(`(?<![${LETTER}])${word}(?![${LETTER}])`, 'i');

const VOSEO_REGEXES = VOSEO_FORMS.map((form) => ({ form, regex: wordRegex(form) }));

export const findVoseo = (text: string): string[] =>
  VOSEO_REGEXES.filter(({ regex }) => regex.test(text)).map(({ form }) => form);

const REGIONAL_REGEXES = REGIONAL_FORMS.map((form) => ({ form, regex: wordRegex(form) }));

export const findRegionalForms = (text: string): string[] =>
  REGIONAL_REGEXES.filter(({ regex }) => regex.test(text)).map(({ form }) => form);

const GENDER_PATTERNS: readonly RegExp[] = [
  /\b\w+(?:o\/a|a\/o|os\/as|as\/os)\b/gi,
  // `l@s`, `tod@s`; no las direcciones de email (`nombre@correo.com`).
  /\w@(?![\w-]+\.\w)\w/g,
  /\b(?:todxs|inscriptxs|participantxs)\b/gi,
];

export const findGenderMarks = (text: string): string[] =>
  GENDER_PATTERNS.flatMap((pattern) => text.match(pattern) ?? []);
