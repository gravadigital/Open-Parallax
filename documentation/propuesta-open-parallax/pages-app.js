/* Open Parallax · flujos de participante y organizador */

const EV = EVENTS[0];
const crumbs = (items) => `<nav class="crumbs" aria-label="${L('Ruta', 'Breadcrumb')}">${items.map(([h, t], i) => (h ? `<a href="#${h}">${t}</a>` : `<span style="color:#fff">${t}</span>`) + (i < items.length - 1 ? '<span>/</span>' : '')).join('')}</nav>`;
const protoBar = (txt, ctrls = '') => `<div class="proto"><b>${L('MAQUETA', 'MOCKUP')}</b><span>${txt}</span>${ctrls}</div>`;

function evBand(title, opts = {}) {
  const st = opts.stage || 'vot';
  return `<section class="band ${opts.overlap ? 'phead' : 'phead-sm'}"><div class="wrap">
    ${crumbs([['eventos', L('Eventos', 'Events')], ...(opts.sub ? [['evento', L(EV.name, EV.nameEn)], [null, opts.sub]] : [[null, L(EV.name, EV.nameEn)]])])}
    ${opts.proto || ''}
    <div style="display:flex;gap:10px;align-items:center;flex-wrap:wrap;margin-bottom:14px">${pill(st)}</div>
    <h1 class="t-h1" style="font-size:clamp(28px,3.4vw,40px);max-width:24ch">${title}</h1>
    <div class="meta"><span>${L('Organiza', 'Organizer')} <b>${EV.org}</b></span><span><b>${EV.n}</b> ${L('participantes', 'participants')}</span>${opts.voted ? `<span><b>127</b> ${L('personas votaron', 'people voted')}</span>` : `<span>${L('Cada uno lee', 'Each person reads')} <b>${EV.k} ${L('propuestas', 'proposals')}</b></span>`}</div>
  </div></section>`;
}

/* Etapas del evento en lenguaje simple */
function stagesOf() {
  return [
    [L('Creación', 'Setup'), L('El organizador armó el evento', 'The organizer set up the event'), '2 nov'],
    [L('Participación', 'Submissions'), L('Cada participante sube su propuesta', 'Each participant uploads a proposal'), L('hasta el 23 nov', 'until 23 Nov')],
    [L('Votación', 'Voting'), L('Cada uno ordena las que le tocaron', 'Each person ranks the ones they got'), L('hasta el 14 dic', 'until 14 Dec')],
    [L('Resultados', 'Results'), L('Se publica el ranking final', 'The final ranking is published'), '15 dic'],
  ];
}
function stepper(idx) {
  return `<div class="stepper">${stagesOf().map(([n, d, w], i) => `<div class="sp ${i < idx ? 'done' : i === idx ? 'now' : ''}"><span class="n">${i < idx ? '✓' : i + 1}</span>${i === idx ? `<span class="here">${L('Estás acá', 'You are here')}</span>` : ''}<b>${n}</b><span>${d}</span><span style="font-weight:600;color:${i === idx ? 'var(--v700)' : 'var(--muted)'}">${w}</span></div>`).join('')}</div>`;
}

/* ── DETALLE DE EVENTO ── */
ROUTES.evento = function () {
  const st = S.stage;
  const res = st === 'resultados';
  const idx = { participacion: 1, votacion: 2, resultados: 4 }[st];
  const code = { participacion: 'part', votacion: 'vot', resultados: 'res' }[st];
  const ctrls = `<div class="tabs" role="group">${[['participacion', L('Participación', 'Submissions')], ['votacion', L('Votación', 'Voting')], ['resultados', L('Resultados', 'Results')]].map(([k, t]) => `<button data-act="stage" data-v="${k}" aria-pressed="${st === k}">${t}</button>`).join('')}</div>`;
  const about = `<div class="card pad-l" style="display:grid;gap:14px">
          <h2 class="t-h3">${L('Sobre esta convocatoria', 'About this call')}</h2>
          <p>${L('Asignación anual de tiempo de observación del telescopio de 2,15 m. Este año hay 34 noches disponibles entre marzo y agosto de 2027.', 'Annual allocation of observing time on the 2.15 m telescope. This year there are 34 nights available between March and August 2027.')}</p>
          <p>${L('Pueden participar equipos de cualquier institución. Las propuestas mejor ubicadas en el ranking reciben noches, en orden, hasta completar las 34.', 'Teams from any institution can take part. The best-ranked proposals receive nights, in order, until all 34 are assigned.')}</p>
          ${res ? '' : `<div><div class="lbl" style="margin-bottom:8px">${L('Qué se tiene en cuenta', 'What is considered')}</div><ul style="margin:0;padding-left:20px;display:grid;gap:6px"><li>${L('Interés científico y claridad de los objetivos.', 'Scientific interest and clear goals.')}</li><li>${L('Que se pueda hacer con este telescopio.', 'That it can be done with this telescope.')}</li><li>${L('Que el tiempo pedido esté justificado.', 'That the requested time is justified.')}</li></ul></div>`}
        </div>`;
  const rules = `<div class="card pad-l">
          <h2 class="t-h3" style="margin-bottom:6px">${L('Lo que tenés que saber', 'What you need to know')}</h2>
          <div class="rules">${rulesList().map(([i, t, d]) => `<div class="rule">${ic(i)}<div><b>${t}</b><span class="t-sm sec-c">${d}</span></div></div>`).join('')}</div>
        </div>`;
  const share = `<div class="card pad" style="display:grid;gap:10px"><div class="lbl">${L('Compartir este evento', 'Share this event')}</div><div style="display:flex;gap:8px"><input class="inp" id="shareurl" readonly value="openparallax/e/${EV.id}" style="font-size:14px;min-height:42px"><button class="btn btn-o btn-sm" data-act="copy" style="min-height:42px" aria-label="${L('Copiar enlace', 'Copy link')}">${ic('link', 'ic-sm')}</button></div></div>`;
  return `${evBand(L(EV.name, EV.nameEn), { overlap: true, stage: code, proto: protoBar(L('Ver el evento en la etapa:', 'View the event at stage:'), ctrls), voted: res })}
  <section style="padding-bottom:88px"><div class="wrap" style="display:grid;gap:32px">
    <div class="card overlap pad" style="box-shadow:var(--sh1)">${res ? `<div style="display:flex;justify-content:space-between;align-items:center;gap:16px 32px;flex-wrap:wrap"><div style="display:flex;align-items:center;gap:12px"><span style="color:var(--ok)">${ic('check')}</span><b style="color:var(--ink)">${L('Evento finalizado · ranking publicado el 15 dic', 'Event finished · ranking published on 15 Dec')}</b></div><div style="display:flex;gap:28px;flex-wrap:wrap">${[['128', L('propuestas', 'proposals')], ['127', L('votaron', 'voted')]].map(([v, k]) => `<div><b style="color:var(--ink);font-size:20px;font-weight:800">${v}</b> <span class="t-sm muted">${k}</span></div>`).join('')}</div></div>` : stepper(idx)}</div>
    <div class="two ${res ? '' : 'act-first'}">
      <div style="display:grid;gap:28px">${res ? rankingCard() + about : about + rules}</div>
      <aside class="sticky" style="display:grid;gap:16px">${res ? resultsAside() : actionCard(st)}${share}</aside>
    </div>
  </div></section>`;
};
ROUTES.resultados = function () { S.stage = 'resultados'; return ROUTES.evento(); };

