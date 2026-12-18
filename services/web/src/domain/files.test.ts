import {
  ALLOWED_MIME_TYPES,
  ALLOWED_EXTENSIONS,
  MAX_FILE_BYTES,
  ACCEPT_ATTRIBUTE,
  validateFile,
  withDeclaredType,
  MAX_FILE_NAME_CHARS,
  formatFileSize,
  fileTypeLabel,
  trimLikeApi,
} from './files';

describe('files', () => {
  it('TS-75: tamaño', () => {
    expect(validateFile({ name: 'a.pdf', type: 'application/pdf', size: 10485760 })).toEqual({ ok: true });
    expect(validateFile({ name: 'a.pdf', type: 'application/pdf', size: 10485761 })).toEqual({
      ok: false,
      reason: 'too_large',
    });
  });

  it('TS-76: tipo', () => {
    expect(validateFile({ name: 'a.svg', type: 'image/svg+xml', size: 10 })).toEqual({
      ok: false,
      reason: 'invalid_type',
    });
    expect(validateFile({ name: 'notas.docx', type: '', size: 10 })).toEqual({ ok: true });
    expect(validateFile({ name: 'x.exe', type: '', size: 10 })).toEqual({
      ok: false,
      reason: 'invalid_type',
    });
    expect(validateFile({ name: 'grande.exe', type: 'application/x-msdownload', size: 20000000 })).toEqual({
      ok: false,
      reason: 'invalid_type',
    });
  });

  it('TS-77: constantes iguales al backend', () => {
    expect(ALLOWED_MIME_TYPES).toEqual([
      'image/jpeg',
      'image/png',
      'image/gif',
      'image/webp',
      'application/pdf',
      'text/plain',
      'application/msword',
      'application/vnd.openxmlformats-officedocument.wordprocessingml.document',
    ]);
    expect(ALLOWED_EXTENSIONS).toEqual(['jpg', 'jpeg', 'png', 'gif', 'webp', 'pdf', 'txt', 'doc', 'docx']);
    expect(MAX_FILE_BYTES).toBe(10485760);
    const parts = ACCEPT_ATTRIBUTE.split(',');
    ALLOWED_MIME_TYPES.forEach((m) => expect(parts).toContain(m));
    ALLOWED_EXTENSIONS.forEach((e) => expect(parts).toContain(`.${e}`));
  });

  it('TS-78: formato', () => {
    expect(formatFileSize(2516582, 'es')).toBe('2,4 MB');
    expect(formatFileSize(2516582, 'en')).toBe('2.4 MB');
    expect(formatFileSize(512000, 'es')).toBe('500 KB');
    expect(fileTypeLabel({ name: 'Propuesta.final.PDF' })).toBe('PDF');
  });

  it('[INS-E11] a name of more than 255 characters, without its surrounding spaces, is rejected', () => {
    expect(MAX_FILE_NAME_CHARS).toBe(255);
    // Two-byte letters: the limit counts characters, not bytes.
    const name255 = `${'ñ'.repeat(251)}.pdf`;
    expect(validateFile({ name: `  ${name255} `, type: 'application/pdf', size: 10 })).toEqual({ ok: true });
    expect(validateFile({ name: `${'ñ'.repeat(252)}.pdf`, type: 'application/pdf', size: 10 })).toEqual({
      ok: false,
      reason: 'name_too_long',
    });
    // An astral character is one character, though it is two UTF-16 units.
    expect(validateFile({ name: `${'😀'.repeat(251)}.pdf`, type: 'application/pdf', size: 10 })).toEqual({ ok: true });
  });

  it('[INS-05] the name is trimmed exactly as the api trims it (Go unicode.IsSpace): U+0085 yes, U+FEFF no', () => {
    expect(trimLikeApi('\u0085\u00A0\t propuesta.pdf \u3000\u2028\r\n')).toBe('propuesta.pdf');
    expect(trimLikeApi('\uFEFFpropuesta.pdf\uFEFF')).toBe('\uFEFFpropuesta.pdf\uFEFF');
    expect(trimLikeApi('mi propuesta.pdf')).toBe('mi propuesta.pdf');
  });

  it('[INS-E11] at the 255 limit, U+0085 at the edges does not count and U+FEFF does, as in the api', () => {
    const name255 = `${'a'.repeat(251)}.pdf`;
    expect(validateFile({ name: `\u0085${name255}`, type: 'application/pdf', size: 10 })).toEqual({ ok: true });
    expect(validateFile({ name: `\uFEFF${name255}`, type: 'application/pdf', size: 10 })).toEqual({
      ok: false,
      reason: 'name_too_long',
    });
  });

  it('[INS-E11] the type is checked before the size, and the size before the name', () => {
    const longName = `${'a'.repeat(252)}.exe`;
    expect(validateFile({ name: longName, type: 'application/x-msdownload', size: 10 })).toEqual({
      ok: false,
      reason: 'invalid_type',
    });
    expect(validateFile({ name: `${'a'.repeat(252)}.pdf`, type: 'application/pdf', size: 10485761 })).toEqual({
      ok: false,
      reason: 'too_large',
    });
  });

  it('[INS-13] a file the browser gives no type is declared with the type of its extension', () => {
    const cases: Array<[string, string]> = [
      ['foto.jpg', 'image/jpeg'],
      ['foto.JPEG', 'image/jpeg'],
      ['foto.png', 'image/png'],
      ['anim.gif', 'image/gif'],
      ['foto.webp', 'image/webp'],
      ['informe.pdf', 'application/pdf'],
      ['notas.txt', 'text/plain'],
      ['viejo.doc', 'application/msword'],
      ['propuesta.docx', 'application/vnd.openxmlformats-officedocument.wordprocessingml.document'],
      ['con espacio.docx ', 'application/vnd.openxmlformats-officedocument.wordprocessingml.document'],
    ];
    cases.forEach(([name, type]) => {
      const declared = withDeclaredType(new File(['x'], name, { type: '' }));
      expect(declared.type).toBe(type);
      expect(declared.name).toBe(name);
      expect(declared.size).toBe(1);
    });
  });

  it('[INS-13] a file that already has a type is sent as it is', () => {
    const file = new File(['x'], 'informe.pdf', { type: 'application/pdf' });
    expect(withDeclaredType(file)).toBe(file);
  });
});
