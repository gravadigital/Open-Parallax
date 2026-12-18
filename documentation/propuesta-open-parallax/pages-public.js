/* Open Parallax · páginas públicas */

/* Ilustraciones simples para cada paso del proceso */
const ILL = {
  submit: () => `<div class="mini-up"><div class="mini-doc me"><i></i><i style="width:70%"></i><i></i><i style="width:50%"></i></div><b>↑</b></div>`,
  receive: () => `<div class="mini-row">${[0, 1, 2, 3, 4, 5].map(() => '<div class="mini-doc sm"><i></i><i style="width:60%"></i><i></i></div>').join('')}</div>`,
  rank: () => `<div class="mini-list">${[1, 2, 3, 4].map((n) => `<div>${n}<i style="max-width:${[100, 80, 90, 70][n - 1]}%"></i></div>`).join('')}</div>`,
  result: () => `<div class="mini-bars">${[100, 84, 70, 52].map((w, i) => `<div>${i + 1}<b style="width:${w}%"></b></div>`).join('')}</div>`,
  create: () => `<div class="mini-list"><div style="justify-content:space-between">${L('Nombre', 'Name')}<i style="max-width:40%"></i></div><div style="justify-content:space-between">${L('Fechas', 'Dates')}<i style="max-width:40%"></i></div><div style="justify-content:space-between">${L('Revisa', 'Reviews')} <span>6</span></div></div>`,
  share: () => `<div class="mini-row" style="align-items:center;gap:10px"><div class="mini-doc"><i></i><i style="width:60%"></i></div><span style="color:var(--v500)">${ic('share')}</span><span style="display:grid;gap:4px">${[0, 1, 2].map(() => '<span style="width:18px;height:18px;border-radius:50%;background:var(--v200)"></span>').join('')}</span></div>`,
  track: () => `<div style="display:grid;gap:6px;width:140px"><span class="mono" style="font-size:11px;color:var(--sec);font-weight:600">${L('Votaron', 'Voted')} 97/128</span><div class="bar" style="height:10px"><b style="width:76%"></b></div></div>`,
};

function processSteps(who) {
  if (who === 'org') return [
    [L('Antes de empezar', 'Before you start'), L('Creás el evento', 'You create the event'), L('Le ponés nombre, fechas y decidís cuántas propuestas va a leer cada participante. Toma unos minutos.', 'You give it a name, dates and decide how many proposals each participant will read. It takes a few minutes.'), 'create'],
    [L('Inscripción abierta', 'Entries open'), L('Compartís el enlace', 'You share the link'), L('Tu comunidad se inscribe y sube sus propuestas. Vos ves cuántas van llegando.', 'Your community signs up and uploads proposals. You see them coming in.'), 'share'],
    [L('Votación', 'Voting'), L('El reparto es automático', 'Distribution is automatic'), L('Al cerrar la inscripción, cada participante recibe unas pocas propuestas de otros. Vos solo seguís cuánta gente ya votó.', 'When entries close, each participant receives a few proposals from others. You just follow how many have voted.'), 'track'],
    [L('Al cierre', 'At closing'), L('Se publica el ranking', 'The ranking is published'), L('El ranking final aparece solo cuando cierra la votación.', 'The final ranking appears automatically when voting closes.'), 'result'],
  ];
  return [
    [L('Antes del cierre', 'Before the deadline'), L('Subís tu propuesta', 'You upload your proposal'), L('Encontrás un evento con inscripción abierta, te inscribís y subís tu propuesta.', 'You find an event that’s open, sign up and upload your proposal.'), 'submit'],
    [L('Cuando cierra la inscripción', 'When entries close'), L('Te asignan propuestas para evaluar', 'You get proposals to review'), L('Por ejemplo, 6 de otras personas que se postularon. Nunca te toca la tuya.', 'For example, 6 from other applicants. You never get your own.'), 'receive'],
    [L('Durante la votación', 'During voting'), L('Las ordenás', 'You rank them'), L('De la que más te convence a la que menos. No hay que poner notas, solo ordenar.', 'From the one you like most to the one you like least. No scores, just order.'), 'rank'],
    [L('Al cierre', 'At closing'), L('Se publica el ranking', 'The ranking is published'), L('Se juntan los órdenes de todos y sale el ranking final. Todos ven el mismo resultado.', 'Everyone’s orders are combined into the final ranking. Everyone sees the same result.'), 'result'],
  ];
}