function rankingCard() {
  const rows = RESULTS.map(([c, s], i) => `<div class="res-row ${i < 3 ? 'top' : ''}"><span class="p">${i + 1}</span><div style="min-width:0"><div class="vt">${rt(c)}</div><div class="bar" style="max-width:260px;margin-top:8px"><b style="width:${s * 100}%"></b></div></div><span class="r">${num(s, 2)}</span></div>`).join('');
  return `<div class="card" style="overflow:hidden">
    <div class="pad-l" style="padding-bottom:18px;display:grid;gap:6px"><p class="eyebrow">${L('Resultados', 'Results')}</p><h2 class="t-h2">${L('Ranking final', 'Final ranking')}</h2><p class="t-sm sec-c">${L('Ordenadas por puntaje, de 0 a 1.', 'Sorted by score, from 0 to 1.')}</p></div>
    <div class="res-row hd"><span>${L('Pos.', 'Rank')}</span><span>${L('Propuesta', 'Proposal')}</span><span class="r">${L('Puntaje', 'Score')}</span></div>
    ${rows}
    <div style="padding:16px 20px"><button class="btn btn-t" data-act="toast" data-msg="soon">${L('Ver las 128 propuestas', 'See all 128 proposals')} →</button></div>
  </div>`;
}
function resultsAside() {
  return `<div class="card pad now-card" style="display:grid;gap:8px"><div class="lbl">${L('Tu propuesta', 'Your proposal')}</div><div class="big">14º</div><p class="t-sm sec-c">${L('de 128 propuestas.', 'of 128 proposals.')}</p></div>
  <div class="card pad" style="display:grid;gap:12px">
    <div class="lbl">${L('¿Cómo se calculó?', 'How was it calculated?')}</div>
    <p class="t-sm sec-c">${L('Cada propuesta sumó puntos según el lugar en que la pusieron las personas que la leyeron. El puntaje va de 0 a 1.', 'Each proposal earned points based on where its readers ranked it. The score goes from 0 to 1.')}</p>
    <a class="btn btn-t" href="#como-funciona">${L('Ver explicación completa', 'See full explanation')} →</a>
  </div>`;
}

function rulesList() {
  return [
    ['users', L('Si participás, también evaluás', 'If you take part, you also review'), L('Vas a leer y ordenar 6 propuestas de otros participantes.', 'You’ll read and rank 6 proposals from other participants.')],
    ['shield', L('Nunca te toca la tuya', 'You never get your own'), L('Las que leés son siempre de otros participantes.', 'The ones you read always belong to other participants.')],
    ['doc', L('Formato', 'Format'), L('Un PDF de hasta 20 páginas.', 'One PDF of up to 20 pages.')],
  ];
}
function actionCard(st) {
  if (st === 'participacion') return `<div class="card pad now-card" style="display:grid;gap:14px">
    <div class="lbl" style="color:var(--ok)">${L('Inscripción abierta', 'Open for entries')}</div>
    <div><div class="big">22</div><div class="t-sm sec-c" style="margin-top:4px">${L('lugares disponibles de 150', 'spots left out of 150')}</div><div class="bar" style="margin-top:12px"><b style="width:85%"></b></div></div>
    <a class="btn btn-p btn-lg" href="#participar">${L('Participar', 'Take part')}</a>
    <p class="t-xs muted">${L('Cierra el 23 nov. Después, del 24 nov al 14 dic, vas a leer y ordenar 6 propuestas de otros.', 'Closes 23 Nov. Then, from 24 Nov to 14 Dec, you’ll read and rank 6 proposals from others.')}</p></div>`;
  if (st === 'resultados') return `<div class="card pad now-card" style="display:grid;gap:14px">
    <div class="lbl">${L('Ya hay resultados', 'Results are out')}</div>
    <p style="color:var(--ink);font-size:17px">${L('Tu propuesta quedó en el puesto <b>14</b> de 128.', 'Your proposal ranked <b>14</b> of 128.')}</p>
    <a class="btn btn-p btn-lg" href="#resultados">${L('Ver el ranking', 'See the ranking')}</a></div>`;
  const read = S.vote.read.length;
  if (S.vote.sent) return `<div class="card pad now-card" style="display:grid;gap:14px"><div class="lbl" style="color:var(--ok)">${L('Ya votaste', 'You’ve voted')}</div><p class="t-sm">${L('Podés cambiar tu orden hasta el 14 dic. El ranking se publica el 15 dic.', 'You can change your order until 14 Dec. The ranking is published on 15 Dec.')}</p><a class="btn btn-o" href="#votar">${L('Ver o cambiar mi voto', 'View or change my vote')}</a></div>`;
  return `<div class="card pad now-card" style="display:grid;gap:14px">
    <div class="lbl" style="color:var(--v700)">${L('Qué tenés que hacer ahora', 'What to do now')}</div>
    <p style="color:var(--ink);font-size:17px;font-weight:600">${L('Leer y ordenar las 6 propuestas que te tocaron', 'Read and rank the 6 proposals you got')}</p>
    <div><div style="display:flex;justify-content:space-between;font-size:14px"><span class="muted">${L('Leíste', 'Read')}</span><b style="color:var(--ink)">${read} ${L('de', 'of')} 6</b></div><div class="bar" style="margin-top:8px"><b style="width:${(read / 6) * 100}%"></b></div></div>
    <a class="btn btn-p btn-lg" href="#votar">${read ? L('Continuar', 'Continue') : L('Empezar', 'Start')}</a>
    <p class="t-xs" style="color:var(--warn);font-weight:600">${L('Tenés hasta el 14 dic · faltan 8 días', 'You have until 14 Dec · 8 days left')}</p></div>`;
}
ACTS.stage = (el) => { S.stage = el.dataset.v; render(); };
ACTS.copy = () => { const v = document.getElementById('shareurl'); try { navigator.clipboard.writeText(v.value).then(() => toast(TOASTS.copied()), () => v.select()); } catch (e) { v.select(); } };

