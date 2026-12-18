/**
 * Reglas de archivo de la propuesta. Iguales a las del backend
 * (`attachment_handler.go`, MAX_FILE_SIZE por defecto de 10 MB).
 */
export const ALLOWED_MIME_TYPES: readonly string[] = [
  'image/jpeg',
  'image/png',
  'image/gif',
  'image/webp',
  'application/pdf',
  'text/plain',
  'application/msword',
  'application/vnd.openxmlformats-officedocument.wordprocessingml.document',
];

export const ALLOWED_EXTENSIONS: readonly string[] = [
  'jpg',
  'jpeg',
  'png',
  'gif',
  'webp',
  'pdf',
  'txt',
  'doc',
  'docx',
];

export const MAX_FILE_BYTES = 10 * 1024 * 1024;

/** Largo máximo del nombre del archivo, en caracteres y sin los espacios de los extremos (INS-05). */
export const MAX_FILE_NAME_CHARS = 255;

/** Tipo que corresponde a cada extensión permitida (INS-13). */
const TYPE_BY_EXTENSION: Readonly<Record<string, string>> = {
  jpg: 'image/jpeg',
  jpeg: 'image/jpeg',
  png: 'image/png',
  gif: 'image/gif',
  webp: 'image/webp',
  pdf: 'application/pdf',
  txt: 'text/plain',
  doc: 'application/msword',
  docx: 'application/vnd.openxmlformats-officedocument.wordprocessingml.document',
};

export const ACCEPT_ATTRIBUTE: string = [
  ...ALLOWED_MIME_TYPES,
  ...ALLOWED_EXTENSIONS.map((e) => `.${e}`),
].join(',');

export type FileRejection = 'too_large' | 'invalid_type' | 'name_too_long' | 'multiple';

export type FileValidation = { ok: true } | { ok: false; reason: 'too_large' | 'invalid_type' | 'name_too_long' };

/**
 * Los espacios que la api quita de los extremos del nombre (Go, `strings.TrimSpace`: `unicode.IsSpace`).
 * No es `String.prototype.trim`, que además quita U+FEFF y no quita U+0085.
 */
const API_SPACE = '[\\t\\n\\v\\f\\r \\u0085\\u00A0\\u1680\\u2000-\\u200A\\u2028\\u2029\\u202F\\u205F\\u3000]';
const API_EDGE_SPACES = new RegExp(`^${API_SPACE}+|${API_SPACE}+$`, 'g');

/** El nombre sin los espacios de los extremos, exactamente como lo recorta la api (INS-05). */
export const trimLikeApi = (name: string): string => name.replace(API_EDGE_SPACES, '');

const extensionOf = (name: string): string => {
  const trimmed = trimLikeApi(name);
  const dot = trimmed.lastIndexOf('.');
  return dot < 0 ? '' : trimmed.slice(dot + 1).toLowerCase();
};

/** Caracteres (no unidades UTF-16) del nombre sin los espacios de los extremos, como los cuenta la api. */
const nameLength = (name: string): number => Array.from(trimLikeApi(name)).length;

/** El tipo se evalúa antes que el tamaño, y el tamaño antes que el nombre. Sin MIME decide la extensión. */
export const validateFile = (file: { name: string; type: string; size: number }): FileValidation => {
  const typeOk = file.type
    ? ALLOWED_MIME_TYPES.includes(file.type)
    : ALLOWED_EXTENSIONS.includes(extensionOf(file.name));
  if (!typeOk) return { ok: false, reason: 'invalid_type' };
  if (file.size > MAX_FILE_BYTES) return { ok: false, reason: 'too_large' };
  if (nameLength(file.name) > MAX_FILE_NAME_CHARS) return { ok: false, reason: 'name_too_long' };
  return { ok: true };
};

/**
 * El archivo tal como se sube: si el navegador no le dio tipo, se declara el de su extensión, porque
 * la api exige que el tipo reconocido en el contenido sea el declarado (INS-13, DEC-32).
 */
export const withDeclaredType = (file: File): File => {
  if (file.type) return file;
  const type = TYPE_BY_EXTENSION[extensionOf(file.name)];
  if (!type) return file;
  return new File([file], file.name, { type, lastModified: file.lastModified });
};

/** KB sin decimales por debajo de 1 MB; MB con un decimal. Base 1024. */
export const formatFileSize = (bytes: number, locale: string): string => {
  if (bytes < 1024 * 1024) {
    return `${new Intl.NumberFormat(locale, { maximumFractionDigits: 0 }).format(Math.round(bytes / 1024))} KB`;
  }
  const mb = bytes / (1024 * 1024);
  return `${new Intl.NumberFormat(locale, { minimumFractionDigits: 1, maximumFractionDigits: 1 }).format(mb)} MB`;
};

/** Extensión en mayúsculas ("PDF"). */
export const fileTypeLabel = (file: { name: string }): string => extensionOf(file.name).toUpperCase();