function banner() {
  return `<section class="sec" style="padding-top:0"><div class="wrap"><div class="banner">
    <div><h2>${L('¿Querés evaluar propuestas con tu comunidad?', 'Want your community to review proposals?')}</h2><p>${L('Configurar un evento toma menos de 5 minutos.', 'Setting up an event takes less than 5 minutes.')}</p></div>
    <a class="btn btn-lg btn-w" href="#crear">${L('Crear mi primer evento', 'Create my first event')}</a>
  </div></div></section>`;
}

const ST_KEY = { part: 'participacion', vot: 'votacion', res: 'resultados' };
const evLink = (e) => `href="#${e.go}" data-act="evst" data-v="${ST_KEY[e.stage]}"`;
ACTS.evst = (el) => { S.stage = el.dataset.v; };

function eventCard(e, full) {
  const s = STAGE[e.stage]();
  const pct = Math.round((e.n / e.cap) * 100);
  const c = CATS[e.cat || 'otra'];
  return `<a class="card ev-card" ${evLink(e)}>
    <div class="ev-head">${catIcon(e.cat || 'otra')}<div style="min-width:0"><div class="ev-name">${L(e.name, e.nameEn)}</div><div class="ev-org">${e.org}</div></div></div>
    <div class="ev-meta">${pill(e.stage)}<span class="ev-cat" style="color:${c[3]}">${catName(e.cat || 'otra')}</span></div>
    <div class="ev-bottom">${full ? `<div><div style="display:flex;justify-content:space-between;font-size:13px"><span class="muted">${L('Participantes', 'Participants')}</span><b style="color:var(--ink)">${e.n} / ${e.cap}</b></div><div class="bar" style="margin-top:6px"><b style="width:${pct}%;${e.stage === 'res' ? 'background:var(--g300)' : ''}"></b></div></div>` : ''}
    <div class="ev-foot"><span><span class="muted">${s.dl}</span> <b style="color:var(--ink)">${fdate(e.date)}</b></span></div>
    ${full ? `<span class="btn ${e.stage === 'part' ? 'btn-p' : 'btn-o'} btn-sm" style="width:100%">${s.cta}</span>` : ''}</div></a>`;
}

/* ── INICIO ── */
ROUTES.inicio = function () {
  return `
  <section class="band hero"><div class="wrap">
    <p class="eyebrow">${L('Evaluación entre pares · Votación distribuida', 'Peer review · Distributed voting')}</p>
    <h1 class="t-display" style="margin-top:20px;max-width:14ch">${L('Convocatorias donde la comunidad decide quién gana', 'Calls where the community decides who wins')}<span class="dot-c">.</span></h1>
    <p class="t-lead" style="margin-top:22px;color:var(--v200)">${L('Recibí propuestas y dejá que los propios participantes se evalúen entre sí. Cada uno revisa solo unas pocas, y el resultado es público.', 'Collect proposals and let participants review each other. Each person reviews only a few, and the result is public.')}</p>
    <div class="hero-cta"><a class="btn btn-lg btn-c" href="#eventos">${L('Explorar eventos abiertos', 'Explore open events')} →</a><a class="btn btn-lg btn-ob" href="#crear">${L('Crear un evento', 'Create an event')}</a></div>
  </div></section>

  <section class="sec"><div class="wrap">
    <div class="sec-head"><p class="eyebrow">${L('Cómo funciona', 'How it works')}</p><h2 class="t-h2">${L('Si participás, también evaluás', 'If you take part, you also review')}</h2><p class="sec-c">${L('En lugar de un jurado que lee todo, cada participante lee unas pocas propuestas de otros.', 'Instead of a panel that reads everything, each participant reads a few proposals from others.')}</p></div>
    <div class="g4">${processSteps('part').map(([, t, d, ill], i) => `<div class="card card-v step"><div class="ill">${ILL[ill]()}</div><span class="num">0${i + 1}</span><h3 class="t-h3">${t}</h3><p>${d}</p></div>`).join('')}</div>
    <p style="margin-top:24px"><a class="btn-t btn" href="#como-funciona">${L('Ver cómo funciona en detalle', 'See how it works in detail')} →</a></p>
  </div></section>

  <section class="sec sec-white"><div class="wrap">
    <div style="display:flex;justify-content:space-between;align-items:end;gap:16px;flex-wrap:wrap;margin-bottom:28px"><h2 class="t-h2">${L('Abiertos ahora', 'Open now')}</h2><a class="btn btn-o btn-sm" href="#eventos">${L('Ver todos los eventos', 'See all events')} →</a></div>
    <div class="g3">${EVENTS.filter((e) => e.stage === 'part').map(eventCard).join('')}</div>
  </div></section>
  <div style="background:#fff;padding-top:1px">${banner()}</div>`;
};