/* ── ENVIAR PROPUESTA ── */
ROUTES.participar = function () {
  S.stage = 'participacion';
  const P = S.part;
  if (P.sent) return `${evBand(L('Recibimos tu propuesta', 'We got your proposal'), { sub: L('Participar', 'Take part'), stage: 'part' })}
  <section class="sec" style="padding-top:40px"><div class="wrap" style="max-width:820px"><div class="card pad-l" style="display:grid;gap:22px">
    <div class="note ok">${ic('check')}<span>${L('Tu propuesta <b>“Espectroscopía de cometas”</b> quedó enviada.', 'Your proposal <b>“Comet spectroscopy”</b> has been submitted.')}</span></div>
    <h2 class="t-h3">${L('Qué sigue', 'What’s next')}</h2>
    <div class="flow">${[
      [L('Hasta el 23 nov', 'Until 23 Nov'), L('Podés editar tu propuesta', 'You can edit your proposal')],
      [L('24 nov', '24 Nov'), L('Te llegan 6 propuestas de otros para leer. Te avisamos por correo.', 'You receive 6 proposals from others to read. We’ll email you.')],
      [L('Hasta el 14 dic', 'Until 14 Dec'), L('Las ordenás de la que más te convence a la que menos.', 'You rank them from the one you like most to the least.')],
      [L('15 dic', '15 Dec'), L('Se publica el ranking final.', 'The final ranking is published.')],
    ].map(([w, t], i) => `<div class="flow-item" style="grid-template-columns:44px minmax(0,1fr);padding:16px 0"><span class="flow-n" style="width:36px;height:36px;font-size:15px">${i + 1}</span><div><div class="when">${w}</div><p style="color:var(--ink);font-weight:600">${t}</p></div></div>`).join('')}</div>
    <div style="display:flex;gap:10px;flex-wrap:wrap"><a class="btn btn-p" href="#panel">${L('Ir a mi espacio', 'Go to my space')}</a><button class="btn btn-o" data-act="partEdit">${L('Editar propuesta', 'Edit proposal')}</button></div>
  </div></div></section>`;
  return `${evBand(L('Enviar tu propuesta', 'Submit your proposal'), { sub: L('Participar', 'Take part'), stage: 'part' })}
  <section class="sec" style="padding-top:40px"><div class="wrap two">
    <form class="card pad-l form" data-submit="partSend">
      <div class="field"><label class="lbl" for="ptitle">${L('Título', 'Title')}</label><input class="inp" id="ptitle" required placeholder="${L('Ej.: Espectroscopía de cometas', 'E.g. Comet spectroscopy')}"></div>
      <div class="field"><label class="lbl" for="pabs">${L('Resumen', 'Summary')}</label><textarea class="inp" id="pabs" required maxlength="1500" placeholder="${L('Qué querés hacer y por qué.', 'What you want to do and why.')}"></textarea><span class="hint">${L('Es lo primero que van a leer quienes evalúen tu propuesta.', 'It’s the first thing your reviewers will read.')}</span></div>
      <div class="field"><span class="lbl">${L('Documento', 'Document')}</span><div id="dropbox">${dropBox()}</div></div>
      <label class="check card" style="padding:18px;border-color:${P.commit ? 'var(--v500)' : 'var(--g200)'};background:${P.commit ? 'var(--v50)' : '#fff'}"><input type="checkbox" data-ch="commit" ${P.commit ? 'checked' : ''}><span><b style="color:var(--ink)">${L('Entiendo que también voy a evaluar', 'I understand I will also review')}</b><br><span class="t-sm sec-c">${L('Entre el 24 nov y el 14 dic voy a leer y ordenar 6 propuestas de otros participantes.', 'Between 24 Nov and 14 Dec I’ll read and rank 6 proposals from other participants.')}</span></span></label>
      <div style="display:flex;gap:10px;flex-wrap:wrap;align-items:center"><button class="btn btn-p btn-lg" type="submit" id="psend" ${P.commit && P.file ? '' : 'disabled'}>${L('Enviar propuesta', 'Submit proposal')}</button><button type="button" class="btn btn-o" data-act="toast" data-msg="draft">${L('Guardar borrador', 'Save draft')}</button></div>
      <span class="hint" id="phint">${partHint()}</span>
    </form>
    <aside class="sticky" style="display:grid;gap:16px">
      <div class="card pad" style="display:grid;gap:4px"><div class="lbl" style="margin-bottom:6px">${L('Antes de enviar', 'Before you submit')}</div>
        <div class="rules">${rulesList().slice(1).map(([i, t, d]) => `<div class="rule" style="padding:12px 0">${ic(i, 'ic-sm')}<div><b style="font-size:14px">${t}</b><span class="t-xs sec-c">${d}</span></div></div>`).join('')}</div></div>
      <div class="note">${ic('clock')}<span>${L('Podés editar tu propuesta hasta el 23 nov.', 'You can edit your proposal until 23 Nov.')}</span></div>
    </aside>
  </div></section>`;
};
const partHint = () => (!S.part.file ? L('Falta subir el documento.', 'Upload the document to continue.') : !S.part.commit ? L('Falta marcar que también vas a evaluar.', 'Tick that you’ll also review to continue.') : '');
const dropBox = () => (S.part.file
  ? `<button type="button" class="drop" data-act="partFile" style="border-style:solid;border-color:var(--ok-b);background:var(--ok-bg)"><span style="color:var(--ok)">${ic('check')}</span><b style="color:var(--ink)">propuesta-cometas.pdf</b><span class="hint">2,4 MB · 14 ${L('páginas', 'pages')}</span></button>`
  : `<button type="button" class="drop" data-act="partFile">${ic('upload')}<b style="color:var(--ink)">${L('Subir PDF', 'Upload PDF')}</b><span class="hint">${L('Hasta 20 páginas.', 'Up to 20 pages.')}</span></button>`);
