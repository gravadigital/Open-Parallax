import { findGenderMarks, findRegionalForms, findVoseo } from './neutral-spanish';

describe('neutral-spanish', () => {
  it('TS-26: el detector de voseo detecta', () => {
    expect(findVoseo('¿Querés participar?')).toEqual(['querés']);
    expect(findVoseo('Podés subir tu archivo')).toEqual(['podés']);
    expect(findVoseo('Iniciá sesión')).toEqual(['iniciá']);
    expect(findVoseo('¿Quieres participar?')).toEqual([]);
    expect(findVoseo('Además, después')).toEqual([]);
  });

  it('TS-27: findGenderMarks', () => {
    expect(findGenderMarks('inscripto/a')).toEqual(['inscripto/a']);
    expect(findGenderMarks('todxs')).toEqual(['todxs']);
    expect(findGenderMarks('Inscritos en el evento')).toEqual([]);
  });

  it('[DEC-08] the voseo detector finds imperatives with a pronoun, not their neutral form', () => {
    expect(findVoseo('Pegalo en el chat de Instagram')).toEqual(['pegalo']);
    expect(findVoseo('Si tienes preguntas, comunicate con el organizador')).toEqual(['comunicate']);
    expect(findVoseo('Pégalo en el chat de Instagram')).toEqual([]);
    expect(findVoseo('comunícate con el organizador')).toEqual([]);
  });

  it('[729-AC-01] the voseo detector finds the release guide imperatives, not their neutral form', () => {
    expect(findVoseo('Después pasá las entradas, commiteá en dev, mergeá a main y tagueá')).toEqual([
      'pasá',
      'commiteá',
      'mergeá',
      'tagueá',
    ]);
    expect(findVoseo('Después pasa las entradas, haz commit en dev, fusiona en main y crea el tag')).toEqual([]);
  });

  it('[DEC-08] the detector finds «inscripto» and its forms, not the neutral «inscrito»', () => {
    expect(findRegionalForms('Ver inscriptos')).toEqual(['inscriptos']);
    expect(findRegionalForms('1 inscripto no subió su propuesta')).toEqual(['inscripto']);
    expect(findRegionalForms('Inscripta en el evento')).toEqual(['inscripta']);
    expect(findRegionalForms('Ver inscritos')).toEqual([]);
    expect(findRegionalForms('Inscripción abierta')).toEqual([]);
  });
});