/* ── CÓMO FUNCIONA ── */
ROUTES['como-funciona'] = function () {
  const steps = processSteps(S.who);
  return `
  <section class="band" style="padding-block:72px 64px"><div class="wrap" style="display:grid;gap:20px">
    <p class="eyebrow">${L('Cómo funciona', 'How it works')}</p>
    <h1 class="t-display" style="max-width:16ch">${L('Si participás, también evaluás', 'If you take part, you also review')}<span class="dot-c">.</span></h1>
    <p class="t-lead" style="color:var(--v200)">${L('No hay un jurado que lea todo. Cada participante lee unas pocas propuestas de otros y las ordena. Al final se juntan todos esos órdenes en un ranking.', 'There’s no panel reading everything. Each participant reads a few proposals from others and ranks them. At the end, all those rankings are combined into one.')}</p>
    <div class="seg-big" role="group" aria-label="${L('Ver el proceso como', 'See the process as')}" style="margin-top:8px"><button data-act="who" data-v="part" aria-pressed="${S.who === 'part'}">${L('Quiero participar', 'I want to take part')}</button><button data-act="who" data-v="org" aria-pressed="${S.who === 'org'}">${L('Quiero organizar', 'I want to organize')}</button></div>
  </div></section>

  <section class="sec" style="padding-top:48px"><div class="wrap">
    <div class="card" style="padding:8px 28px">
      <div class="flow">${steps.map(([when, t, d, ill], i) => `<div class="flow-item"><span class="flow-n">${i + 1}</span><div><div class="when">${when}</div><h3 class="t-h3">${t}</h3><p class="sec-c" style="margin-top:6px;max-width:56ch">${d}</p></div><div class="flow-ill">${ILL[ill]()}</div></div>`).join('')}</div>
    </div>
    <div style="margin-top:20px">${S.who === 'part' ? `<a class="btn btn-p" href="#eventos">${L('Ver eventos abiertos', 'See open events')} →</a>` : `<a class="btn btn-p" href="#crear">${L('Crear un evento', 'Create an event')} →</a>`}</div>
  </div></section>

  <section class="sec sec-white"><div class="wrap two" style="align-items:center">
    <div style="display:grid;gap:14px">
      <p class="eyebrow">${L('El ranking', 'The ranking')}</p>
      <h2 class="t-h2">${L('¿Cómo se arma el ranking final?', 'How is the final ranking built?')}</h2>
      <p class="sec-c" style="max-width:58ch">${L('Cada lugar suma puntos: el primero que elegís suma más y el último no suma nada. Después se suman los puntos que cada propuesta recibió de todas las personas que la leyeron, y ese total se convierte en un puntaje entre 0 y 1. La que tiene el puntaje más alto queda primera.', 'Each position earns points: your first choice earns the most and your last earns nothing. Then the points each proposal received from everyone who read it are added up, and that total becomes a score between 0 and 1. The highest score comes first.')}</p>
      <details class="faq" style="border-top:1px solid var(--g200);margin-top:8px"><summary>${L('Para los curiosos: la fórmula', 'For the curious: the formula')}</summary><div>
        <p class="t-sm">${L('El método se llama Modified Borda Count. Si cada persona ordena m propuestas, cada lugar suma m menos su posición: el primero suma m − 1 y el último, 0.', 'The method is called Modified Borda Count. If each person ranks m proposals, each position earns m minus its rank: first earns m − 1 and last earns 0.')}</p>
        <div class="formula">${L('puntos', 'points')} = m − ${L('posición', 'position')}</div>
        <div class="formula">${L('puntaje', 'score')} = total ÷ (m × (m − 1))</div>
        <p class="t-sm muted">${L('Dividir por m × (m − 1) deja el puntaje siempre entre 0 y 1, así se pueden comparar todas las propuestas.', 'Dividing by m × (m − 1) keeps the score between 0 and 1, so all proposals can be compared.')}</p></div></details>
    </div>
    <div class="card pad" style="display:grid;gap:16px;background:var(--g50)">
      <div class="t-h4">${L('Ejemplo: una propuesta leída por 6 personas', 'Example: a proposal read by 6 people')}</div>
      <div class="pts">${[1, 1, 2, 1, 1, 2].map((p) => `<span>${p}º<b>${6 - p}</b>${L('pts', 'pts')}</span>`).join('')}<span class="tot">${L('Total', 'Total')}<b>28</b>${L('pts', 'pts')}</span></div>
      <p class="t-sm sec-c">${L('Cada persona leyó 6 propuestas, así que el primer lugar suma 5 y el segundo, 4. Cuatro personas la pusieron primera y dos, segunda: 28 puntos. Dividido por 30 (6 × 5), da un puntaje de 0,93. Quedó primera.', 'Each person read 6 proposals, so first place earns 5 and second earns 4. Four people ranked it first and two second: 28 points. Divided by 30 (6 × 5), that gives a score of 0.93. It came first.')}</p>
    </div>
  </div></section>

  <section class="sec"><div class="wrap">
    <div class="sec-head"><p class="eyebrow">${L('Confianza', 'Trust')}</p><h2 class="t-h2">${L('¿Por qué es justo?', 'Why is it fair?')}</h2></div>
    <div class="g2">${[
      ['shield', L('Nadie se evalúa a sí mismo', 'No one reviews themselves'), L('Nunca te toca tu propia propuesta. Las que leés son siempre de otros participantes.', 'You never get your own proposal. The ones you read always belong to other participants.')],
      ['sort', L('Evaluar con honestidad conviene', 'Reviewing honestly pays'), L('Si ordenás muy distinto al resto para hundir a otros, tu propia propuesta baja en el ranking final.', 'If you rank very differently from everyone else to sink others, your own proposal drops in the final ranking.')],
    ].map(([i, t, d]) => `<div class="card pad-l" style="display:grid;gap:10px;align-content:start"><span style="color:var(--v500)">${ic(i)}</span><h3 class="t-h4">${t}</h3><p class="t-sm sec-c">${d}</p></div>`).join('')}</div>
  </div></section>

  <section class="sec sec-white"><div class="wrap">
    <div class="sec-head"><p class="eyebrow">${L('Para quién', 'Who it’s for')}</p><h2 class="t-h2">${L('Pensado para comunidades de especialistas', 'Built for communities of specialists')}</h2><p class="sec-c">${L('Funciona mejor cuando hay muchas propuestas y quienes participan saben evaluar el trabajo de los demás.', 'It works best when there are many proposals and participants can judge each other’s work.')}</p></div>
    <div class="g3">${[
      ['telescope', L('Convocatorias científicas', 'Scientific calls'), L('Tiempo de telescopio u otros instrumentos, becas y fondos de investigación.', 'Telescope or instrument time, fellowships and research grants.')],
      ['mic', L('Congresos', 'Conferences'), L('Elegir charlas, resúmenes o pósters entre cientos de envíos.', 'Choosing talks, abstracts or posters from hundreds of submissions.')],
      ['coins', L('Programas de fondos', 'Grant programs'), L('Fundaciones y comunidades que reparten fondos entre muchos postulantes.', 'Foundations and communities giving funds to many applicants.')],
    ].map(([i, t, d]) => `<div class="card pad-l" style="display:grid;gap:10px;align-content:start;background:var(--g50)"><span style="color:var(--v500)">${ic(i)}</span><h3 class="t-h4">${t}</h3><p class="t-sm sec-c">${d}</p></div>`).join('')}</div>
  </div></section>

  <section class="sec"><div class="wrap two">
    <div style="display:grid;gap:12px;align-content:start"><p class="eyebrow">${L('Preguntas frecuentes', 'FAQ')}</p><h2 class="t-h2">${L('Dudas habituales', 'Common questions')}</h2></div>
    <div>${faq().map(([q, a], i) => `<details class="faq" ${i === 0 ? 'open' : ''}><summary>${q}</summary><div><p class="sec-c">${a}</p></div></details>`).join('')}</div>
  </div></section>
  ${banner()}`;
};
ACTS.who = (el) => { S.who = el.dataset.v; render(); };