function partState() { const b = document.getElementById('psend'); if (b) b.disabled = !(S.part.commit && S.part.file); const h = document.getElementById('phint'); if (h) h.textContent = partHint(); }
ACTS.partFile = () => { S.part.file = true; document.getElementById('dropbox').innerHTML = dropBox(); partState(); };
INPUTS.commit = (el) => { S.part.commit = el.checked; const l = el.closest('label'); l.style.borderColor = el.checked ? 'var(--v500)' : 'var(--g200)'; l.style.background = el.checked ? 'var(--v50)' : '#fff'; partState(); };
ACTS.partSend = () => { S.part.sent = true; render(); window.scrollTo({ top: 0 }); };
ACTS.partEdit = () => { S.part.sent = false; render(); };

/* ── VOTAR ── */
ROUTES.votar = function () {
  S.stage = 'votacion';
  const V = S.vote;
  const active = V.order.filter((c) => !V.conf.includes(c));
  const unread = active.filter((c) => !V.read.includes(c)).length;
  if (V.sent) return `${evBand(L('¡Gracias! Tu voto quedó guardado', 'Thanks! Your vote is saved'), { sub: L('Votar', 'Vote') })}
  <section class="sec" style="padding-top:40px"><div class="wrap two">
    <div class="card pad-l" style="display:grid;gap:18px">
      <h2 class="t-h3">${L('Así ordenaste', 'Your order')}</h2>
      <ol class="vlist">${active.map((c, i) => `<li class="vitem" style="grid-template-columns:40px minmax(0,1fr);padding-left:14px"><span class="pos">${i + 1}</span><div class="vt">${pt(c)}</div></li>`).join('')}</ol>
      <div style="display:flex;gap:10px;flex-wrap:wrap"><button class="btn btn-o" data-act="voteEdit">${L('Cambiar mi orden', 'Change my order')}</button><a class="btn btn-p" href="#panel">${L('Ir a mi espacio', 'Go to my space')}</a></div>
    </div>
    <aside class="sticky" style="display:grid;gap:16px">
      <div class="note ok">${ic('check')}<span>${L('Podés cambiar tu orden hasta el 14 dic.', 'You can change your order until 14 Dec.')}</span></div>
      <div class="note">${ic('trophy')}<span>${L('El 15 dic se publica el ranking. Te avisamos por correo.', 'The ranking is published on 15 Dec. We’ll email you.')}</span></div>
    </aside>
  </div></section>`;

  const items = V.order.map((c) => {
    const conf = V.conf.includes(c), read = V.read.includes(c), pos = active.indexOf(c);
    return `<li class="vitem ${conf ? 'conf' : ''}" draggable="${!conf}" data-code="${c}">
      <span class="grip" aria-hidden="true">${conf ? '' : ic('grip', 'ic-sm')}</span>
      <span class="pos">${conf ? '–' : pos + 1}</span>
      <div style="min-width:0"><div class="vt">${pt(c)}</div><div class="vs">${conf ? `<span class="tag-warn">${L('La cambiamos por otra', 'We’ll replace it')}</span>` : read ? `<span class="tag-ok">✓ ${L('Leída', 'Read')}</span>` : `<span>${L('Sin leer', 'Not read yet')}</span>`}</div></div>
      <div class="vacts">
        <button class="read-btn" data-act="vopen" data-v="${c}">${L('Leer', 'Read')}</button>
        ${conf ? `<button class="ib" data-act="vconf" data-v="${c}" aria-label="${L('Deshacer', 'Undo')}" title="${L('Deshacer', 'Undo')}">${ic('back')}</button>` : `
        <button class="ib" data-act="vmove" data-v="${c}" data-d="-1" ${pos === 0 ? 'disabled' : ''} aria-label="${L('Subir', 'Move up')}">${ic('up')}</button>
        <button class="ib" data-act="vmove" data-v="${c}" data-d="1" ${pos === active.length - 1 ? 'disabled' : ''} aria-label="${L('Bajar', 'Move down')}">${ic('down')}</button>`}
      </div></li>`;
  }).join('');

  return `${evBand(L('Ordená tus 6 propuestas', 'Rank your 6 proposals'), { sub: L('Votar', 'Vote') })}
  <section class="sec" style="padding-top:32px"><div class="wrap" style="display:grid;gap:20px">
    <div class="mini-steps"><span class="${unread === 0 ? 'done' : ''}"><i>${unread === 0 ? '✓' : 1}</i>${L('Leé cada una', 'Read each one')}</span><span><i>2</i>${L('Ordenalas de mejor a peor', 'Rank them best to worst')}</span><span><i>3</i>${L('Enviá tu voto', 'Submit your vote')}</span></div>
    <div class="two">
      <div style="display:grid;gap:10px">
        <div style="display:flex;justify-content:space-between;font-size:13px;font-weight:600;color:var(--muted);padding:0 6px"><span>↑ ${L('La que más te convence', 'The one you like most')}</span><span>${L('La que menos', 'The least')} ↓</span></div>
        <ol class="vlist" id="vlist">${items}</ol>
        <p class="hint" style="padding:4px 6px">${L('Arrastrá las tarjetas o usá las flechas para cambiar el orden.', 'Drag the cards or use the arrows to change the order.')}</p>
      </div>
      <aside class="sticky" style="display:grid;gap:16px">
        <div class="card pad" style="display:grid;gap:14px">
          <div><div style="display:flex;justify-content:space-between;font-size:14px"><span class="muted">${L('Leíste', 'Read')}</span><b style="color:var(--ink)">${active.length - unread} ${L('de', 'of')} ${active.length}</b></div><div class="bar" style="margin-top:8px"><b style="width:${((active.length - unread) / Math.max(1, active.length)) * 100}%"></b></div></div>
          ${V.confirm ? `<div class="note warn">${ic('info')}<span>${L('¿Enviar este orden? Podés cambiarlo hasta el 14 dic.', 'Submit this order? You can change it until 14 Dec.')}</span></div><div style="display:flex;gap:8px;flex-wrap:wrap"><button class="btn btn-p" style="flex:1" data-act="voteSend">${L('Sí, enviar', 'Yes, submit')}</button><button class="btn btn-o" data-act="voteCancel">${L('Volver', 'Back')}</button></div>`
            : `<button class="btn btn-p btn-lg" data-act="voteAsk" ${unread ? 'disabled' : ''}>${L('Enviar voto', 'Submit vote')}</button><span class="hint">${unread ? L(`Te ${unread === 1 ? 'falta leer 1 propuesta' : `faltan leer ${unread} propuestas`}.`, `${unread} left to read.`) : L('Listo para enviar.', 'Ready to submit.')}</span>`}
          <p class="t-xs" style="color:var(--warn);font-weight:600">${L('Tenés hasta el 14 dic', 'You have until 14 Dec')}</p>
        </div>
      </aside>
    </div>
  </div></section>
  ${V.open ? drawer(V.open) : ''}`;
};
function drawer(c) {
  const p = PROPOSALS[c], conf = S.vote.conf.includes(c);
  return `<div class="drawer" data-act="vclose"><div role="dialog" aria-label="${pt(c)}">
    <div style="display:flex;justify-content:space-between;align-items:center"><span class="t-xs muted">${c}</span><button class="ib" data-act="vclose" data-x="1" aria-label="${L('Cerrar', 'Close')}">${ic('close')}</button></div>
    <h2 class="t-h2">${pt(c)}</h2>
    <div class="kv"><div><span class="k">${L('Documento', 'Document')}</span><span class="v">PDF · ${p.pages} ${L('páginas', 'pages')}</span></div></div>
    <div><div class="lbl" style="margin-bottom:6px">${L('Resumen', 'Summary')}</div><p>${L(p.a[0], p.a[1])}</p></div>
    <div class="doc">${[100, 92, 96, 70, 100, 88, 94, 60].map((w) => `<i style="width:${w}%"></i>`).join('')}</div>
    <button class="btn btn-o" data-act="toast" data-msg="file">${ic('doc', 'ic-sm')}${L('Abrir el PDF completo', 'Open the full PDF')}</button>
    <button class="btn btn-p" data-act="vclose" data-x="1">${L('Listo, volver a la lista', 'Done, back to the list')}</button>
  </div></div>`;
}
ROUTES.votar.after = function () {
  const list = document.getElementById('vlist'); if (!list) return;
  let dragC = null;
  list.addEventListener('dragstart', (e) => { const li = e.target.closest('.vitem'); if (!li) return; dragC = li.dataset.code; li.classList.add('dragging'); e.dataTransfer.effectAllowed = 'move'; try { e.dataTransfer.setData('text/plain', dragC); } catch (_) {} });
  list.addEventListener('dragend', () => { dragC = null; list.querySelectorAll('.vitem').forEach((x) => x.classList.remove('dragging', 'over')); });
  list.addEventListener('dragover', (e) => { e.preventDefault(); const li = e.target.closest('.vitem'); list.querySelectorAll('.over').forEach((x) => x !== li && x.classList.remove('over')); if (li && li.dataset.code !== dragC && !li.classList.contains('conf')) li.classList.add('over'); });
  list.addEventListener('drop', (e) => {
    e.preventDefault(); const li = e.target.closest('.vitem'); if (!li || !dragC || li.classList.contains('conf')) return;
    const from = S.vote.order.indexOf(dragC), to = S.vote.order.indexOf(li.dataset.code);
    const o = S.vote.order.filter((x) => x !== dragC); o.splice(o.indexOf(li.dataset.code) + (from < to ? 1 : 0), 0, dragC);
    S.vote.order = o; S.vote.confirm = false; render();
  });
};
function sortConf() { S.vote.order = [...S.vote.order.filter((c) => !S.vote.conf.includes(c)), ...S.vote.order.filter((c) => S.vote.conf.includes(c))]; }
ACTS.vopen = (el) => { const c = el.dataset.v; S.vote.open = c; if (!S.vote.read.includes(c)) S.vote.read.push(c); render(); };
ACTS.vclose = (el, e) => { if (!el.dataset.x && e.target.closest('[role=dialog]')) return; S.vote.open = null; render(); };
ACTS.vconf = (el) => { const c = el.dataset.v, V = S.vote; V.conf = V.conf.includes(c) ? V.conf.filter((x) => x !== c) : [...V.conf, c]; sortConf(); V.confirm = false; V.open = null; render(); };
ACTS.vmove = (el) => { const c = el.dataset.v, d = +el.dataset.d, o = S.vote.order, i = o.indexOf(c), j = i + d; if (j < 0 || j >= o.length || S.vote.conf.includes(o[j])) return; [o[i], o[j]] = [o[j], o[i]]; S.vote.confirm = false; render(); document.querySelector(`[data-code="${c}"] [data-d="${d}"]`)?.focus(); };
ACTS.voteAsk = () => { S.vote.confirm = true; render(); };
ACTS.voteCancel = () => { S.vote.confirm = false; render(); };
ACTS.voteSend = () => { S.vote.sent = true; S.vote.confirm = false; render(); window.scrollTo({ top: 0 }); };
ACTS.voteEdit = () => { S.vote.sent = false; render(); };

/* ── CREAR EVENTO ── */
ROUTES.crear = function () {
  const C = S.create;
  if (C.done) return `<section class="band phead-sm"><div class="wrap"><p class="eyebrow">${L('Listo', 'Done')}</p><h1 class="t-h1" style="margin-top:12px;font-size:clamp(28px,3.4vw,40px)">${L('Tu evento está publicado', 'Your event is published')}</h1></div></section>
  <section class="sec" style="padding-top:40px"><div class="wrap" style="max-width:820px"><div class="card pad-l" style="display:grid;gap:20px">
    <p>${L('Compartí este enlace con tu comunidad. La inscripción abre el', 'Share this link with your community. Entries open on')} <b style="color:var(--ink)">${fdate(C.open)}</b>.</p>
    <div style="display:flex;gap:8px"><input class="inp" id="shareurl" readonly value="openparallax/e/EVT-0157"><button class="btn btn-o" data-act="copy">${ic('link', 'ic-sm')}${L('Copiar', 'Copy')}</button></div>
    <div class="note">${ic('info')}<span>${L('Desde ahora no tenés que hacer nada más: el reparto de propuestas y el ranking son automáticos. Podés seguir el avance desde tu espacio.', 'You don’t need to do anything else: distribution and ranking are automatic. You can track progress from your space.')}</span></div>
    <div style="display:flex;gap:10px;flex-wrap:wrap"><a class="btn btn-p" href="#gestion">${L('Ver el seguimiento', 'See tracking')}</a><button class="btn btn-o" data-act="crNew">${L('Crear otro', 'Create another')}</button></div>
  </div></div></section>`;
  const steps = [L('Lo básico', 'Basics'), L('Fechas', 'Dates'), L('Evaluación', 'Review'), L('Revisar', 'Review & publish')];
  return `<section class="band phead-sm"><div class="wrap" style="display:grid;gap:12px">
    <p class="eyebrow">${L('Organizador', 'Organizer')}</p><h1 class="t-h1" style="font-size:clamp(28px,3.4vw,40px)">${L('Crear evento', 'Create event')}</h1>
    <p style="max-width:56ch">${L('Definís las reglas una vez. A partir de ahí, la decisión no vuelve a pasar por vos.', 'You set the rules once. From then on, the decision no longer goes through you.')}</p>
  </div></section>
  <section class="sec" style="padding-top:32px"><div class="wrap">
    <div class="wsteps">${steps.map((t, i) => `<button data-act="crStep" data-v="${i + 1}" class="${i + 1 < C.step ? 'done' : ''}" ${i + 1 === C.step ? 'aria-current="step"' : ''}><span>${i + 1 < C.step ? '✓' : i + 1}</span>${t}</button>`).join('')}</div>
    <div class="two">
      <form class="card pad-l form" data-submit="crNext">${crBody(C)}
        <div style="display:flex;gap:10px;flex-wrap:wrap;padding-top:20px;border-top:1px solid var(--g150)">
          ${C.step > 1 ? `<button type="button" class="btn btn-o" data-act="crStep" data-v="${C.step - 1}">${L('Atrás', 'Back')}</button>` : ''}
          <button type="submit" class="btn btn-p">${C.step < 4 ? L('Continuar', 'Continue') : L('Publicar evento', 'Publish event')}</button>
          <button type="button" class="btn btn-t" style="margin-left:6px" data-act="toast" data-msg="draft">${L('Guardar borrador', 'Save draft')}</button>
        </div>
      </form>
      <aside class="sticky" id="crAside">${crAside(C)}</aside>
    </div>
  </div></section>`;
};
function crBody(C) {
  if (C.step === 1) return `
    <div class="field"><label class="lbl" for="crname">${L('Nombre del evento', 'Event name')}</label><input class="inp" id="crname" data-in="cr" data-f="name" value="${esc(C.name)}" required minlength="3" maxlength="200" placeholder="${L('Ej.: Tiempo de telescopio 2027-B', 'E.g. Telescope time 2027-B')}"></div>
    <div class="field"><span class="lbl">${L('Categoría', 'Category')}</span><div class="chips" role="group" aria-label="${L('Categoría', 'Category')}">${Object.keys(CATS).map((k) => `<button type="button" class="chip cat-chip" data-act="crCat" data-v="${k}" aria-pressed="${C.cat === k}"><span style="color:${CATS[k][3]};display:inline-flex">${ic(CATS[k][2], 'ic-sm')}</span>${catName(k)}</button>`).join('')}</div><span class="hint">${L('Define el ícono y el color con que se ve tu evento. Si ninguna encaja, elegí Otra.', 'Sets the icon and color your event shows with. If none fits, choose Other.')}</span></div>
    <div class="field"><label class="lbl" for="crorg">${L('Organización', 'Organization')} <span class="muted" style="font-weight:400">(${L('opcional', 'optional')})</span></label><input class="inp" id="crorg" data-in="cr" data-f="org" value="${esc(C.org)}" placeholder="${L('Ej.: Observatorio Cerro Azul', 'E.g. Cerro Azul Observatory')}"></div>
    <div class="field"><label class="lbl" for="crdesc">${L('Descripción', 'Description')}</label><textarea class="inp" id="crdesc" data-in="cr" data-f="desc" required minlength="10" maxlength="2000" placeholder="${L('Qué se reparte, quién puede participar y qué se va a tener en cuenta.', 'What is being allocated, who can take part and what will be considered.')}">${esc(C.desc)}</textarea></div>`;
  if (C.step === 2) return `
    <div class="g2"><div class="field"><label class="lbl" for="cro">${L('Abre la inscripción', 'Entries open')}</label><input class="inp" type="date" id="cro" data-in="cr" data-f="open" value="${C.open}"></div><div class="field"><label class="lbl" for="crc">${L('Cierra la inscripción', 'Entries close')}</label><input class="inp" type="date" id="crc" data-in="cr" data-f="close" value="${C.close}"></div></div>
    <div class="field"><label class="lbl" for="crv">${L('Cierra la votación', 'Voting closes')}</label><input class="inp" type="date" id="crv" data-in="cr" data-f="vclose" value="${C.vclose}" style="max-width:280px"><span class="hint">${L('La votación empieza sola cuando cierra la inscripción. Te recomendamos dar al menos 2 semanas.', 'Voting starts automatically when entries close. We recommend at least 2 weeks.')}</span></div>
    <div class="field"><label class="lbl" for="crcap">${L('Máximo de participantes', 'Maximum participants')}</label><input class="inp" type="number" id="crcap" min="10" max="2000" data-in="cr" data-f="cap" value="${C.cap}" style="max-width:160px"></div>`;
  if (C.step === 3) return `
    <div class="field"><span class="lbl">${L('¿Cuántas propuestas lee cada participante?', 'How many proposals does each participant read?')}</span>
      <div class="stepper-num"><button type="button" data-act="crK" data-d="-1" aria-label="${L('Menos', 'Fewer')}">−</button><output id="crkv">${C.k}</output><button type="button" data-act="crK" data-d="1" aria-label="${L('Más', 'More')}">+</button></div>
      <span class="hint">${L('Recomendamos entre 5 y 7. Más propuestas dan un ranking más confiable, pero piden más tiempo a cada persona.', 'We recommend 5 to 7. More proposals give a more reliable ranking, but take more of each person’s time.')}</span></div>
    <div class="note">${ic('shield')}<span>${L('Nadie recibe su propia propuesta. Esto es automático.', 'No one gets their own proposal. This is automatic.')}</span></div>`;
  return `
    <div class="note warn">${ic('info')}<span>${L('Al publicar, estas reglas quedan a la vista de todos y no se pueden cambiar. Las fechas sí se pueden extender.', 'Once published, these rules are visible to everyone and can’t be changed. Dates can be extended.')}</span></div>
    <div class="kv">${[
      [L('Nombre', 'Name'), esc(C.name || '—')],
      [L('Categoría', 'Category'), catName(C.cat)],
      [L('Inscripción', 'Entries'), `${fdate(C.open)} → ${fdate(C.close)}`],
      [L('Votación hasta', 'Voting until'), fdate(C.vclose)],
      [L('Cada participante lee', 'Each participant reads'), `${C.k} ${L('propuestas', 'proposals')}`],
      [L('Máximo de participantes', 'Maximum participants'), C.cap],
    ].map(([k, v]) => `<div><span class="k">${k}</span><span class="v">${v}</span></div>`).join('')}</div>`;
}
function crAside(C) {
  const hrs = Math.round((C.k * 40) / 60);
  return `<div class="card pad" style="display:grid;gap:14px">
    <div class="lbl muted">${L('Así lo verán los participantes', 'What participants will see')}</div>
    <div class="card ev-card" style="padding:16px 18px 18px;box-shadow:none">
      <div class="ev-head">${catIcon(C.cat, 36)}<div style="min-width:0"><div class="ev-name">${esc(C.name) || `<span style="color:var(--dis)">${L('Nombre del evento', 'Event name')}</span>`}</div><div class="ev-org">${esc(C.org) || L('Organización', 'Organization')}</div></div></div>
      <div class="ev-meta">${pill('part')}<span class="ev-cat" style="color:${CATS[C.cat][3]}">${catName(C.cat)}</span></div>
      <div class="ev-foot"><span><span class="muted">${L('Cierra la inscripción', 'Entries close')}</span> <b style="color:var(--ink)">${fdate(C.close)}</b></span></div></div>
  </div>
  <div class="note" style="margin-top:16px">${ic('users')}<span>${L(`Cada participante va a leer <b>${C.k} propuestas</b>, unas ${hrs} horas de trabajo en total.`, `Each participant will read <b>${C.k} proposals</b>, about ${hrs} hours of work in total.`)}</span></div>`;
}
INPUTS.cr = (el) => { const f = el.dataset.f; S.create[f] = f === 'cap' ? +el.value : el.value; document.getElementById('crAside').innerHTML = crAside(S.create); };
ACTS.crK = (el) => { S.create.k = Math.min(10, Math.max(3, S.create.k + +el.dataset.d)); document.getElementById('crkv').textContent = S.create.k; document.getElementById('crAside').innerHTML = crAside(S.create); };
ACTS.crStep = (el) => { const v = +el.dataset.v; if (v > S.create.step && !document.querySelector('form[data-submit="crNext"]').reportValidity()) return; S.create.step = v; render(); };
ACTS.crCat = (el) => { S.create.cat = el.dataset.v; document.querySelectorAll('[data-act="crCat"]').forEach((b) => b.setAttribute('aria-pressed', b === el)); document.getElementById('crAside').innerHTML = crAside(S.create); };
ACTS.crNext = () => { if (S.create.step < 4) S.create.step++; else { S.create.done = true; S.logged = true; } render(); window.scrollTo({ top: 0 }); };
ACTS.crNew = () => { Object.assign(S.create, { step: 1, cat: 'otra', name: '', org: '', desc: '', done: false }); render(); };