function faq() {
  return [
    [L('¿Cuántas propuestas voy a tener que leer?', 'How many proposals will I have to read?'), L('Las que defina quien organiza, normalmente entre 4 y 7. Lo ves en la página del evento antes de inscribirte.', 'Whatever the organizer sets, usually 4 to 7. You’ll see it on the event page before you sign up.')],
    [L('¿Y si alguien vota en contra de los demás a propósito?', 'What if someone votes against others on purpose?'), L('El sistema compara cómo ordenó cada persona con el resultado general. Si alguien ordena muy distinto, por ejemplo hundiendo a sus competidores, su propia propuesta baja en el ranking final. Y al revés: quien evalúa en línea con el resto puede subir. Por eso conviene evaluar con honestidad.', 'The system compares how each person ranked with the overall result. If someone ranks very differently, for example sinking their competitors, their own proposal drops in the final ranking. And the other way round: those who review in line with everyone else can move up. So reviewing honestly always pays.')],
    [L('¿Puedo cambiar mi voto?', 'Can I change my vote?'), L('Sí, hasta que cierre la votación.', 'Yes, until voting closes.')],
    [L('¿Sirve para un concurso abierto a cualquier persona?', 'Does it work for a contest open to anyone?'), L('Funciona cuando quienes participan pueden juzgar el trabajo de los demás. Si no es así, conviene un jurado.', 'It works when participants can judge each other’s work. If not, a panel is a better fit.')],
  ];
}