/* ── MI ESPACIO ── */
ROUTES.panel = function () {
  const tasks = [
    ['var(--v500)', L('Ordenar tus 6 propuestas', 'Rank your 6 proposals'), `${L(EV.name, EV.nameEn)} · ${S.vote.sent ? L('ya votaste', 'voted') : L(`leíste ${S.vote.read.length} de 6 · faltan 8 días`, `read ${S.vote.read.length} of 6 · 8 days left`)}`, '#votar', S.vote.sent ? L('Ver mi voto', 'View my vote') : L('Continuar', 'Continue'), !S.vote.sent],
    ['var(--warn-a)', L('Terminar de enviar tu propuesta', 'Finish submitting your proposal'), `${L(EVENTS[1].name, EVENTS[1].nameEn)} · ${L('falta el documento', 'document missing')}`, '#participar', L('Terminar', 'Finish'), false],
    ['var(--ok-a)', L('Ya hay resultados', 'Results are out'), `${L(EVENTS[5].name, EVENTS[5].nameEn)} · ${L('quedaste 9º de 52', 'you ranked 9 of 52')}`, '#resultados', L('Ver', 'View'), false],
  ];
  const mine = [[EVENTS[0], L('Votando', 'Voting')], [EVENTS[1], L('Borrador', 'Draft')], [EVENTS[5], L('Puesto 9', 'Rank 9')]];
  return `<section class="band phead-sm"><div class="wrap" style="display:flex;justify-content:space-between;align-items:end;gap:20px;flex-wrap:wrap">
    <div style="display:grid;gap:10px"><p class="eyebrow">${L('Mi espacio', 'My space')}</p><h1 class="t-h1" style="font-size:clamp(28px,3.4vw,40px)">${L('Hola, Dana', 'Hi, Dana')}</h1></div>
    <a class="btn btn-c" href="#crear">${ic('plus', 'ic-sm')}${L('Crear evento', 'Create event')}</a></div></section>
  <section class="sec" style="padding-top:40px"><div class="wrap" style="display:grid;gap:40px">
    <div style="display:grid;gap:14px"><h2 class="t-h3">${L('Tenés pendiente', 'To do')}</h2>
      <div class="card">${tasks.map(([c, t, d, h, b, p]) => `<div class="task"><span class="mk" style="background:${c}"></span><div style="min-width:0"><div class="vt">${t}</div><div class="vs">${d}</div></div><a class="btn ${p ? 'btn-p' : 'btn-o'} btn-sm" href="${h}">${b}</a></div>`).join('')}</div></div>
    <div class="g2" style="gap:24px;align-items:start">
      <div style="display:grid;gap:14px"><h2 class="t-h3">${L('Donde participo', 'Where I take part')}</h2>
        <div class="card">${mine.map(([e, s]) => `<a class="task" href="#${e.go}" data-act="evst" data-v="${ST_KEY[e.stage]}" style="grid-template-columns:minmax(0,1fr) auto"><div style="min-width:0"><div class="vt">${L(e.name, e.nameEn)}</div><div class="vs">${e.org}</div></div><div style="display:grid;justify-items:end;gap:6px">${pill(e.stage)}<span class="hint">${s}</span></div></a>`).join('')}</div></div>
      <div style="display:grid;gap:14px"><h2 class="t-h3">${L('Lo que organizo', 'What I organize')}</h2>
        <div class="card"><a class="task" href="#gestion" style="grid-template-columns:minmax(0,1fr) auto"><div style="min-width:0"><div class="vt">${L(EVENTS[3].name, EVENTS[3].nameEn)}</div><div class="vs">${L('148 de 211 ya votaron', '148 of 211 have voted')}</div></div>${pill('vot')}</a>
        <div class="task" style="grid-template-columns:1fr"><a class="btn btn-t" href="#crear" style="justify-self:start">+ ${L('Crear un evento nuevo', 'Create a new event')}</a></div></div></div>
    </div>
  </div></section>`;
};

/* ── SEGUIMIENTO DEL ORGANIZADOR ── */
ROUTES.gestion = function () {
  const E = EVENTS[3];
  const days = [4, 9, 14, 11, 8, 19, 12, 7, 15, 22, 13, 14];
  const max = 25, W = 520, H = 130, bw = W / days.length;
  const bars = days.map((v, i) => `<rect x="${i * bw + 6}" y="${H - (v / max) * H}" width="${bw - 12}" height="${(v / max) * H}" rx="4" fill="${i === days.length - 1 ? '#6E5BF2' : '#CFC9F7'}"/>`).join('');
  return `<section class="band phead-sm"><div class="wrap">
    ${crumbs([['panel', L('Mi espacio', 'My space')], [null, L('Seguimiento', 'Tracking')]])}
    <div style="display:flex;gap:10px;align-items:center;flex-wrap:wrap;margin-bottom:14px">${pill('vot')}<span class="pill" style="background:rgba(255,255,255,.12);color:#fff">${L('Lo organizás vos', 'You organize this')}</span></div>
    <h1 class="t-h1" style="font-size:clamp(28px,3.4vw,40px);max-width:24ch">${L(E.name, E.nameEn)}</h1>
    <div class="meta"><span>${L('La votación cierra el', 'Voting closes on')} <b>${fdate(E.date)}</b></span><span>${L('Cada uno lee', 'Each person reads')} <b>${E.k} ${L('propuestas', 'proposals')}</b></span></div>
  </div></section>
  <section class="sec" style="padding-top:40px"><div class="wrap" style="display:grid;gap:28px">
    <div class="kpis">${[[L('Propuestas recibidas', 'Proposals received'), '211', ''], [L('Ya votaron', 'Have voted'), '148', ' / 211'], [L('Faltan votar', 'Still to vote'), '63', '']].map(([k, v, s]) => `<div class="card kpi"><span class="k">${k}</span><span class="v">${v}<small>${s}</small></span></div>`).join('')}</div>
    <div class="two">
      <div class="card pad-l" style="display:grid;gap:16px">
        <div style="display:flex;justify-content:space-between;gap:12px;flex-wrap:wrap"><h2 class="t-h4">${L('Votos por día', 'Votes per day')}</h2><span class="hint">${L('últimos 12 días', 'last 12 days')}</span></div>
        <div class="scroll-x"><svg viewBox="0 0 ${W + 30} ${H + 24}" style="width:100%;min-width:340px;display:block" role="img" aria-label="${L('Votos por día', 'Votes per day')}">${[0, 10, 20].map((t) => `<line x1="0" x2="${W}" y1="${H - (t / max) * H}" y2="${H - (t / max) * H}" stroke="#E8ECF2"/><text x="${W + 8}" y="${H - (t / max) * H + 4}" fill="#6E7687" font-size="11" font-family="Plus Jakarta Sans, sans-serif">${t}</text>`).join('')}${bars}<text x="4" y="${H + 18}" fill="#6E7687" font-size="11" font-family="Plus Jakarta Sans, sans-serif">7 dic</text><text x="${W - 30}" y="${H + 18}" fill="#4B3FA8" font-size="11" font-weight="700" font-family="Plus Jakarta Sans, sans-serif">${L('hoy', 'today')}</text></svg></div>
      </div>
      <aside class="sticky" style="display:grid;gap:16px">
        <div class="card pad" style="display:grid;gap:12px">
          <div class="lbl">${L('¿Qué podés hacer?', 'What can you do?')}</div>
          <p class="t-sm sec-c">${L('A 63 personas les falta votar. Podés recordárselo o darles más tiempo.', '63 people still need to vote. You can remind them or give them more time.')}</p>
          <button class="btn btn-p" data-act="toast" data-msg="remind">${ic('bell', 'ic-sm')}${L('Enviar recordatorio', 'Send reminder')}</button>
          <button class="btn btn-o" data-act="toast" data-msg="extend">${L('Dar 2 días más', 'Give 2 more days')}</button>
        </div>
        <div class="note">${ic('trophy')}<span>${L('El ranking se publica solo el 19 dic, al cerrar la votación.', 'The ranking is published automatically on 19 Dec, when voting closes.')}</span></div>
      </aside>
    </div>
  </div></section>`;
};