/* ── EVENTOS ── */
ROUTES.eventos = function () {
  const count = (st) => EVENTS.filter((e) => st === 'todos' || e.stage === st).length;
  const tabs = [['todos', L('Todos', 'All')], ['part', L('Inscripción abierta', 'Open for entries')], ['vot', L('En votación', 'Voting')], ['res', L('Finalizados', 'Finished')]];
  return `
  <section class="band phead-sm"><div class="wrap" style="display:flex;justify-content:space-between;align-items:end;gap:24px;flex-wrap:wrap">
    <div style="display:grid;gap:14px"><p class="eyebrow">${L('Explorar', 'Explore')} · ${EVENTS.length} ${L('eventos públicos', 'public events')}</p><h1 class="t-h1" style="font-size:clamp(32px,3.4vw,40px)">${L('Eventos', 'Events')}</h1><p style="max-width:56ch">${L('Mirá qué se está evaluando y consultá los resultados publicados. Para participar o crear tu propio evento necesitás una cuenta gratuita.', 'See what’s being reviewed and check published results. To take part or create your own event you need a free account.')}</p></div>
    <a class="btn btn-ob" href="#crear">${L('Crear un evento', 'Create an event')}</a>
  </div></section>
  <section style="padding-block:32px 88px"><div class="wrap" style="display:grid;gap:24px">
    <div class="card how-strip">
      ${[L('Elegí un evento', 'Pick an event'), L('Subí tu propuesta', 'Upload your proposal'), L('Ordená las que te toquen', 'Rank the ones you get'), L('Mirá el ranking', 'See the ranking')].map((t, i) => `<span class="hs-step"><i>${i + 1}</i>${t}</span>`).join('<span class="hs-arrow" aria-hidden="true">→</span>')}
      <a class="hs-link" href="#como-funciona">${L('Cómo funciona', 'How it works')} →</a>
    </div>
    <div style="display:flex;justify-content:space-between;gap:12px;flex-wrap:wrap;align-items:center">
      <div class="tabs" role="group" aria-label="${L('Filtrar por etapa', 'Filter by stage')}">${tabs.map(([k, t]) => `<button data-act="filter" data-v="${k}" aria-pressed="${S.filter === k}">${t} · ${count(k)}</button>`).join('')}</div>
      <div style="display:flex;gap:10px;align-items:center;flex:1 1 400px;justify-content:flex-end">
      <label style="position:relative;flex:1;max-width:340px;min-width:180px"><span class="sr">${L('Buscar', 'Search')}</span><span style="position:absolute;left:14px;top:14px;color:var(--dis)">${ic('search', 'ic-sm')}</span><input class="inp" id="evq" style="padding-left:42px" placeholder="${L('Buscar por nombre u organizador', 'Search by name or organizer')}" value="${esc(S.q)}" data-in="q"></label>
      <div class="viewsw" role="group" aria-label="${L('Cómo ver los eventos', 'How to view events')}"><button data-act="view" data-v="grid" aria-pressed="${S.view === 'grid'}" title="${L('Cuadrícula', 'Grid')}">${ic('map', 'ic-sm')}<span>${L('Cuadrícula', 'Grid')}</span></button><button data-act="view" data-v="list" aria-pressed="${S.view === 'list'}" title="${L('Lista', 'List')}">${ic('menu', 'ic-sm')}<span>${L('Lista', 'List')}</span></button></div>
      </div>
    </div>
    <div id="evlist">${eventList()}</div>
  </div></section>`;
};
function eventList() {
  const q = S.q.trim().toLowerCase();
  const list = EVENTS.filter((e) => (S.filter === 'todos' || e.stage === S.filter) && (!q || (e.name + e.nameEn + e.org).toLowerCase().includes(q)));
  if (!list.length) return `<div class="card pad" style="text-align:center;padding:48px"><p class="t-h4">${L('No hay eventos con ese filtro.', 'No events match that filter.')}</p><p class="t-sm muted" style="margin-top:6px">${L('Probá con otra etapa o buscá por organizador.', 'Try another stage or search by organizer.')}</p></div>`;
  const rows = list.map((e) => { const s = STAGE[e.stage](); return `<tr>
    <td style="min-width:300px"><a ${evLink(e)} class="ev-head">${catIcon(e.cat || 'otra', 36)}<div style="min-width:0"><div class="ev-name">${L(e.name, e.nameEn)}</div><div class="ev-org">${e.org} · <span style="color:${CATS[e.cat || 'otra'][3]};font-weight:600">${catName(e.cat || 'otra')}</span></div></div></a></td>
    <td>${pill(e.stage)}</td>
    <td><b style="color:var(--ink)">${e.n}</b><span class="muted"> / ${e.cap}</span><div class="bar" style="width:96px;margin-top:6px"><b style="width:${(e.n / e.cap) * 100}%"></b></div></td>
    <td><div class="t-xs muted">${s.dl}</div><b style="color:var(--ink);font-size:14px">${fdate(e.date)}</b></td>
    <td class="r"><a class="btn ${e.stage === 'part' ? 'btn-p' : 'btn-o'} btn-sm" ${evLink(e)}>${s.cta}</a></td></tr>`; }).join('');
  if (S.view === 'grid') return `<div class="g3 ev-grid">${list.map((e) => eventCard(e, true)).join('')}</div>`;
  return `<div class="card ev-table scroll-x"><table class="tbl"><thead><tr><th>${L('Evento', 'Event')}</th><th>${L('Etapa', 'Stage')}</th><th>${L('Participantes', 'Participants')}</th><th>${L('Fecha', 'Date')}</th><th class="r"><span class="sr">${L('Acción', 'Action')}</span></th></tr></thead><tbody>${rows}</tbody></table></div>
  <div class="ev-cards">${list.map(eventCard).join('')}</div>`;
}
ACTS.filter = (el) => { S.filter = el.dataset.v; document.querySelectorAll('[data-act="filter"]').forEach((b) => b.setAttribute('aria-pressed', b === el)); document.getElementById('evlist').innerHTML = eventList(); };
ACTS.view = (el) => { S.view = el.dataset.v; store('op-view', S.view); document.querySelectorAll('[data-act="view"]').forEach((b) => b.setAttribute('aria-pressed', b === el)); document.getElementById('evlist').innerHTML = eventList(); };
INPUTS.q = (el) => { S.q = el.value; document.getElementById('evlist').innerHTML = eventList(); };

/* ── INICIAR SESIÓN / CREAR CUENTA ── (misma estructura que el sitio actual: panel negro + formulario) */
const FLAG = {
  es: '<svg width="20" height="14" viewBox="0 0 20 14" aria-hidden="true"><rect width="20" height="14" fill="#AA151B"/><rect y="3.5" width="20" height="7" fill="#F1BF00"/></svg>',
  en: '<svg width="20" height="14" viewBox="0 0 20 14" aria-hidden="true"><rect width="20" height="14" fill="#fff"/><rect x="8.5" width="3" height="14" fill="#CE1124"/><rect y="5.5" width="20" height="3" fill="#CE1124"/></svg>',
};
const GOOGLE = '<svg width="18" height="18" viewBox="0 0 48 48" aria-hidden="true"><path fill="#FFC107" d="M43.6 20.5H42V20H24v8h11.3C33.7 32.7 29.2 36 24 36c-6.6 0-12-5.4-12-12s5.4-12 12-12c3.1 0 5.8 1.2 7.9 3.1l5.7-5.7C34 6.1 29.3 4 24 4 12.9 4 4 12.9 4 24s8.9 20 20 20 20-8.9 20-20c0-1.3-.1-2.4-.4-3.5z"/><path fill="#FF3D00" d="M6.3 14.7l6.6 4.8C14.7 15.1 19 12 24 12c3.1 0 5.8 1.2 7.9 3.1l5.7-5.7C34 6.1 29.3 4 24 4 16.3 4 9.7 8.3 6.3 14.7z"/><path fill="#4CAF50" d="M24 44c5.2 0 9.9-2 13.4-5.2l-6.2-5.2C29.2 35.1 26.7 36 24 36c-5.2 0-9.6-3.3-11.3-7.9l-6.5 5C9.5 39.6 16.2 44 24 44z"/><path fill="#1976D2" d="M43.6 20.5H42V20H24v8h11.3c-.8 2.2-2.2 4.2-4.1 5.6l6.2 5.2C37 39.2 44 34 44 24c0-1.3-.1-2.4-.4-3.5z"/></svg>';

function authPage(up) {
  const brand = up
    ? [L('Participá en eventos donde la comunidad decide.', 'Take part in events where the community decides.'), [L('Inscribite y subí tu propuesta', 'Sign up and upload your proposal'), L('Evaluá a otros participantes', 'Review other participants'), L('Creá tus propios eventos', 'Create your own events')]]
    : [L('Volvé a donde dejaste tus eventos.', 'Pick up your events where you left them.'), [L('Seguí el estado de los eventos donde participás', 'Follow the events you take part in'), L('Subí tu propuesta y votá cuando te toque', 'Upload your proposal and vote when it’s your turn'), L('Consultá los rankings finales completos', 'See the full final rankings')]];
  const pw = (id, ph) => `<div class="au-pw"><input class="inp" id="${id}" type="password" required ${up ? 'minlength="8"' : ''} placeholder="${ph}" autocomplete="${up ? 'new-password' : 'current-password'}"><button type="button" data-act="pw" aria-controls="${id}" aria-pressed="false">${L('Mostrar', 'Show')}</button></div>`;
  const fields = up
    ? `<div class="field"><label class="lbl" for="aname">${L('Nombre completo', 'Full name')} <span aria-hidden="true">*</span></label><input class="inp" id="aname" required placeholder="${L('Tu nombre', 'Your name')}" autocomplete="name"></div>
       <div class="field"><label class="lbl" for="aemail">Email <span aria-hidden="true">*</span></label><input class="inp" id="aemail" type="email" required placeholder="${L('nombre@correo.com', 'name@email.com')}" autocomplete="email"></div>
       <div class="field"><label class="lbl" for="apw">${L('Contraseña', 'Password')} <span aria-hidden="true">*</span></label>${pw('apw', L('Al menos 8 caracteres', 'At least 8 characters'))}<span class="t-xs muted">${L('Al menos 8 caracteres.', 'At least 8 characters.')}</span></div>`
    : `<div class="field"><label class="lbl" for="aemail">Email <span aria-hidden="true">*</span></label><input class="inp" id="aemail" type="email" required placeholder="${L('nombre@correo.com', 'name@email.com')}" autocomplete="email"></div>
       <div class="field"><div class="au-row"><label class="lbl" for="apw">${L('Contraseña', 'Password')} <span aria-hidden="true">*</span></label><a class="au-link" href="#ingresar" data-act="toast" data-msg="soon">${L('¿La olvidaste?', 'Forgot it?')}</a></div>${pw('apw', L('Tu contraseña', 'Your password'))}</div>`;
  return `<div class="auth">
    <aside class="au-brand">
      <a class="logo" href="#inicio" aria-label="Open Parallax">${logo()}</a>
      <div class="au-mid"><h2 class="au-title">${brand[0]}</h2>
        <ul class="au-list">${brand[1].map((t) => `<li><span class="au-mark">${ic('check', 'ic-sm')}</span>${t}</li>`).join('')}</ul></div>
      <p class="au-note">${L('Proyecto demo · los datos pueden reiniciarse', 'Demo project · data may be reset')}</p>
    </aside>
    <section class="au-side">
      <div class="au-top"><a class="au-link" href="#inicio">← ${L('Volver al inicio', 'Back to home')}</a>
        <div class="au-lang" role="group" aria-label="${L('Idioma', 'Language')}">${['es', 'en'].map((k) => `<button data-act="lang" data-v="${k}" aria-pressed="${S.lang === k}">${FLAG[k]}${k.toUpperCase()}</button>`).join('')}</div></div>
      <div class="au-box">
        <div class="au-head"><h1 class="au-h1">${up ? L('Crear cuenta', 'Sign up') : L('Iniciar sesión', 'Sign in')}</h1>
          <p>${up ? `${L('¿Ya tenés cuenta?', 'Already have an account?')} <a class="au-link" href="#ingresar">${L('Iniciá sesión', 'Sign in')}</a>` : `${L('¿No tenés cuenta?', 'No account yet?')} <a class="au-link" href="#registro">${L('Creá una', 'Create one')}</a>`}</p></div>
        <a class="au-google" href="#panel">${GOOGLE}${L('Continuar con Google', 'Continue with Google')}</a>
        <div class="au-or"><span>${L('o con tu email', 'or with your email')}</span></div>
        <form class="au-form" data-submit="auth">${fields}
          <button class="btn btn-p au-submit" type="submit">${up ? L('Crear cuenta', 'Sign up') : L('Iniciar sesión', 'Sign in')}</button></form>
      </div>
    </section>
  </div>`;
}
ROUTES.ingresar = () => authPage(false);
ROUTES.registro = () => authPage(true);
ROUTES.ingresar.bare = ROUTES.registro.bare = true;
ACTS.auth = () => { S.logged = true; location.hash = 'panel'; };
ACTS.pw = (el) => { const i = document.getElementById(el.getAttribute('aria-controls')); const show = i.type === 'password'; i.type = show ? 'text' : 'password'; el.setAttribute('aria-pressed', show); el.textContent = show ? L('Ocultar', 'Hide') : L('Mostrar', 'Show'); };
